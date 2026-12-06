package engine

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/consensus"
)

const (
	minNoteSummaryRunes  = 10
	maxNoteSummaryRunes  = 2000
	maxNoteSources       = 10
	maxNoteRatingTags    = 8
	bridgingHistoryLimit = 2000
)

// CreateCommunityNote validates summary, classification, and source URLs and creates
// a new Community Note initially in "needs_more_ratings" status.
func (s *Service) CreateCommunityNote(ctx context.Context, in api.CreateCommunityNoteInput) (api.CommunityNote, error) {
	if s.store == nil {
		return api.CommunityNote{}, api.ErrStorageUnavailable
	}
	targetType := strings.ToLower(strings.TrimSpace(in.TargetType))
	targetRef := strings.TrimSpace(in.TargetRef)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	summary := strings.TrimSpace(in.Summary)
	classification := strings.ToLower(strings.TrimSpace(in.Classification))

	if targetType == "" || targetRef == "" || authorID == "" || !api.ValidNoteClassification(classification) {
		return api.CommunityNote{}, api.ErrInvalidInput
	}
	summaryLen := utf8.RuneCountInString(summary)
	if summaryLen < minNoteSummaryRunes || summaryLen > maxNoteSummaryRunes {
		return api.CommunityNote{}, api.ErrInvalidInput
	}
	if len(in.Sources) == 0 || len(in.Sources) > maxNoteSources {
		return api.CommunityNote{}, api.ErrInvalidInput
	}
	validSources := make([]string, 0, len(in.Sources))
	seenSources := make(map[string]struct{}, len(in.Sources))
	for _, rawURL := range in.Sources {
		u, ok := api.ValidateSourceURL(rawURL)
		if !ok {
			return api.CommunityNote{}, api.ErrInvalidInput
		}
		if _, dup := seenSources[u]; dup {
			continue
		}
		seenSources[u] = struct{}{}
		validSources = append(validSources, u)
	}
	if len(validSources) == 0 {
		return api.CommunityNote{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	return s.store.CreateCommunityNote(ctx, api.CommunityNote{
		TargetType:      targetType,
		TargetRef:       targetRef,
		AuthorAccountID: authorID,
		AuthorUID:       in.AuthorUID,
		Summary:         summary,
		Classification:  classification,
		Sources:         validSources,
		Status:          api.NoteStatusNeedsMoreRatings,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
}

// ListCommunityNotes lists published "helpful" notes for a target (plus pending notes when includePending is true).
func (s *Service) ListCommunityNotes(ctx context.Context, targetType, targetRef string, includePending bool) ([]api.CommunityNote, error) {
	if s.store == nil {
		return nil, api.ErrStorageUnavailable
	}
	targetType = strings.ToLower(strings.TrimSpace(targetType))
	targetRef = strings.TrimSpace(targetRef)
	if targetType == "" || targetRef == "" {
		return nil, api.ErrInvalidInput
	}
	return s.store.ListCommunityNotes(ctx, targetType, targetRef, includePending)
}

// RateCommunityNote records a unique rating by raterAccountId and recalculates the note's
// publication status using the Cross-Perspective Bridging Consensus algorithm.
func (s *Service) RateCommunityNote(ctx context.Context, in api.RateCommunityNoteInput) (api.RateCommunityNoteOutcome, error) {
	if s.store == nil {
		return api.RateCommunityNoteOutcome{}, api.ErrStorageUnavailable
	}
	noteID := strings.TrimSpace(in.NoteID)
	raterID := strings.TrimSpace(in.RaterAccountID)
	helpfulness := strings.ToLower(strings.TrimSpace(in.Helpfulness))
	if noteID == "" || raterID == "" || !api.ValidNoteRating(helpfulness) {
		return api.RateCommunityNoteOutcome{}, api.ErrInvalidInput
	}
	if len(in.Tags) > maxNoteRatingTags {
		return api.RateCommunityNoteOutcome{}, api.ErrInvalidInput
	}

	note, err := s.store.GetCommunityNote(ctx, noteID)
	if err != nil {
		return api.RateCommunityNoteOutcome{}, err
	}
	if note.AuthorAccountID == raterID {
		return api.RateCommunityNoteOutcome{}, api.ErrCannotRateOwnNote
	}

	now := s.nowMillis(in.Now)
	savedRating, err := s.store.CreateCommunityNoteRating(ctx, api.CommunityNoteRating{
		NoteID:         noteID,
		RaterAccountID: raterID,
		Helpfulness:    helpfulness,
		Tags:           cleanStringList(in.Tags, maxNoteRatingTags),
		FactorScore:    in.FactorScore,
		CreatedAt:      now,
	})
	if err != nil {
		return api.RateCommunityNoteOutcome{}, err
	}

	noteRatings, err := s.store.ListRatingsForNote(ctx, noteID)
	if err != nil {
		return api.RateCommunityNoteOutcome{}, err
	}
	history, err := s.store.ListRecentCommunityNoteRatings(ctx, bridgingHistoryLimit)
	if err != nil {
		return api.RateCommunityNoteOutcome{}, err
	}

	cfg := s.settings(ctx)
	res := consensus.Evaluate(noteID, noteRatings, history, consensus.Params{
		MinRaters:              cfg.NoteMinRaters,
		MinHelpfulRatio:        cfg.NoteMinHelpfulRatio,
		MinClusterHelpfulRatio: cfg.NoteMinClusterHelpfulRatio,
	})

	note.Status = res.Status
	note.TotalRaters = res.TotalRaters
	note.HelpfulCount = res.HelpfulCount
	note.SomewhatCount = res.SomewhatCount
	note.NotHelpfulCount = res.NotHelpfulCount
	note.TotalHelpfulRatio = res.TotalHelpfulRatio
	note.GroupACount = res.GroupACount
	note.GroupAHelpfulRatio = res.GroupAHelpfulRatio
	note.GroupBCount = res.GroupBCount
	note.GroupBHelpfulRatio = res.GroupBHelpfulRatio
	note.UpdatedAt = now
	if res.Status == api.NoteStatusHelpful && note.PublishedAt == 0 {
		note.PublishedAt = now
	}

	updatedNote, err := s.store.UpdateCommunityNoteConsensus(ctx, note)
	if err != nil {
		return api.RateCommunityNoteOutcome{}, err
	}
	return api.RateCommunityNoteOutcome{
		Rating: savedRating,
		Note:   updatedNote,
	}, nil
}

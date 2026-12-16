package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
)

const sweepBatchLimit = 100

// SubmitDraft validates complete metadata/parts on a draft (or rejected video)
// and transitions it into pending moderation review.
func (s *VideoStore) SubmitDraft(ctx context.Context, videoUUID, actorAccountID string, now int64) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	col := st.Collection("videos")
	var cur videoDoc
	if err := col.FindOne(ctx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Video{}, api.ErrNotFound
		}
		return api.Video{}, err
	}
	if cur.AuthorAccountID != actorAccountID {
		return api.Video{}, api.ErrForbidden
	}
	curSt := effectiveStatus(cur)
	if curSt != api.StatusDraft && curSt != api.StatusRejected {
		return api.Video{}, api.ErrInvalidState
	}
	if strings.TrimSpace(cur.Title) == "" || cur.Duration <= 0 || len(cur.Parts) == 0 {
		return api.Video{}, api.ErrInvalidInput
	}
	for _, p := range cur.Parts {
		if strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.Link) == "" {
			return api.Video{}, api.ErrInvalidInput
		}
	}
	if effectiveVisibility(cur) == api.VisibilityPassword && cur.AccessPasswordHash == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	var updated videoDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("videoUuid", videoUUID), datastore.Eq("status", curSt)),
		datastore.NewMutation().
			Set("status", api.StatusPending).
			Set("pendingReview", true).
			Set("editDateTime", now).
			Unset("rejectReason"),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Video{}, api.ErrInvalidState
	}
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

// SchedulePublish sets a future scheduledPublishAt timestamp on a draft/pending/rejected/scheduled video.
func (s *VideoStore) SchedulePublish(ctx context.Context, videoUUID, actorAccountID string, scheduledPublishAt, now int64) (api.Video, error) {
	if scheduledPublishAt <= now {
		return api.Video{}, api.ErrInvalidInput
	}
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	col := st.Collection("videos")
	var cur videoDoc
	if err := col.FindOne(ctx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Video{}, api.ErrNotFound
		}
		return api.Video{}, err
	}
	if cur.AuthorAccountID != actorAccountID {
		return api.Video{}, api.ErrForbidden
	}
	if effectiveStatus(cur) == api.StatusPublished {
		return api.Video{}, api.ErrAlreadyPublished
	}
	var updated videoDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("videoUuid", videoUUID), datastore.Ne("status", api.StatusPublished)),
		datastore.NewMutation().
			Set("scheduledPublishAt", scheduledPublishAt).
			Set("editDateTime", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Video{}, api.ErrAlreadyPublished
	}
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

// CancelSchedule clears scheduledPublishAt; if the video was already approved in
// status "scheduled", it moves back to "draft" so it never publishes unintentionally.
func (s *VideoStore) CancelSchedule(ctx context.Context, videoUUID, actorAccountID string, now int64) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	col := st.Collection("videos")
	var cur videoDoc
	if err := col.FindOne(ctx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Video{}, api.ErrNotFound
		}
		return api.Video{}, err
	}
	if cur.AuthorAccountID != actorAccountID {
		return api.Video{}, api.ErrForbidden
	}
	curSt := effectiveStatus(cur)
	if curSt == api.StatusPublished {
		return api.Video{}, api.ErrAlreadyPublished
	}
	mut := datastore.NewMutation().Set("editDateTime", now).Unset("scheduledPublishAt")
	if curSt == api.StatusScheduled {
		mut = mut.Set("status", api.StatusDraft).Set("pendingReview", false)
	}
	var updated videoDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("videoUuid", videoUUID), datastore.Eq("status", curSt)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Video{}, api.ErrInvalidState
	}
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

// PublishDueScheduled atomically promotes scheduled videos whose scheduledPublishAt <= now
// into published state, invalidates detail cache, and reconciles search indexing.
func (s *VideoStore) PublishDueScheduled(ctx context.Context, now int64) (int, error) {
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	col := st.Collection("videos")
	var due []videoDoc
	if err := col.Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.StatusScheduled),
			datastore.Gt("scheduledPublishAt", int64(0)),
			datastore.Lte("scheduledPublishAt", now),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("scheduledPublishAt")},
			Limit: sweepBatchLimit,
		},
		&due,
	); err != nil {
		return 0, err
	}
	promoted := 0
	for _, item := range due {
		var updated videoDoc
		err := s.withTx(ctx, func(tx context.Context) error {
			err := col.FindOneAndUpdate(
				tx,
				datastore.And(
					datastore.Eq("videoUuid", item.VideoUUID),
					datastore.Eq("status", api.StatusScheduled),
					datastore.Lte("scheduledPublishAt", now),
				),
				datastore.NewMutation().
					Set("status", api.StatusPublished).
					Set("pendingReview", false).
					Set("uploadDate", now).
					Set("editDateTime", now).
					Unset("scheduledPublishAt"),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(err, datastore.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() && isSearchIndexable(updated, now) {
				if err := s.Intents.Fence(tx, updated.VideoID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return promoted, err
		}
		if updated.VideoUUID == "" {
			continue
		}
		promoted++
		s.invalidateCache(updated.VideoUUID, updated.VideoID)
		if isSearchIndexable(updated, now) {
			s.syncSearchIndex(ctx, updated, now)
		}
	}
	return promoted, nil
}

// ExpireDueStories atomically archives expired stories to private visibility,
// invalidates detail cache, and removes them from the search index.
func (s *VideoStore) ExpireDueStories(ctx context.Context, now int64) (int, error) {
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	col := st.Collection("videos")
	var expired []videoDoc
	if err := col.Find(
		ctx,
		datastore.And(
			datastore.Eq("format", api.FormatStory),
			datastore.Gt("expiresAt", int64(0)),
			datastore.Lte("expiresAt", now),
			datastore.Ne("visibility", api.VisibilityPrivate),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("expiresAt")},
			Limit: sweepBatchLimit,
		},
		&expired,
	); err != nil {
		return 0, err
	}
	archived := 0
	for _, item := range expired {
		var updated videoDoc
		err := s.withTx(ctx, func(tx context.Context) error {
			err := col.FindOneAndUpdate(
				tx,
				datastore.And(
					datastore.Eq("videoUuid", item.VideoUUID),
					datastore.Eq("format", api.FormatStory),
					datastore.Gt("expiresAt", int64(0)),
					datastore.Lte("expiresAt", now),
					datastore.Ne("visibility", api.VisibilityPrivate),
				),
				datastore.NewMutation().
					Set("visibility", api.VisibilityPrivate).
					Set("storyArchivedAt", now).
					Set("editDateTime", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(err, datastore.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
				if err := s.Intents.Fence(tx, updated.VideoID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return archived, err
		}
		if updated.VideoUUID == "" {
			continue
		}
		archived++
		s.invalidateCache(updated.VideoUUID, updated.VideoID)
		s.syncSearchIndex(ctx, updated, now)
	}
	return archived, nil
}

// UnlockWithPassword verifies a password-protected video's Argon2id password and returns a 24h signed token.
func (s *VideoStore) UnlockWithPassword(ctx context.Context, ref, password string, now int64) (api.UnlockResult, error) {
	filter, _, ok := parseVideoRefFilter(ref)
	if !ok {
		return api.UnlockResult{}, api.ErrNotFound
	}
	st, err := s.requireStore()
	if err != nil {
		return api.UnlockResult{}, err
	}
	col := st.Collection("videos")
	var doc videoDoc
	err = col.FindOne(ctx, datastore.And(filter, publishedStatusFilter()), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.UnlockResult{}, api.ErrNotFound
	}
	if err != nil {
		return api.UnlockResult{}, err
	}
	if effectiveVisibility(doc) != api.VisibilityPassword || doc.AccessPasswordHash == "" {
		return api.UnlockResult{}, api.ErrInvalidState
	}
	if !VerifyAccessPassword(doc.AccessPasswordHash, password) {
		return api.UnlockResult{}, api.ErrInvalidPassword
	}
	secret := doc.UnlockSecret
	if secret == "" {
		secret, err = GenerateUnlockSecret()
		if err != nil {
			return api.UnlockResult{}, err
		}
		_, _ = col.UpdateOne(
			ctx,
			datastore.And(
				datastore.Eq("videoUuid", doc.VideoUUID),
				datastore.Or(datastore.Exists("unlockSecret", false), datastore.InAny("unlockSecret", "", nil)),
			),
			datastore.NewMutation().Set("unlockSecret", secret),
			false,
		)
	}
	expiresAt := now + unlockTokenTTL.Milliseconds()
	token, err := SignUnlockToken(doc.VideoUUID, secret, expiresAt)
	if err != nil {
		return api.UnlockResult{}, err
	}
	return api.UnlockResult{AccessToken: token, ExpiresAt: expiresAt}, nil
}

// VerifyUnlockToken validates a stateless HMAC-SHA256 unlock token against the video's stored unlockSecret.
func (s *VideoStore) VerifyUnlockToken(ctx context.Context, videoUUID, token string) (bool, error) {
	if strings.TrimSpace(videoUUID) == "" || strings.TrimSpace(token) == "" {
		return false, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return false, err
	}
	var doc struct {
		VideoUUID    string `store:"videoUuid"`
		Visibility   string `store:"visibility"`
		UnlockSecret string `store:"unlockSecret"`
	}
	err = st.Collection("videos").FindOne(
		ctx,
		datastore.Eq("videoUuid", strings.ToLower(strings.TrimSpace(videoUUID))),
		datastore.FindOneOptions{Projection: []string{"videoUuid", "visibility", "unlockSecret"}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if NormalizeVisibility(doc.Visibility) != api.VisibilityPassword {
		return false, nil
	}
	return VerifyUnlockTokenSignature(doc.VideoUUID, doc.UnlockSecret, token, s.nowMillis()), nil
}

// ResolveAccess implements videos.access@1.0.0 for sibling leaves without exposing secret hashes.
func (s *VideoStore) ResolveAccess(ctx context.Context, ref string) (api.VideoAccessInfo, bool, error) {
	v, err := s.GetByRef(ctx, ref, false)
	if errors.Is(err, api.ErrNotFound) {
		v, err = s.GetByRef(ctx, ref, true)
	}
	if errors.Is(err, api.ErrNotFound) {
		return api.VideoAccessInfo{}, false, nil
	}
	if err != nil {
		return api.VideoAccessInfo{}, false, err
	}
	coCreators := make([]string, 0, len(v.AcceptedParticipantAccountIDs))
	for _, id := range v.AcceptedParticipantAccountIDs {
		if id != "" && id != v.AuthorAccountID {
			coCreators = append(coCreators, id)
		}
	}
	partIDs := make([]string, 0, len(v.Parts))
	partLinks := make(map[string]string, len(v.Parts))
	for _, p := range v.Parts {
		pid := strconv.Itoa(p.PartID)
		partIDs = append(partIDs, pid)
		partLinks[pid] = p.Link
	}
	vis := v.Visibility
	if v.Format == api.FormatStory && v.ExpiresAt > 0 && v.ExpiresAt <= s.nowMillis() {
		vis = api.VisibilityPrivate
	}
	return api.VideoAccessInfo{
		VideoUUID:         v.VideoUUID,
		VideoID:           v.VideoID,
		ShortCode:         v.ShortCode,
		AuthorAccountID:   v.AuthorAccountID,
		AuthorUID:         v.AuthorUID,
		CoCreatorIDs:      coCreators,
		Status:            v.Status,
		Visibility:        vis,
		AgeRating:         v.AgeRating,
		YouthPoolApproved: v.YouthPoolApproved,
		DurationSeconds:   v.Duration,
		PartIDs:           partIDs,
		PartLinks:         partLinks,
		CommentPolicyMode: v.CommentPolicy.Mode,
		CommentMinDays:    v.CommentPolicy.MinFollowDays,
	}, true, nil
}

// ListShortsCursor returns a cursor-paginated feed of published public vertical short videos.
func (s *VideoStore) ListShortsCursor(ctx context.Context, q api.ShortsCursorQuery) ([]api.Video, bool, error) {
	if q.Limit <= 0 {
		return []api.Video{}, false, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	col := st.Collection("videos")
	clauses := []datastore.Filter{
		publishedStatusFilter(),
		publicVisibilityFilter(),
		datastore.Eq("format", api.FormatShortVertical),
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("uploaderUUID", q.BlockedAuthors))
	}
	if len(q.BlockedTags) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTags))
	}
	if q.HasCursor {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("uploadDate", q.BeforeUploadedAt),
			datastore.And(datastore.Eq("uploadDate", q.BeforeUploadedAt), datastore.Lt("videoId", q.BeforeVideoID)),
		))
	}
	var docs []videoDoc
	if err := col.Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId")},
		Limit: int64(q.Limit) + 1,
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > q.Limit
	if hasMore {
		docs = docs[:q.Limit]
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, hasMore, nil
}

// ListActiveStories returns published unexpired stories where expiresAt > now.
func (s *VideoStore) ListActiveStories(ctx context.Context, q api.StoriesQuery) ([]api.Video, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	now := q.Now
	if now <= 0 {
		now = s.nowMillis()
	}
	col := st.Collection("videos")
	clauses := []datastore.Filter{
		publishedStatusFilter(),
		datastore.Eq("format", api.FormatStory),
		datastore.Gt("expiresAt", now),
	}
	if !q.IncludePrivate {
		if q.IncludeFollow {
			clauses = append(clauses, datastore.Or(
				datastore.Exists("visibility", false),
				datastore.Eq("visibility", ""),
				datastore.Eq("visibility", api.VisibilityPublic),
				datastore.Eq("visibility", api.VisibilityFollowersOnly),
			))
		} else {
			clauses = append(clauses, publicVisibilityFilter())
		}
	}
	authorAccountID := strings.TrimSpace(q.AuthorAccountID)
	if authorAccountID == "" && q.AuthorUID != nil {
		authorAccountID = s.ResolveAccountIDByUID(ctx, *q.AuthorUID)
	}
	if authorAccountID != "" || q.AuthorUID != nil {
		clauses = append(clauses, authorIdentityFilter(authorAccountID, q.AuthorUID))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("uploaderUUID", q.BlockedAuthors))
	}
	if len(q.BlockedTags) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTags))
	}
	filter := datastore.And(clauses...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

// ListMyArchivedStories returns the author's expired or archived stories.
func (s *VideoStore) ListMyArchivedStories(ctx context.Context, authorAccountID string, now int64, page, pageSize int) ([]api.Video, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection("videos")
	filter := datastore.And(
		datastore.Eq("uploaderUUID", authorAccountID),
		datastore.Eq("format", api.FormatStory),
		datastore.Or(
			datastore.Gt("storyArchivedAt", int64(0)),
			datastore.And(datastore.Gt("expiresAt", int64(0)), datastore.Lte("expiresAt", now)),
		),
	)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("storyArchivedAt"), datastore.Desc("expiresAt")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

func rebuildAcceptedParticipants(doc videoDoc) ([]string, []int64) {
	accIDs := make([]string, 0, len(doc.Collaborators)+1)
	accUIDs := make([]int64, 0, len(doc.Collaborators)+1)
	if doc.AuthorAccountID != "" {
		accIDs = append(accIDs, doc.AuthorAccountID)
	}
	if doc.AuthorUID > 0 {
		accUIDs = append(accUIDs, doc.AuthorUID)
	}
	for _, c := range doc.Collaborators {
		if c.Status != api.CollaboratorAccepted {
			continue
		}
		if c.AccountID != "" && !slices.Contains(accIDs, c.AccountID) {
			accIDs = append(accIDs, c.AccountID)
		}
		if c.UID > 0 && !slices.Contains(accUIDs, c.UID) {
			accUIDs = append(accUIDs, c.UID)
		}
	}
	return accIDs, accUIDs
}

// InviteCollaborator adds or re-invites a co-creator on an owned video (max 10 active/pending).
func (s *VideoStore) InviteCollaborator(ctx context.Context, in api.InviteCollaboratorInput) (api.Video, error) {
	role := strings.TrimSpace(in.Role)
	if role == "" || utf8.RuneCountInString(role) > 40 || in.TargetAccountID == "" || in.TargetUID <= 0 {
		return api.Video{}, api.ErrInvalidInput
	}
	if in.TargetAccountID == in.OwnerAccountID {
		return api.Video{}, api.ErrInvalidInput
	}
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, datastore.Eq("videoUuid", in.VideoUUID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.OwnerAccountID {
			return api.ErrForbidden
		}
		activeCount := 0
		foundIdx := -1
		for i, c := range cur.Collaborators {
			if c.AccountID == in.TargetAccountID || c.UID == in.TargetUID {
				foundIdx = i
			}
			if c.Status == api.CollaboratorPending || c.Status == api.CollaboratorAccepted {
				activeCount++
			}
		}
		if foundIdx >= 0 {
			existing := cur.Collaborators[foundIdx]
			if existing.Status != api.CollaboratorPending && existing.Status != api.CollaboratorAccepted && activeCount >= MaxCollaboratorsCount {
				return api.ErrCollaboratorLimit
			}
			cur.Collaborators[foundIdx] = collaboratorDoc{
				AccountID: in.TargetAccountID,
				UID:       in.TargetUID,
				Role:      role,
				Status:    api.CollaboratorPending,
				InvitedAt: in.Now,
			}
		} else {
			if activeCount >= MaxCollaboratorsCount {
				return api.ErrCollaboratorLimit
			}
			cur.Collaborators = append(cur.Collaborators, collaboratorDoc{
				AccountID: in.TargetAccountID,
				UID:       in.TargetUID,
				Role:      role,
				Status:    api.CollaboratorPending,
				InvitedAt: in.Now,
			})
		}
		accIDs, accUIDs := rebuildAcceptedParticipants(cur)
		return col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", in.VideoUUID),
			datastore.NewMutation().
				Set("collaborators", cur.Collaborators).
				Set("acceptedParticipantAccountIds", accIDs).
				Set("acceptedParticipantUids", accUIDs).
				Set("editDateTime", in.Now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

// RemoveCollaborator revokes a co-creator (callable by the owner or by the co-creator themselves).
func (s *VideoStore) RemoveCollaborator(ctx context.Context, videoUUID, actorAccountID string, targetUID int64, now int64) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		idx := -1
		for i, c := range cur.Collaborators {
			if c.UID == targetUID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return api.ErrCollaboratorNotFound
		}
		if cur.AuthorAccountID != actorAccountID && cur.Collaborators[idx].AccountID != actorAccountID {
			return api.ErrForbidden
		}
		cur.Collaborators[idx].Status = api.CollaboratorRevoked
		cur.Collaborators[idx].RespondedAt = now
		accIDs, accUIDs := rebuildAcceptedParticipants(cur)
		return col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", videoUUID),
			datastore.NewMutation().
				Set("collaborators", cur.Collaborators).
				Set("acceptedParticipantAccountIds", accIDs).
				Set("acceptedParticipantUids", accUIDs).
				Set("editDateTime", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

// ListMyCollaborations returns videos where the caller is listed as a collaborator.
func (s *VideoStore) ListMyCollaborations(ctx context.Context, accountID, status string, page, pageSize int) ([]api.CollaborationEntry, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection("videos")
	elem := datastore.Eq("accountId", accountID)
	if status != "" && status != "all" {
		elem = datastore.And(elem, datastore.Eq("status", status))
	}
	filter := datastore.ElemMatch("collaborators", elem)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.CollaborationEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("editDateTime"), datastore.Desc("videoUuid")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.CollaborationEntry, 0, len(docs))
	for _, d := range docs {
		v := toAPIVideo(d)
		var matched api.Collaborator
		for _, c := range v.Collaborators {
			if c.AccountID == accountID {
				matched = c
				break
			}
		}
		out = append(out, api.CollaborationEntry{Video: v, Collaborator: matched})
	}
	return out, total, nil
}

// RespondCollaboration accepts or declines a pending co-creator invitation.
func (s *VideoStore) RespondCollaboration(ctx context.Context, videoUUID, accountID string, uid int64, accept bool, now int64) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		idx := -1
		for i, c := range cur.Collaborators {
			if c.AccountID == accountID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return api.ErrCollaboratorNotFound
		}
		if cur.Collaborators[idx].Status != api.CollaboratorPending {
			return api.ErrInvalidState
		}
		if accept {
			cur.Collaborators[idx].Status = api.CollaboratorAccepted
		} else {
			cur.Collaborators[idx].Status = api.CollaboratorDeclined
		}
		if cur.Collaborators[idx].UID <= 0 && uid > 0 {
			cur.Collaborators[idx].UID = uid
		}
		cur.Collaborators[idx].RespondedAt = now
		accIDs, accUIDs := rebuildAcceptedParticipants(cur)
		return col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", videoUUID),
			datastore.NewMutation().
				Set("collaborators", cur.Collaborators).
				Set("acceptedParticipantAccountIds", accIDs).
				Set("acceptedParticipantUids", accUIDs).
				Set("editDateTime", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

// UpdatePartChapters validates and saves chapters and OP/ED segments for one video part.
func (s *VideoStore) UpdatePartChapters(ctx context.Context, in api.UpdatePartChaptersInput) (api.VideoPart, error) {
	filter, _, ok := parseVideoRefFilter(in.VideoRef)
	if !ok {
		return api.VideoPart{}, api.ErrNotFound
	}
	st, err := s.requireStore()
	if err != nil {
		return api.VideoPart{}, err
	}
	var updatedPart api.VideoPart
	var updatedDoc videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, filter, datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		allowed := in.IsAdmin || cur.AuthorAccountID == in.ActorAccountID || slices.Contains(cur.AcceptedParticipantAccountIDs, in.ActorAccountID)
		if !allowed {
			return api.ErrForbidden
		}
		partIdx := -1
		for i, p := range cur.Parts {
			if p.PartID == in.PartID {
				partIdx = i
				break
			}
		}
		if partIdx < 0 {
			return api.ErrPartNotFound
		}
		maxDur := cur.Parts[partIdx].Duration
		if maxDur <= 0 {
			maxDur = cur.Duration
		}
		chDocs, segDoc, vErr := ValidatePartChaptersAndSegments(in.Chapters, in.Segments, maxDur)
		if vErr != nil {
			return vErr
		}
		cur.Parts[partIdx].Chapters = chDocs
		cur.Parts[partIdx].Segments = segDoc
		if err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", cur.VideoUUID),
			datastore.NewMutation().
				Set("videoPart", cur.Parts).
				Set("editDateTime", in.Now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedDoc,
		); err != nil {
			return err
		}
		updatedPart = toAPIPart(updatedDoc.Parts[partIdx])
		return nil
	})
	if err != nil {
		return api.VideoPart{}, err
	}
	s.invalidateCache(updatedDoc.VideoUUID, updatedDoc.VideoID)
	return updatedPart, nil
}

func spaceWorksFilter(q content.SpaceQuery, isFollower bool, now int64) datastore.Filter {
	isOwner := q.ViewerAccountID != "" && q.ViewerAccountID == q.AuthorAccountID
	clauses := []datastore.Filter{
		datastore.Or(
			datastore.Eq("uploaderUUID", q.AuthorAccountID),
			datastore.Eq("acceptedParticipantAccountIds", q.AuthorAccountID),
		),
		publishedStatusFilter(),
		activeStoryFilter(now),
	}
	if !isOwner {
		if isFollower {
			clauses = append(clauses, datastore.Or(
				datastore.Exists("visibility", false),
				datastore.Eq("visibility", ""),
				datastore.Eq("visibility", api.VisibilityPublic),
				datastore.Eq("visibility", api.VisibilityFollowersOnly),
			))
		} else {
			clauses = append(clauses, publicVisibilityFilter())
		}
	}
	if q.MinCreatedAt > 0 {
		clauses = append(clauses, datastore.Gte("uploadDate", q.MinCreatedAt))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
		))
	}
	return datastore.And(clauses...)
}

func toWorkSummary(d videoDoc) content.WorkSummary {
	sc := ""
	if d.VideoID > 0 {
		sc, _ = shortcode.Encode(d.VideoID)
	}
	return content.WorkSummary{
		Kind:            "video",
		ID:              d.VideoUUID,
		ShortCode:       sc,
		Title:           d.Title,
		Summary:         d.Description,
		CoverURL:        d.Cover,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Visibility:      effectiveVisibility(d),
		AgeRating:       effectiveAgeRating(d),
		YouthApproved:   d.YouthPoolApproved,
		Popularity:      d.WatchedCount,
		CreatedAt:       d.UploadedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s *VideoStore) ListWorksForSpace(ctx context.Context, q content.SpaceQuery, isFollower bool, now int64) ([]content.WorkSummary, bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	filter := spaceWorksFilter(q, isFollower, now)
	sortField := "uploadDate"
	if q.Sort == "popular" {
		sortField = "watchedCount"
	}
	if q.CursorID != "" {
		filter = datastore.And(filter, datastore.Or(
			datastore.Lt(sortField, q.CursorTime),
			datastore.And(datastore.Eq(sortField, q.CursorTime), datastore.Lt("videoUuid", q.CursorID)),
		))
	}
	var docs []videoDoc
	if err := st.Collection("videos").Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc(sortField), datastore.Desc("videoUuid")},
		Limit: int64(limit) + 1,
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	out := make([]content.WorkSummary, 0, len(docs))
	for _, d := range docs {
		out = append(out, toWorkSummary(d))
	}
	return out, hasMore, nil
}

func (s *VideoStore) CountWorksForSpace(ctx context.Context, q content.SpaceQuery, isFollower bool, now int64) (int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	return st.Collection("videos").Count(ctx, spaceWorksFilter(q, isFollower, now))
}

func (s *VideoStore) loadByIDsOrRefs(ctx context.Context, ids []string) ([]videoDoc, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var vidIDs []int64
	var uuids []string
	for _, raw := range ids {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		if strings.HasPrefix(ref, shortcode.Prefix) {
			if id, e := shortcode.Decode(ref); e == nil {
				vidIDs = append(vidIDs, id)
			}
		} else if id, e := strconv.ParseInt(ref, 10, 64); e == nil && id > 0 {
			vidIDs = append(vidIDs, id)
		} else {
			uuids = append(uuids, strings.ToLower(ref))
		}
	}
	var orClauses []datastore.Filter
	if len(vidIDs) > 0 {
		orClauses = append(orClauses, datastore.In("videoId", vidIDs))
	}
	if len(uuids) > 0 {
		orClauses = append(orClauses, datastore.In("videoUuid", uuids))
	}
	if len(orClauses) == 0 {
		return nil, nil
	}
	var docs []videoDoc
	if err := st.Collection("videos").Find(
		ctx,
		datastore.And(publishedStatusFilter(), datastore.Or(orClauses...)),
		datastore.FindOptions{},
		&docs,
	); err != nil {
		return nil, err
	}
	return docs, nil
}

func (s *VideoStore) canViewerSeeDoc(ctx context.Context, d videoDoc, viewerAccountID string, isFollowing func(context.Context, string) (bool, error), now int64) (bool, string) {
	if effectiveStatus(d) != api.StatusPublished {
		return false, "unavailable"
	}
	if viewerAccountID != "" && (viewerAccountID == d.AuthorAccountID || slices.Contains(d.AcceptedParticipantAccountIDs, viewerAccountID)) {
		return true, ""
	}
	if isStoryExpired(d, now) {
		return false, "expired"
	}
	switch effectiveVisibility(d) {
	case api.VisibilityPublic, api.VisibilityUnlisted:
		return true, ""
	case api.VisibilityPrivate:
		return false, "private"
	case api.VisibilityPassword:
		return false, "password_required"
	case api.VisibilityFollowersOnly:
		if viewerAccountID == "" || isFollowing == nil {
			return false, "followers_only"
		}
		ok, err := isFollowing(ctx, d.AuthorAccountID)
		if err != nil || !ok {
			return false, "followers_only"
		}
		return true, ""
	case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
		if d.IsTrialPreview {
			return true, ""
		}
		return false, "entitlement_required"
	default:
		return false, "unavailable"
	}
}

func (s *VideoStore) ResolveWorksForSpace(ctx context.Context, viewerAccountID string, ids []string, isFollowing func(context.Context, string) (bool, error), now int64) (map[string]content.WorkSummary, error) {
	docs, err := s.loadByIDsOrRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]content.WorkSummary, len(docs))
	for _, d := range docs {
		ok, _ := s.canViewerSeeDoc(ctx, d, viewerAccountID, isFollowing, now)
		if !ok {
			continue
		}
		w := toWorkSummary(d)
		out[d.VideoUUID] = w
		if d.VideoID > 0 {
			out[strconv.FormatInt(d.VideoID, 10)] = w
			if w.ShortCode != "" {
				out[w.ShortCode] = w
			}
		}
	}
	return out, nil
}

func (s *VideoStore) BatchResolveEmbeds(ctx context.Context, viewerAccountID string, ids []string, isFollowing func(context.Context, string) (bool, error), now int64) (map[string]content.EmbedCard, error) {
	docs, err := s.loadByIDsOrRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]videoDoc, len(docs)*3)
	for _, d := range docs {
		byKey[strings.ToLower(d.VideoUUID)] = d
		if d.VideoID > 0 {
			byKey[strconv.FormatInt(d.VideoID, 10)] = d
			if sc, e := shortcode.Encode(d.VideoID); e == nil {
				byKey[sc] = d
			}
		}
	}
	out := make(map[string]content.EmbedCard, len(ids))
	for _, raw := range ids {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		lookup := ref
		if !strings.HasPrefix(ref, shortcode.Prefix) {
			lookup = strings.ToLower(ref)
		}
		d, found := byKey[lookup]
		if !found {
			out[raw] = content.EmbedCard{Kind: "video", ID: raw, Available: false, Reason: "not_found"}
			continue
		}
		ok, reason := s.canViewerSeeDoc(ctx, d, viewerAccountID, isFollowing, now)
		if !ok {
			out[raw] = content.EmbedCard{Kind: "video", ID: raw, Available: false, Reason: reason}
			continue
		}
		out[raw] = content.EmbedCard{
			Kind:      "video",
			ID:        d.VideoUUID,
			Title:     d.Title,
			Summary:   d.Description,
			CoverURL:  d.Cover,
			AuthorUID: d.AuthorUID,
			Available: true,
		}
	}
	return out, nil
}

// ExportAccountVideos exports the user's authored videos for dataexport.sources@1
// while strictly redacting password hashes and unlock secrets.
func (s *VideoStore) ExportAccountVideos(ctx context.Context, accountID string) ([]byte, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var docs []videoDoc
	if err := st.Collection("videos").Find(
		ctx,
		datastore.Eq("uploaderUUID", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("uploadDate")}},
		&docs,
	); err != nil {
		return nil, err
	}
	type exportedVideo struct {
		VideoUUID          string          `json:"videoUuid"`
		VideoID            int64           `json:"videoId,omitempty"`
		ShortCode          string          `json:"shortCode,omitempty"`
		Status             string          `json:"status"`
		Visibility         string          `json:"visibility"`
		Format             string          `json:"format"`
		AgeRating          string          `json:"ageRating"`
		Title              string          `json:"title"`
		Description        string          `json:"description,omitempty"`
		Category           string          `json:"category,omitempty"`
		Duration           float64         `json:"duration"`
		TagIDs             []int64         `json:"tagIds"`
		WatchedCount       int64           `json:"watchedCount"`
		UploadedAt         int64           `json:"uploadedAt"`
		UpdatedAt          int64           `json:"updatedAt"`
		ScheduledPublishAt int64           `json:"scheduledPublishAt,omitempty"`
		ExpiresAt          int64           `json:"expiresAt,omitempty"`
		Parts              []api.VideoPart `json:"parts,omitempty"`
	}
	rows := make([]exportedVideo, 0, len(docs))
	for _, d := range docs {
		v := toAPIVideo(d)
		rows = append(rows, exportedVideo{
			VideoUUID:          v.VideoUUID,
			VideoID:            v.VideoID,
			ShortCode:          v.ShortCode,
			Status:             v.Status,
			Visibility:         v.Visibility,
			Format:             v.Format,
			AgeRating:          v.AgeRating,
			Title:              v.Title,
			Description:        v.Description,
			Category:           v.Category,
			Duration:           v.Duration,
			TagIDs:             v.TagIDs,
			WatchedCount:       v.WatchedCount,
			UploadedAt:         v.UploadedAt,
			UpdatedAt:          v.UpdatedAt,
			ScheduledPublishAt: v.ScheduledPublishAt,
			ExpiresAt:          v.ExpiresAt,
			Parts:              v.Parts,
		})
	}
	return json.Marshal(struct {
		Videos []exportedVideo `json:"videos"`
	}{Videos: rows})
}

// CleanupAccountVideos removes the account's private and draft videos while keeping
// published non-private videos intact for accounts.cleanup@1.
func (s *VideoStore) CleanupAccountVideos(ctx context.Context, accountID string, now int64) error {
	if strings.TrimSpace(accountID) == "" {
		return nil
	}
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	filter := datastore.And(
		datastore.Eq("uploaderUUID", accountID),
		datastore.Or(
			datastore.Eq("status", api.StatusDraft),
			datastore.Eq("visibility", api.VisibilityPrivate),
		),
	)
	var docs []videoDoc
	if err := st.Collection("videos").Find(ctx, filter, datastore.FindOptions{}, &docs); err != nil {
		return err
	}
	for _, d := range docs {
		if _, err := s.DeleteByUUID(ctx, d.VideoUUID, accountID, true, now); err != nil && !errors.Is(err, api.ErrNotFound) {
			return err
		}
	}
	return nil
}

// ListVideosByTagIDs serves passive tags.content-sources@1 (Kind: "video") by querying
// published, public, unexpired videos matching any of q.TagIDs while honoring YouthOnly,
// BlockedAuthors, and BlockedTagIDs.
func (s *VideoStore) ListVideosByTagIDs(ctx context.Context, q content.TagContentQuery, now int64) ([]content.TagWorkItem, bool, error) {
	if len(q.TagIDs) == 0 {
		return []content.TagWorkItem{}, false, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}

	clauses := []datastore.Filter{
		publishedStatusFilter(),
		publicVisibilityFilter(),
		activeStoryFilter(now),
		datastore.In("tagIds", q.TagIDs),
	}
	if len(q.BlockedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTagIDs))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("uploaderUUID", q.BlockedAuthors))
	}

	sortSpec := []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoUuid")}
	if strings.EqualFold(strings.TrimSpace(q.Sort), "hot") {
		sortSpec = []datastore.SortField{datastore.Desc("watchedCount"), datastore.Desc("uploadDate"), datastore.Desc("videoUuid")}
	} else if q.HasCursor {
		if beforeID := strings.TrimSpace(q.BeforeID); beforeID != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Lt("uploadDate", q.BeforeTime),
				datastore.And(datastore.Eq("uploadDate", q.BeforeTime), datastore.Lt("videoUuid", beforeID)),
			))
		} else {
			clauses = append(clauses, datastore.Lt("uploadDate", q.BeforeTime))
		}
	}

	var docs []videoDoc
	if err := st.Collection("videos").Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit) + 1,
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}

	out := make([]content.TagWorkItem, 0, len(docs))
	for _, d := range docs {
		sc := ""
		if d.VideoID > 0 {
			sc, _ = shortcode.Encode(d.VideoID)
		}
		out = append(out, content.TagWorkItem{
			Kind:            "video",
			ID:              d.VideoUUID,
			ShortCode:       sc,
			Title:           d.Title,
			Summary:         d.Description,
			CoverURL:        d.Cover,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
			TagIDs:          slices.Clone(d.TagIDs),
			Popularity:      d.WatchedCount,
			PublishedAt:     d.UploadedAt,
		})
	}
	return out, hasMore, nil
}

// CountVideosByTagIDs counts published, public, unexpired videos matching any of tagIDs
// for passive tags.content-sources@1 aggregation counts.
func (s *VideoStore) CountVideosByTagIDs(ctx context.Context, tagIDs []int64, now int64) (int64, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	filter := datastore.And(
		publishedStatusFilter(),
		publicVisibilityFilter(),
		activeStoryFilter(now),
		datastore.In("tagIds", tagIDs),
	)
	return st.Collection("videos").Count(ctx, filter)
}

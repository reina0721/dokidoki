package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/richparse"
)

const (
	maxCommentVoteUpsertRetries = 4
	maxPreviewReplies           = 5
	maxCommentImages            = 4
	commentImageAssetPurpose    = "comment-image"
	millisPerDay                = int64(86400 * 1000)
)

type ResolvedVideo = domain.ResolvedVideo

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type ProfileCard = domain.ProfileCard

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// UsernameMatch structurally matches profiles.username-lookup@1.0.0.
type UsernameMatch = struct {
	AccountID string
	UID       int64
	Username  string
}

type UsernameLookup interface {
	ResolveByUsername(ctx context.Context, username string) (UsernameMatch, bool, error)
	BatchByUsernames(ctx context.Context, usernames []string) (map[string]UsernameMatch, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.0.0.
type InteractionPrivacy = domain.InteractionPrivacy

type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (RuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// FollowingChecker structurally matches relationships.following@1.0.0.
type FollowingChecker interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

// MutualChecker structurally matches relationships.mutual@1.0.0.
type MutualChecker interface {
	IsMutual(ctx context.Context, accountA, accountB string) (bool, error)
	FollowedSince(ctx context.Context, followerAccountID, targetAccountID string) (int64, bool, error)
}

// AssetReferences structurally matches assets.references@1.0.0.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// StickerValidator structurally matches stickers.validate@1.0.0.
type StickerValidator interface {
	StickerAllowed(ctx context.Context, accountID, stickerID string) (bool, error)
}

// OfficialBadge structurally matches badges.summary@1.0.0.
type OfficialBadge = struct {
	Tier     string
	Title    string
	Category string
}

type BadgeReader interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]OfficialBadge, error)
}

// EquippedDecorations structurally matches decorations.equipped@1.0.0.
type EquippedDecorations = struct {
	AvatarFrame   string
	SpaceBg       string
	CommentBubble string
	NicknameColor string
	FanBadge      string
}

type DecorationReader interface {
	BatchEquippedByAccountIDs(ctx context.Context, accountIDs []string) (map[string]EquippedDecorations, error)
}

type CommentStore struct {
	Store              datastore.Store
	Targets            api.TargetRegistry
	Resolver           VideoResolver
	Profiles           ProfileCards
	UsernameLookup     UsernameLookup
	InteractionPrivacy InteractionPrivacyReader
	Blocking           ContentPolicy
	Relations          BlockRelations
	Following          FollowingChecker
	Mutual             MutualChecker
	AssetRefs          AssetReferences
	Stickers           StickerValidator
	Badges             BadgeReader
	Decorations        DecorationReader
	Observer           telemetry.Observer
}

type timestampDoc struct {
	Raw     string  `store:"raw"`
	Seconds float64 `store:"seconds"`
	Offset  int     `store:"offset"`
	Length  int     `store:"length"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
}

type commentDoc struct {
	CommentID            string         `store:"commentId"`
	TargetType           string         `store:"targetType,omitempty"`
	TargetID             string         `store:"targetId,omitempty"`
	TargetOwnerAccountID string         `store:"targetOwnerAccountId,omitempty"`
	VideoUUID            string         `store:"videoUuid,omitempty"`
	VideoID              int64          `store:"videoId,omitempty"`
	Floor                int64          `store:"floor,omitempty"`
	RootCommentID        string         `store:"rootCommentId"`
	ParentCommentID      string         `store:"parentCommentId,omitempty"`
	ReplyToAccountID     string         `store:"replyToAccountId,omitempty"`
	ReplyToUID           int64          `store:"replyToUid,omitempty"`
	ReplyCount           int64          `store:"replyCount"`
	Tombstoned           bool           `store:"tombstoned,omitempty"`
	HotScore             float64        `store:"hotScore"`
	IsTargetAuthor       bool           `store:"isTargetAuthor,omitempty"`
	Pinned               bool           `store:"pinned,omitempty"`
	Featured             bool           `store:"featured,omitempty"`
	AuthorLiked          bool           `store:"authorLiked,omitempty"`
	AuthorReplied        bool           `store:"authorReplied,omitempty"`
	AuthorAccountID      string         `store:"accountId"`
	AuthorUID            int64          `store:"uid"`
	Text                 string         `store:"text"`
	Images               []string       `store:"images,omitempty"`
	StickerID            string         `store:"stickerId,omitempty"`
	Timestamps           []timestampDoc `store:"timestamps,omitempty"`
	MentionAccountIDs    []string       `store:"mentionAccountIds,omitempty"`
	MentionUIDs          []int64        `store:"mentionUids,omitempty"`
	ModerationStatus     string         `store:"moderationStatus,omitempty"`
	BlockID              string         `store:"blockId,omitempty"`
	ParagraphHash        string         `store:"paragraphHash,omitempty"`
	QuoteExcerpt         string         `store:"quoteExcerpt,omitempty"`
	Sage                 bool           `store:"sage,omitempty"`
	IPRegion             *ipRegionDoc   `store:"ipRegion,omitempty"`
	Upvotes              int64          `store:"upvotes"`
	Downvotes            int64          `store:"downvotes"`
	CreatedAt            int64          `store:"createdAt"`
	UpdatedAt            int64          `store:"updatedAt"`
}

func effectiveTarget(d commentDoc) (targetType, targetID string) {
	targetType = d.TargetType
	if targetType == "" {
		targetType = api.DefaultTargetType
	}
	targetID = d.TargetID
	if targetID == "" {
		targetID = d.VideoUUID
	}
	return targetType, targetID
}

func effectiveModerationStatus(status string) string {
	if status == "" {
		return api.ModerationApproved
	}
	return status
}

func toAPIComment(d commentDoc) api.Comment {
	tt, tid := effectiveTarget(d)
	var ts []api.Timestamp
	if len(d.Timestamps) > 0 {
		ts = make([]api.Timestamp, len(d.Timestamps))
		for i, item := range d.Timestamps {
			ts[i] = api.Timestamp{
				Raw:     item.Raw,
				Seconds: item.Seconds,
				Offset:  item.Offset,
				Length:  item.Length,
			}
		}
	}
	var ipReg *api.IPRegion
	if d.IPRegion != nil && (d.IPRegion.CountryCode != "" || d.IPRegion.RegionName != "") {
		ipReg = &api.IPRegion{
			CountryCode: d.IPRegion.CountryCode,
			RegionName:  d.IPRegion.RegionName,
		}
	}
	return api.Comment{
		CommentID:            d.CommentID,
		TargetType:           tt,
		TargetID:             tid,
		TargetOwnerAccountID: d.TargetOwnerAccountID,
		VideoUUID:            d.VideoUUID,
		VideoID:              d.VideoID,
		Floor:                d.Floor,
		RootCommentID:        d.RootCommentID,
		ParentCommentID:      d.ParentCommentID,
		ReplyToAccountID:     d.ReplyToAccountID,
		ReplyToUID:           d.ReplyToUID,
		ReplyCount:           d.ReplyCount,
		Tombstoned:           d.Tombstoned,
		HotScore:             d.HotScore,
		IsTargetAuthor:       d.IsTargetAuthor,
		Pinned:               d.Pinned,
		Featured:             d.Featured,
		AuthorLiked:          d.AuthorLiked,
		AuthorReplied:        d.AuthorReplied,
		AuthorAccountID:      d.AuthorAccountID,
		AuthorUID:            d.AuthorUID,
		Text:                 d.Text,
		Images:               d.Images,
		StickerID:            d.StickerID,
		Timestamps:           ts,
		MentionAccountIDs:    d.MentionAccountIDs,
		MentionUIDs:          d.MentionUIDs,
		ModerationStatus:     effectiveModerationStatus(d.ModerationStatus),
		BlockID:              d.BlockID,
		ParagraphHash:        d.ParagraphHash,
		QuoteExcerpt:         d.QuoteExcerpt,
		Sage:                 d.Sage,
		IPRegion:             ipReg,
		Upvotes:              d.Upvotes,
		Downvotes:            d.Downvotes,
		CreatedAt:            d.CreatedAt,
		UpdatedAt:            d.UpdatedAt,
	}
}

func (s *CommentStore) requireStore() (datastore.Store, error) {
	if s.Store == nil {
		return nil, errors.New("comments datastore unavailable")
	}
	return s.Store, nil
}

func (s *CommentStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func targetNotFoundErr(targetType string) error {
	if targetType == api.DefaultTargetType {
		return api.ErrVideoNotFound
	}
	return api.ErrTargetNotFound
}

func (s *CommentStore) resolveTarget(ctx context.Context, targetType, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, error) {
	tt := strings.ToLower(strings.TrimSpace(targetType))
	if tt == "" {
		tt = api.DefaultTargetType
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return content.ResolvedTarget{}, targetNotFoundErr(tt)
	}
	if s.Targets != nil && s.Targets.Has(tt) {
		resolved, found, err := s.Targets.Resolve(ctx, tt, ref, viewerAccountID, unlockToken)
		if err != nil {
			return content.ResolvedTarget{}, err
		}
		if !found {
			return content.ResolvedTarget{}, targetNotFoundErr(tt)
		}
		if !resolved.Accessible {
			if strings.EqualFold(strings.TrimSpace(resolved.DenyingReason), "blocked") {
				return content.ResolvedTarget{}, api.ErrBlocked
			}
			return content.ResolvedTarget{}, api.ErrTargetInaccessible
		}
		if resolved.TargetType == "" {
			resolved.TargetType = tt
		}
		if resolved.TargetID == "" {
			resolved.TargetID = ref
		}
		return resolved, nil
	}
	if tt == api.DefaultTargetType {
		if s.Resolver == nil {
			return content.ResolvedTarget{}, errors.New("video resolver unavailable")
		}
		v, found, err := s.Resolver.Resolve(ctx, ref)
		if err != nil {
			return content.ResolvedTarget{}, err
		}
		if !found || !v.Published {
			return content.ResolvedTarget{}, api.ErrVideoNotFound
		}
		return content.ResolvedTarget{
			TargetType:     api.DefaultTargetType,
			TargetID:       v.VideoUUID,
			LegacyVideoID:  v.VideoID,
			OwnerAccountID: v.AuthorAccountID,
			OwnerUID:       v.AuthorUID,
			Accessible:     true,
			Policy:         content.CommentPolicy{Mode: api.PolicyOpen},
		}, nil
	}
	return content.ResolvedTarget{}, api.ErrUnsupportedTargetType
}

// resolveCommentOwner returns the owning work author account ID for an existing comment,
// falling back to live target resolution for pre-Wave-5 comments lacking targetOwnerAccountId.
func (s *CommentStore) resolveCommentOwner(ctx context.Context, doc commentDoc, actorAccountID string) string {
	if doc.TargetOwnerAccountID != "" {
		return doc.TargetOwnerAccountID
	}
	tt, tid := effectiveTarget(doc)
	if tid == "" {
		return ""
	}
	if s.Targets != nil && s.Targets.Has(tt) {
		if resolved, found, err := s.Targets.Resolve(ctx, tt, tid, actorAccountID, ""); err == nil && found {
			return resolved.OwnerAccountID
		}
	}
	if tt == api.DefaultTargetType && s.Resolver != nil {
		if v, found, err := s.Resolver.Resolve(ctx, tid); err == nil && found {
			return v.AuthorAccountID
		}
	}
	return ""
}

func targetMatchFilter(targetType, targetID string) datastore.Filter {
	if targetType == api.DefaultTargetType {
		return datastore.Or(
			datastore.And(datastore.Eq("targetType", api.DefaultTargetType), datastore.Eq("targetId", targetID)),
			datastore.And(datastore.Exists("targetType", false), datastore.Eq("videoUuid", targetID)),
			datastore.And(datastore.Eq("targetType", ""), datastore.Eq("videoUuid", targetID)),
		)
	}
	return datastore.And(datastore.Eq("targetType", targetType), datastore.Eq("targetId", targetID))
}

func floorSequenceKey(targetType, targetID string) string {
	if targetType == api.DefaultTargetType {
		return "video-comment:" + targetID
	}
	return "comment:" + targetType + ":" + targetID
}

func (s *CommentStore) evaluateAdmissionPolicy(ctx context.Context, target content.ResolvedTarget, actorAccountID string, now int64) (string, error) {
	// Work owner always bypasses comment admission restrictions on their own work.
	if target.OwnerAccountID != "" && actorAccountID == target.OwnerAccountID {
		return api.ModerationApproved, nil
	}
	mode := strings.ToLower(strings.TrimSpace(target.Policy.Mode))
	switch mode {
	case "", api.PolicyOpen:
		return api.ModerationApproved, nil
	case api.PolicyClosed:
		return "", api.ErrCommentsClosed
	case api.PolicyFollowersOnly:
		if s.Following == nil || target.OwnerAccountID == "" {
			return "", api.ErrFollowersOnly
		}
		ok, err := s.Following.IsFollowing(ctx, actorAccountID, target.OwnerAccountID)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", api.ErrFollowersOnly
		}
		return api.ModerationApproved, nil
	case api.PolicyFollowersMinDays:
		minDays := target.Policy.MinFollowDays
		if minDays <= 0 {
			minDays = 1
		}
		if s.Mutual == nil || target.OwnerAccountID == "" {
			return "", &api.FollowDurationError{RequiredDays: minDays}
		}
		since, following, err := s.Mutual.FollowedSince(ctx, actorAccountID, target.OwnerAccountID)
		if err != nil {
			return "", err
		}
		requiredMillis := int64(minDays) * millisPerDay
		if !following || since <= 0 || now-since < requiredMillis {
			return "", &api.FollowDurationError{RequiredDays: minDays}
		}
		return api.ModerationApproved, nil
	case api.PolicyPreModeration:
		return api.ModerationPending, nil
	default:
		return api.ModerationApproved, nil
	}
}

func (s *CommentStore) resolveMentions(ctx context.Context, authorAccountID string, authorUID int64, text string, explicitUIDs []int64) ([]string, []int64, error) {
	handles := richparse.ExtractMentionHandles(text, richparse.MaxMentions)
	type candidate struct {
		accountID string
		uid       int64
	}
	var candidates []candidate
	seenAcct := make(map[string]struct{}, richparse.MaxMentions)
	addCandidate := func(acctID string, uid int64) {
		if acctID == "" || acctID == authorAccountID || (authorUID > 0 && uid == authorUID) {
			return
		}
		if len(candidates) >= richparse.MaxMentions {
			return
		}
		if _, dup := seenAcct[acctID]; dup {
			return
		}
		seenAcct[acctID] = struct{}{}
		candidates = append(candidates, candidate{accountID: acctID, uid: uid})
	}

	if len(handles) > 0 && s.UsernameLookup != nil {
		matches, err := s.UsernameLookup.BatchByUsernames(ctx, handles)
		if err != nil {
			return nil, nil, err
		}
		for _, h := range handles {
			if m, ok := matches[h]; ok {
				addCandidate(m.AccountID, m.UID)
			}
		}
	}
	if len(explicitUIDs) > 0 && s.Profiles != nil {
		uids := make([]int64, 0, min(len(explicitUIDs), richparse.MaxMentions))
		seenUID := make(map[int64]struct{}, len(explicitUIDs))
		for _, uid := range explicitUIDs {
			if uid <= 0 || uid == authorUID {
				continue
			}
			if _, dup := seenUID[uid]; dup {
				continue
			}
			seenUID[uid] = struct{}{}
			uids = append(uids, uid)
			if len(uids) >= richparse.MaxMentions {
				break
			}
		}
		if len(uids) > 0 {
			cards, err := s.Profiles.BatchByUIDs(ctx, uids)
			if err != nil {
				return nil, nil, err
			}
			for _, uid := range uids {
				if c, ok := cards[uid]; ok {
					addCandidate(c.AccountID, c.UID)
				}
			}
		}
	}
	if len(candidates) == 0 {
		return nil, nil, nil
	}

	var outAccounts []string
	var outUIDs []int64
	for _, cand := range candidates {
		if s.Relations != nil {
			blocked, byOther, _, err := s.Relations.BlockRelations(ctx, authorAccountID, cand.accountID, cand.uid)
			if err != nil {
				return nil, nil, err
			}
			if blocked || byOther {
				continue
			}
		}
		if s.InteractionPrivacy != nil {
			priv, err := s.InteractionPrivacy.InteractionPrivacy(ctx, cand.accountID)
			if err != nil {
				return nil, nil, err
			}
			switch strings.ToLower(strings.TrimSpace(priv.AllowMention)) {
			case "none":
				continue
			case "followers":
				if s.Following == nil {
					continue
				}
				ok, err := s.Following.IsFollowing(ctx, authorAccountID, cand.accountID)
				if err != nil {
					return nil, nil, err
				}
				if !ok {
					continue
				}
			case "mutual":
				if s.Mutual == nil {
					continue
				}
				ok, err := s.Mutual.IsMutual(ctx, authorAccountID, cand.accountID)
				if err != nil {
					return nil, nil, err
				}
				if !ok {
					continue
				}
			}
		}
		outAccounts = append(outAccounts, cand.accountID)
		outUIDs = append(outUIDs, cand.uid)
	}
	return outAccounts, outUIDs, nil
}

// Create posts a root comment or 2-level nested reply on any commentable target.
// Root comments allocate an immutable monotonic floor outside multi-document transactions
// to avoid write conflicts on hot works; child replies set floor = 0 and atomically
// increment their root comment's replyCount.
func (s *CommentStore) Create(ctx context.Context, in api.CreateInput) (api.Comment, error) {
	targetType := strings.ToLower(strings.TrimSpace(in.TargetType))
	if targetType == "" {
		targetType = api.DefaultTargetType
	}
	targetRef := strings.TrimSpace(in.TargetRef)
	if targetRef == "" {
		targetRef = strings.TrimSpace(in.VideoRef)
	}
	target, err := s.resolveTarget(ctx, targetType, targetRef, in.AuthorAccountID, in.UnlockToken)
	if err != nil {
		return api.Comment{}, err
	}

	// Block check against target owner.
	if s.Relations != nil && target.OwnerAccountID != "" && target.OwnerAccountID != in.AuthorAccountID {
		blocked, byOther, _, bErr := s.Relations.BlockRelations(ctx, in.AuthorAccountID, target.OwnerAccountID, target.OwnerUID)
		if bErr != nil {
			return api.Comment{}, bErr
		}
		if blocked || byOther {
			return api.Comment{}, api.ErrBlocked
		}
	}

	// Per-work comment admission policy guard (#50).
	moderationStatus, err := s.evaluateAdmissionPolicy(ctx, target, in.AuthorAccountID, in.Now)
	if err != nil {
		return api.Comment{}, err
	}

	// Sticker entitlement check (#49).
	stickerID := strings.TrimSpace(in.StickerID)
	if stickerID != "" {
		if s.Stickers == nil {
			return api.Comment{}, api.ErrInvalidSticker
		}
		allowed, sErr := s.Stickers.StickerAllowed(ctx, in.AuthorAccountID, stickerID)
		if sErr != nil {
			return api.Comment{}, sErr
		}
		if !allowed {
			return api.Comment{}, api.ErrInvalidSticker
		}
	}

	// Block / Paragraph anchor validation (#51).
	blockID := strings.TrimSpace(in.BlockID)
	if blockID != "" && target.BlockExists != nil && !target.BlockExists(blockID) {
		return api.Comment{}, api.ErrInvalidParagraphAnchor
	}
	paragraphHash := strings.TrimSpace(in.ParagraphHash)
	if paragraphHash != "" && target.ParagraphExists != nil && !target.ParagraphExists(paragraphHash) {
		return api.Comment{}, api.ErrInvalidParagraphAnchor
	}
	quoteExcerpt := strings.TrimSpace(in.QuoteExcerpt)

	st, err := s.requireStore()
	if err != nil {
		return api.Comment{}, err
	}
	commentsCol := st.Collection("video-comments")

	// Two-level nested reply resolution (#46).
	var (
		rootCommentID    string
		parentCommentID  string
		replyToAccountID string
		replyToUID       int64
	)
	if parentID := strings.TrimSpace(in.ParentCommentID); parentID != "" {
		var parent commentDoc
		if err := commentsCol.FindOne(ctx, datastore.Eq("commentId", parentID), datastore.FindOneOptions{}, &parent); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.Comment{}, api.ErrParentNotFound
			}
			return api.Comment{}, err
		}
		ptt, ptid := effectiveTarget(parent)
		if ptt != target.TargetType || ptid != target.TargetID {
			return api.Comment{}, api.ErrInvalidParent
		}
		if parent.Tombstoned {
			return api.Comment{}, api.ErrParentTombstoned
		}
		if effectiveModerationStatus(parent.ModerationStatus) != api.ModerationApproved {
			return api.Comment{}, api.ErrParentNotApproved
		}
		if s.Relations != nil && parent.AuthorAccountID != "" &&
			parent.AuthorAccountID != in.AuthorAccountID &&
			parent.AuthorAccountID != target.OwnerAccountID {
			blocked, byOther, _, bErr := s.Relations.BlockRelations(ctx, in.AuthorAccountID, parent.AuthorAccountID, parent.AuthorUID)
			if bErr != nil {
				return api.Comment{}, bErr
			}
			if blocked || byOther {
				return api.Comment{}, api.ErrBlocked
			}
		}
		if parent.RootCommentID == "" {
			rootCommentID = parent.CommentID
		} else {
			rootCommentID = parent.RootCommentID
		}
		parentCommentID = parent.CommentID
		replyToAccountID = parent.AuthorAccountID
		replyToUID = parent.AuthorUID
		if parent.BlockID != "" {
			if blockID == "" {
				blockID = parent.BlockID
			} else if blockID != parent.BlockID {
				return api.Comment{}, api.ErrInvalidParagraphAnchor
			}
		}
		if parent.ParagraphHash != "" {
			if paragraphHash == "" {
				paragraphHash = parent.ParagraphHash
			} else if paragraphHash != parent.ParagraphHash {
				return api.Comment{}, api.ErrInvalidParagraphAnchor
			}
		}
	}

	// Video timestamps parsing (#49).
	var tsDocs []timestampDoc
	if target.DurationSeconds > 0 {
		parsed := richparse.ParseTimestamps(in.Text, target.DurationSeconds)
		if len(parsed) > 0 {
			tsDocs = make([]timestampDoc, len(parsed))
			for i, item := range parsed {
				tsDocs[i] = timestampDoc{
					Raw:     item.Raw,
					Seconds: item.Seconds,
					Offset:  item.Offset,
					Length:  item.Length,
				}
			}
		}
	}

	// Mention resolution & interaction-privacy filtering (#49).
	mentionAccounts, mentionUIDs, err := s.resolveMentions(ctx, in.AuthorAccountID, in.AuthorUID, in.Text, in.MentionUIDs)
	if err != nil {
		return api.Comment{}, err
	}

	commentID, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Comment{}, err
	}

	// Only root comments allocate a floor (#46).
	var floor int64
	if rootCommentID == "" {
		key := floorSequenceKey(target.TargetType, target.TargetID)
		var highest struct {
			Floor int64 `store:"floor"`
		}
		match := datastore.And(targetMatchFilter(target.TargetType, target.TargetID), datastore.Gt("floor", int64(0)))
		err = commentsCol.FindOne(ctx, match, datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("floor")}, Projection: []string{"floor"}}, &highest)
		if err != nil && !errors.Is(err, datastore.ErrNotFound) {
			return api.Comment{}, err
		}
		if highest.Floor > 0 {
			if _, err = st.EnsureSequenceAtLeast(ctx, key, highest.Floor); err != nil {
				return api.Comment{}, err
			}
		}
		floor, err = st.NextSequence(ctx, key, 1)
		if err != nil {
			return api.Comment{}, err
		}
	}

	isTargetAuthor := target.OwnerAccountID != "" && in.AuthorAccountID == target.OwnerAccountID
	var ipRegDoc *ipRegionDoc
	if in.IPRegion != nil && (in.IPRegion.CountryCode != "" || in.IPRegion.RegionName != "") {
		ipRegDoc = &ipRegionDoc{
			CountryCode: strings.ToUpper(strings.TrimSpace(in.IPRegion.CountryCode)),
			RegionName:  strings.TrimSpace(in.IPRegion.RegionName),
		}
	}

	saved := commentDoc{
		CommentID:            commentID,
		TargetType:           target.TargetType,
		TargetID:             target.TargetID,
		TargetOwnerAccountID: target.OwnerAccountID,
		Floor:                floor,
		RootCommentID:        rootCommentID,
		ParentCommentID:      parentCommentID,
		ReplyToAccountID:     replyToAccountID,
		ReplyToUID:           replyToUID,
		ReplyCount:           0,
		HotScore:             richparse.ComputeHotScore(0, 0, 0, false, false, in.Now),
		IsTargetAuthor:       isTargetAuthor,
		AuthorAccountID:      in.AuthorAccountID,
		AuthorUID:            in.AuthorUID,
		Text:                 in.Text,
		Images:               in.Images,
		StickerID:            stickerID,
		Timestamps:           tsDocs,
		MentionAccountIDs:    mentionAccounts,
		MentionUIDs:          mentionUIDs,
		ModerationStatus:     moderationStatus,
		BlockID:              blockID,
		ParagraphHash:        paragraphHash,
		QuoteExcerpt:         quoteExcerpt,
		Sage:                 in.Sage,
		IPRegion:             ipRegDoc,
		CreatedAt:            in.Now,
		UpdatedAt:            in.Now,
	}
	if target.TargetType == api.DefaultTargetType {
		saved.VideoUUID = target.TargetID
		saved.VideoID = target.LegacyVideoID
	}

	needsTx := (len(in.Images) > 0 && s.AssetRefs != nil) || (rootCommentID != "" && moderationStatus == api.ModerationApproved)
	if needsTx {
		err = s.withTx(ctx, func(tx context.Context) error {
			if iErr := commentsCol.InsertOne(tx, saved); iErr != nil {
				return iErr
			}
			if s.AssetRefs != nil && len(in.Images) > 0 {
				entity := "comment/" + commentID
				for idx, key := range in.Images {
					if aErr := s.AssetRefs.Attach(tx, in.AuthorAccountID, commentImageAssetPurpose, entity, fmt.Sprintf("image/%d", idx), key); aErr != nil {
						return aErr
					}
				}
			}
			if rootCommentID != "" && moderationStatus == api.ModerationApproved {
				if rErr := s.incrementRootReplyState(tx, commentsCol, rootCommentID, isTargetAuthor); rErr != nil {
					return rErr
				}
			}
			return nil
		})
	} else {
		err = commentsCol.InsertOne(ctx, saved)
	}
	if err != nil {
		return api.Comment{}, err
	}

	if moderationStatus == api.ModerationApproved && target.OnCommentCommitted != nil {
		target.OnCommentCommitted(st.DetachTx(ctx), content.CommentCommitEvent{
			CommentID:     saved.CommentID,
			TargetType:    target.TargetType,
			TargetID:      target.TargetID,
			RootCommentID: saved.RootCommentID,
			BlockID:       saved.BlockID,
			ParagraphHash: saved.ParagraphHash,
			Sage:          saved.Sage,
			Delta:         1,
			CommittedAt:   in.Now,
		})
	}

	out := []api.Comment{toAPIComment(saved)}
	s.hydrateComments(ctx, st, out, in.AuthorAccountID)
	return out[0], nil
}

func (s *CommentStore) incrementRootReplyState(ctx context.Context, commentsCol datastore.Collection, rootCommentID string, isTargetAuthor bool) error {
	incMut := datastore.NewMutation().Inc("replyCount", int64(1))
	if isTargetAuthor {
		incMut = incMut.Set("authorReplied", true)
	}
	var updated commentDoc
	if err := commentsCol.FindOneAndUpdate(
		ctx,
		datastore.Eq("commentId", rootCommentID),
		incMut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrParentNotFound
		}
		return err
	}
	hotScore := richparse.ComputeHotScore(updated.Upvotes, updated.Downvotes, updated.ReplyCount, updated.AuthorLiked, updated.AuthorReplied, updated.CreatedAt)
	_, err := commentsCol.UpdateOne(
		ctx,
		datastore.Eq("commentId", rootCommentID),
		datastore.NewMutation().Set("hotScore", hotScore),
		false,
	)
	return err
}

func (s *CommentStore) viewerBlockingRules(ctx context.Context, viewerAccountID string) ([]string, func(string) bool) {
	if viewerAccountID == "" || s.Blocking == nil {
		return nil, nil
	}
	var blockedAuthors []string
	if rules, err := s.Blocking.ForAccount(ctx, viewerAccountID); err == nil {
		for _, a := range rules.Authors {
			if a != nil && *a != "" {
				blockedAuthors = append(blockedAuthors, *a)
			}
		}
	}
	textMatch, err := s.Blocking.TextFilter(ctx, viewerAccountID)
	if err != nil {
		textMatch = nil
	}
	return blockedAuthors, textMatch
}

func publicModerationFilter(viewerAccountID string) datastore.Filter {
	approved := datastore.Or(
		datastore.Exists("moderationStatus", false),
		datastore.InAny("moderationStatus", api.ModerationApproved, "", nil),
	)
	if viewerAccountID == "" {
		return approved
	}
	return datastore.Or(
		approved,
		datastore.And(
			datastore.Eq("moderationStatus", api.ModerationPending),
			datastore.Eq("accountId", viewerAccountID),
		),
	)
}

func (s *CommentStore) List(ctx context.Context, q api.ListQuery) ([]api.Comment, int64, error) {
	targetType := strings.ToLower(strings.TrimSpace(q.TargetType))
	if targetType == "" {
		targetType = api.DefaultTargetType
	}
	targetRef := strings.TrimSpace(q.TargetRef)
	if targetRef == "" {
		targetRef = strings.TrimSpace(q.VideoRef)
	}
	target, err := s.resolveTarget(ctx, targetType, targetRef, q.ViewerAccountID, q.UnlockToken)
	if err != nil {
		return nil, 0, err
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}

	clauses := []datastore.Filter{
		targetMatchFilter(target.TargetType, target.TargetID),
		datastore.Or(datastore.Exists("rootCommentId", false), datastore.InAny("rootCommentId", "", nil)),
		publicModerationFilter(q.ViewerAccountID),
	}
	if q.AuthorOnly {
		if target.TargetType == api.DefaultTargetType && target.OwnerAccountID != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Eq("isTargetAuthor", true),
				datastore.Eq("accountId", target.OwnerAccountID),
			))
		} else {
			clauses = append(clauses, datastore.Eq("isTargetAuthor", true))
		}
	}
	if bid := strings.TrimSpace(q.BlockID); bid != "" {
		clauses = append(clauses, datastore.Eq("blockId", bid))
	}
	if ph := strings.TrimSpace(q.ParagraphHash); ph != "" {
		clauses = append(clauses, datastore.Eq("paragraphHash", ph))
	}
	if q.ExcludeAnnotations {
		clauses = append(clauses,
			datastore.Or(datastore.Exists("blockId", false), datastore.InAny("blockId", "", nil)),
			datastore.Or(datastore.Exists("paragraphHash", false), datastore.InAny("paragraphHash", "", nil)),
		)
	}
	blockedAuthors, textMatch := s.viewerBlockingRules(ctx, q.ViewerAccountID)
	if len(blockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("accountId", blockedAuthors))
	}
	filter := datastore.And(clauses...)

	col := st.Collection("video-comments")
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Comment{}, 0, nil
	}

	desc := q.SortOrder == "desc"
	var sortSpec []datastore.SortField
	switch q.SortBy {
	case "hot":
		sortSpec = []datastore.SortField{datastore.Desc("pinned"), {Field: "hotScore", Desc: desc}, {Field: "commentId", Desc: desc}}
	case "createdAt":
		sortSpec = []datastore.SortField{datastore.Desc("pinned"), {Field: "createdAt", Desc: desc}, {Field: "commentId", Desc: desc}}
	default:
		sortSpec = []datastore.SortField{datastore.Desc("pinned"), {Field: "floor", Desc: desc}, {Field: "commentId", Desc: desc}}
	}

	fetch := func(skip int64) ([]commentDoc, error) {
		var docs []commentDoc
		if fErr := col.Find(ctx, filter, datastore.FindOptions{
			Sort:  sortSpec,
			Skip:  skip,
			Limit: int64(q.PageSize),
		}, &docs); fErr != nil {
			return nil, fErr
		}
		return docs, nil
	}

	skip := int64((q.Page - 1) * q.PageSize)
	docs, err := fetch(skip)
	if err != nil {
		return nil, 0, err
	}
	kept := make([]commentDoc, 0, len(docs))
	for _, d := range docs {
		if textMatch != nil && !d.Tombstoned && textMatch(d.Text) {
			continue
		}
		kept = append(kept, d)
	}
	// Backfill at most 1 extra page when post-query text filtering removes items.
	if textMatch != nil && len(kept) < q.PageSize && skip+int64(q.PageSize) < total {
		if extra, extraErr := fetch(skip + int64(q.PageSize)); extraErr == nil {
			for _, d := range extra {
				if !d.Tombstoned && textMatch(d.Text) {
					continue
				}
				kept = append(kept, d)
				if len(kept) >= q.PageSize {
					break
				}
			}
		}
	}

	out := make([]api.Comment, 0, len(kept))
	rootIDsWithReplies := make([]string, 0, len(kept))
	rootReplyCounts := make(map[string]int64, len(kept))
	for _, d := range kept {
		out = append(out, toAPIComment(d))
		if d.ReplyCount > 0 {
			rootIDsWithReplies = append(rootIDsWithReplies, d.CommentID)
			rootReplyCounts[d.CommentID] = d.ReplyCount
		}
	}

	previewLimit := q.PreviewReplies
	if previewLimit > maxPreviewReplies {
		previewLimit = maxPreviewReplies
	}
	if previewLimit > 0 && len(rootIDsWithReplies) > 0 {
		previewMap, pErr := s.fetchPreviewReplies(ctx, col, rootIDsWithReplies, rootReplyCounts, q.ViewerAccountID, blockedAuthors, textMatch, previewLimit)
		if pErr == nil {
			for i := range out {
				if replies := previewMap[out[i].CommentID]; len(replies) > 0 {
					out[i].PreviewReplies = replies
				}
			}
		}
	}

	s.hydrateComments(ctx, st, out, q.ViewerAccountID)
	return out, total, nil
}

const maxBatchedPreviewRepliesScan int64 = 512

func (s *CommentStore) fetchPreviewReplies(
	ctx context.Context,
	col datastore.Collection,
	rootIDs []string,
	rootReplyCounts map[string]int64,
	viewerAccountID string,
	blockedAuthors []string,
	textMatch func(string) bool,
	previewLimit int,
) (map[string][]api.Comment, error) {
	if len(rootIDs) == 0 || previewLimit <= 0 {
		return nil, nil
	}
	fetchN := previewLimit
	if textMatch != nil {
		fetchN = previewLimit * 2
	}
	modFilter := publicModerationFilter(viewerAccountID)
	clauses := []datastore.Filter{
		datastore.In("rootCommentId", rootIDs),
		modFilter,
	}
	if len(blockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("accountId", blockedAuthors))
	}

	var totalExpected int64
	for _, id := range rootIDs {
		totalExpected += rootReplyCounts[id]
	}
	batchLimit := maxBatchedPreviewRepliesScan
	if totalExpected > 0 && totalExpected < batchLimit {
		batchLimit = totalExpected
	}
	if minBatch := int64(len(rootIDs) * fetchN); batchLimit < minBatch && minBatch <= maxBatchedPreviewRepliesScan {
		batchLimit = minBatch
	}

	var batchReplies []commentDoc
	if err := col.Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("commentId")},
		Limit: batchLimit,
	}, &batchReplies); err != nil {
		return nil, err
	}

	out := make(map[string][]api.Comment, len(rootIDs))
	for _, r := range batchReplies {
		if len(out[r.RootCommentID]) >= previewLimit {
			continue
		}
		if textMatch != nil && textMatch(r.Text) {
			continue
		}
		out[r.RootCommentID] = append(out[r.RootCommentID], toAPIComment(r))
	}

	// Only if a mega-thread saturated maxBatchedPreviewRepliesScan and starved another root on the same page,
	// fill solely the under-collected root(s).
	if int64(len(batchReplies)) == batchLimit && batchLimit == maxBatchedPreviewRepliesScan {
		for _, rootID := range rootIDs {
			want := min(int(rootReplyCounts[rootID]), previewLimit)
			if len(out[rootID]) >= want {
				continue
			}
			perRootClauses := []datastore.Filter{
				datastore.Eq("rootCommentId", rootID),
				modFilter,
			}
			if len(blockedAuthors) > 0 {
				perRootClauses = append(perRootClauses, datastore.Nin("accountId", blockedAuthors))
			}
			var replies []commentDoc
			if err := col.Find(ctx, datastore.And(perRootClauses...), datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("commentId")},
				Limit: int64(fetchN),
			}, &replies); err != nil {
				return nil, err
			}
			items := make([]api.Comment, 0, min(len(replies), previewLimit))
			for _, r := range replies {
				if textMatch != nil && textMatch(r.Text) {
					continue
				}
				items = append(items, toAPIComment(r))
				if len(items) >= previewLimit {
					break
				}
			}
			if len(items) > 0 {
				out[rootID] = items
			}
		}
	}
	return out, nil
}

// hydrateComments batch-hydrates profile cards, reply-to names, official badges,
// equipped decorations, and viewer votes across comments and nested preview replies
// in one call per dependency (zero N+1).
func (s *CommentStore) hydrateComments(ctx context.Context, st datastore.Store, items []api.Comment, viewerAccountID string) {
	if len(items) == 0 {
		return
	}
	var all []*api.Comment
	for i := range items {
		all = append(all, &items[i])
		for j := range items[i].PreviewReplies {
			all = append(all, &items[i].PreviewReplies[j])
		}
	}

	seenProfile := make(map[string]struct{}, len(all))
	profileIDs := make([]string, 0, len(all))
	seenAuthor := make(map[string]struct{}, len(all))
	authorIDs := make([]string, 0, len(all))
	commentIDs := make([]string, 0, len(all))

	addProfileID := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seenProfile[id]; !ok {
			seenProfile[id] = struct{}{}
			profileIDs = append(profileIDs, id)
		}
	}
	for _, c := range all {
		commentIDs = append(commentIDs, c.CommentID)
		if !c.Tombstoned && c.AuthorAccountID != "" {
			addProfileID(c.AuthorAccountID)
			if _, ok := seenAuthor[c.AuthorAccountID]; !ok {
				seenAuthor[c.AuthorAccountID] = struct{}{}
				authorIDs = append(authorIDs, c.AuthorAccountID)
			}
		}
		if c.ReplyToAccountID != "" {
			addProfileID(c.ReplyToAccountID)
		}
	}

	if s.Profiles != nil && len(profileIDs) > 0 {
		if cards, err := s.Profiles.BatchByAccountIDs(ctx, profileIDs); err == nil {
			for _, c := range all {
				if !c.Tombstoned {
					if card, ok := cards[c.AuthorAccountID]; ok {
						c.AuthorUsername = card.Username
						c.AuthorNickname = card.Nickname
						c.AuthorAvatar = card.Avatar
					}
				}
				if c.ReplyToAccountID != "" {
					if card, ok := cards[c.ReplyToAccountID]; ok {
						c.ReplyToUsername = card.Username
						c.ReplyToNickname = card.Nickname
					}
				}
			}
		}
	}

	if s.Badges != nil && len(authorIDs) > 0 {
		if badgeMap, err := s.Badges.BatchByAccountIDs(ctx, authorIDs); err == nil {
			for _, c := range all {
				if c.Tombstoned {
					continue
				}
				if b, ok := badgeMap[c.AuthorAccountID]; ok && (b.Tier != "" || b.Title != "" || b.Category != "") {
					c.OfficialBadge = &api.OfficialBadge{
						Tier:     b.Tier,
						Title:    b.Title,
						Category: b.Category,
					}
				}
			}
		}
	}

	if s.Decorations != nil && len(authorIDs) > 0 {
		if decMap, err := s.Decorations.BatchEquippedByAccountIDs(ctx, authorIDs); err == nil {
			for _, c := range all {
				if c.Tombstoned {
					continue
				}
				if d, ok := decMap[c.AuthorAccountID]; ok && (d.AvatarFrame != "" || d.SpaceBg != "" || d.CommentBubble != "" || d.NicknameColor != "" || d.FanBadge != "") {
					c.EquippedDecorations = &api.EquippedDecorations{
						AvatarFrame:   d.AvatarFrame,
						SpaceBg:       d.SpaceBg,
						CommentBubble: d.CommentBubble,
						NicknameColor: d.NicknameColor,
						FanBadge:      d.FanBadge,
					}
				}
			}
		}
	}

	if viewerAccountID != "" && len(commentIDs) > 0 {
		var rows []struct {
			CommentID string `store:"commentId"`
			Direction string `store:"direction"`
		}
		err := st.Collection("video-comment-votes").Find(
			ctx,
			datastore.And(
				datastore.In("commentId", commentIDs),
				datastore.Eq("accountId", viewerAccountID),
			),
			datastore.FindOptions{Projection: []string{"commentId", "direction"}},
			&rows,
		)
		if err == nil {
			votes := make(map[string]string, len(rows))
			for _, row := range rows {
				votes[row.CommentID] = row.Direction
			}
			for _, c := range all {
				c.ViewerVote = votes[c.CommentID]
			}
		}
	}
}

func (s *CommentStore) detachCommentAssets(ctx context.Context, doc commentDoc) error {
	if s.AssetRefs == nil || len(doc.Images) == 0 {
		return nil
	}
	entity := "comment/" + doc.CommentID
	for idx := range doc.Images {
		if err := s.AssetRefs.Detach(ctx, doc.AuthorAccountID, commentImageAssetPurpose, entity, fmt.Sprintf("image/%d", idx)); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes a comment atomically. Root comments with active replies (replyCount > 0)
// are tombstoned in place after archiving a snapshot to removed-video-comments so child
// threads stay anchored; child replies and leaf roots are hard-deleted, decrementing the
// parent root's replyCount, refreshing authorReplied, and cleaning up empty tombstones.
func (s *CommentStore) Delete(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return err
	}
	if cur.Tombstoned {
		return api.ErrNotFound
	}
	if !isAdmin && cur.AuthorAccountID != actorAccountID {
		ownerID := s.resolveCommentOwner(ctx, cur, actorAccountID)
		if ownerID == "" || ownerID != actorAccountID {
			return api.ErrForbidden
		}
	}

	var deletedApproved *commentDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		var latest commentDoc
		if err := col.FindOne(tx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &latest); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if latest.Tombstoned {
			return api.ErrNotFound
		}
		if effectiveModerationStatus(latest.ModerationStatus) == api.ModerationApproved {
			cp := latest
			deletedApproved = &cp
		}
		snapshot := latest
		snapshot.UpdatedAt = now
		if err := st.Collection("removed-video-comments").InsertOne(tx, snapshot); err != nil && !errors.Is(err, datastore.ErrDuplicateKey) {
			return err
		}
		if err := s.detachCommentAssets(tx, latest); err != nil {
			return err
		}

		// Tombstone root comment if it still anchors child replies (#46).
		if latest.RootCommentID == "" && latest.ReplyCount > 0 {
			_, err := col.UpdateOne(
				tx,
				datastore.Eq("commentId", commentID),
				datastore.NewMutation().
					Set("tombstoned", true).
					Set("text", "").
					Set("pinned", false).
					Set("featured", false).
					Set("updatedAt", now).
					Unset("images", "stickerId", "timestamps", "mentionAccountIds", "mentionUids"),
				false,
			)
			return err
		}

		// Hard delete leaf root or child reply.
		if _, err := col.DeleteOne(tx, datastore.Eq("commentId", commentID)); err != nil {
			return err
		}
		if _, err := st.Collection("video-comment-votes").DeleteMany(tx, datastore.Eq("commentId", commentID)); err != nil {
			return err
		}

		// If this was an approved child reply, decrement parent root replyCount,
		// refresh authorReplied, and purge an empty tombstone root (#46, #48).
		if latest.RootCommentID != "" && effectiveModerationStatus(latest.ModerationStatus) == api.ModerationApproved {
			var rootDoc commentDoc
			if err := col.FindOne(tx, datastore.Eq("commentId", latest.RootCommentID), datastore.FindOneOptions{}, &rootDoc); err != nil {
				if errors.Is(err, datastore.ErrNotFound) {
					return nil
				}
				return err
			}
			nextReplies := rootDoc.ReplyCount - 1
			if nextReplies < 0 {
				nextReplies = 0
			}
			if rootDoc.Tombstoned && nextReplies <= 0 {
				if _, err := col.DeleteOne(tx, datastore.Eq("commentId", rootDoc.CommentID)); err != nil {
					return err
				}
				_, err := st.Collection("video-comment-votes").DeleteMany(tx, datastore.Eq("commentId", rootDoc.CommentID))
				return err
			}
			authorReplied := rootDoc.AuthorReplied
			rootOwner := rootDoc.TargetOwnerAccountID
			if latest.IsTargetAuthor || (rootOwner != "" && latest.AuthorAccountID == rootOwner) {
				clauses := []datastore.Filter{
					datastore.Eq("rootCommentId", rootDoc.CommentID),
					datastore.Or(
						datastore.Exists("moderationStatus", false),
						datastore.InAny("moderationStatus", api.ModerationApproved, "", nil),
					),
				}
				if rootOwner != "" {
					clauses = append(clauses, datastore.Or(
						datastore.Eq("isTargetAuthor", true),
						datastore.Eq("accountId", rootOwner),
					))
				} else {
					clauses = append(clauses, datastore.Eq("isTargetAuthor", true))
				}
				remaining, cErr := col.Count(tx, datastore.And(clauses...))
				if cErr != nil {
					return cErr
				}
				authorReplied = remaining > 0
			}
			hotScore := richparse.ComputeHotScore(rootDoc.Upvotes, rootDoc.Downvotes, nextReplies, rootDoc.AuthorLiked, authorReplied, rootDoc.CreatedAt)
			_, uErr := col.UpdateOne(
				tx,
				datastore.Eq("commentId", rootDoc.CommentID),
				datastore.NewMutation().
					Set("replyCount", nextReplies).
					Set("authorReplied", authorReplied).
					Set("hotScore", hotScore),
				false,
			)
			return uErr
		}
		return nil
	})
	if err != nil {
		return err
	}
	if deletedApproved != nil {
		s.notifyTargetCommitted(st.DetachTx(ctx), *deletedApproved, -1, now)
	}
	return nil
}

func (s *CommentStore) notifyTargetCommitted(ctx context.Context, doc commentDoc, delta, committedAt int64) {
	if s.Targets == nil {
		return
	}
	tt, tid := effectiveTarget(doc)
	if tid == "" || !s.Targets.Has(tt) {
		return
	}
	resolved, found, err := s.Targets.Resolve(ctx, tt, tid, doc.TargetOwnerAccountID, "")
	if err != nil || !found || resolved.OnCommentCommitted == nil {
		return
	}
	resolved.OnCommentCommitted(ctx, content.CommentCommitEvent{
		CommentID:     doc.CommentID,
		TargetType:    tt,
		TargetID:      resolved.TargetID,
		RootCommentID: doc.RootCommentID,
		BlockID:       doc.BlockID,
		ParagraphHash: doc.ParagraphHash,
		Sage:          doc.Sage,
		Delta:         delta,
		CommittedAt:   committedAt,
	})
}

func commentVoteDelta(prevDir, nextDir string) (deltaUp, deltaDown int64) {
	if prevDir == nextDir {
		return 0, 0
	}
	switch prevDir {
	case api.VoteUp:
		deltaUp--
	case api.VoteDown:
		deltaDown--
	}
	switch nextDir {
	case api.VoteUp:
		deltaUp++
	case api.VoteDown:
		deltaDown++
	}
	return deltaUp, deltaDown
}

func (s *CommentStore) applyVoteDelta(ctx context.Context, comments datastore.Collection, commentID string, deltaUp, deltaDown int64, setAuthorLiked *bool) (int64, int64, bool, error) {
	var up, down int64
	var authorLiked bool
	err := s.withTx(ctx, func(tx context.Context) error {
		mut := datastore.NewMutation()
		hasMut := false
		if deltaUp != 0 {
			mut = mut.Inc("upvotes", deltaUp)
			hasMut = true
		}
		if deltaDown != 0 {
			mut = mut.Inc("downvotes", deltaDown)
			hasMut = true
		}
		if setAuthorLiked != nil {
			mut = mut.Set("authorLiked", *setAuthorLiked)
			hasMut = true
		}

		var updated commentDoc
		if hasMut {
			if err := comments.FindOneAndUpdate(
				tx,
				datastore.Eq("commentId", commentID),
				mut,
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			); err != nil {
				if errors.Is(err, datastore.ErrNotFound) {
					return api.ErrNotFound
				}
				return err
			}
		} else {
			if err := comments.FindOne(tx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &updated); err != nil {
				if errors.Is(err, datastore.ErrNotFound) {
					return api.ErrNotFound
				}
				return err
			}
		}

		scoreMut := datastore.NewMutation()
		if updated.Upvotes < 0 {
			updated.Upvotes = 0
			scoreMut = scoreMut.Max("upvotes", int64(0))
		}
		if updated.Downvotes < 0 {
			updated.Downvotes = 0
			scoreMut = scoreMut.Max("downvotes", int64(0))
		}
		up = updated.Upvotes
		down = updated.Downvotes
		authorLiked = updated.AuthorLiked
		hotScore := richparse.ComputeHotScore(up, down, updated.ReplyCount, authorLiked, updated.AuthorReplied, updated.CreatedAt)
		scoreMut = scoreMut.Set("hotScore", hotScore)
		_, err := comments.UpdateOne(tx, datastore.Eq("commentId", commentID), scoreMut, false)
		return err
	})
	return up, down, authorLiked, err
}

func (s *CommentStore) Vote(ctx context.Context, commentID, accountID, direction string, now int64) (api.VoteSummary, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.VoteSummary{}, err
	}
	comments := st.Collection("video-comments")
	votes := st.Collection("video-comment-votes")

	var target commentDoc
	if err := comments.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{
		Projection: []string{
			"commentId", "targetType", "targetId", "targetOwnerAccountId",
			"videoUuid", "accountId", "uid", "upvotes", "downvotes",
			"authorLiked", "tombstoned", "moderationStatus",
		},
	}, &target); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.VoteSummary{}, api.ErrNotFound
		}
		return api.VoteSummary{}, err
	}
	if target.Tombstoned || effectiveModerationStatus(target.ModerationStatus) != api.ModerationApproved {
		return api.VoteSummary{}, api.ErrNotFound
	}
	if s.Relations != nil && target.AuthorAccountID != "" && target.AuthorAccountID != accountID {
		blocked, byOther, _, bErr := s.Relations.BlockRelations(ctx, accountID, target.AuthorAccountID, target.AuthorUID)
		if bErr != nil {
			return api.VoteSummary{}, bErr
		}
		if blocked || byOther {
			return api.VoteSummary{}, api.ErrBlocked
		}
	}

	var prevDir string
	for attempt := 0; attempt < maxCommentVoteUpsertRetries; attempt++ {
		var prev struct {
			Direction string `store:"direction"`
		}
		err = votes.FindOneAndUpdate(
			ctx,
			datastore.And(datastore.Eq("commentId", commentID), datastore.Eq("accountId", accountID)),
			datastore.NewMutation().
				Set("direction", direction).
				Set("updatedAt", now).
				SetOnInsert("commentId", commentID).
				SetOnInsert("accountId", accountID).
				SetOnInsert("createdAt", now),
			datastore.FindOneAndUpdateOptions{
				Upsert:      true,
				ReturnAfter: false,
				Projection:  []string{"direction"},
			},
			&prev,
		)
		if errors.Is(err, datastore.ErrDuplicateKey) {
			continue
		}
		if errors.Is(err, datastore.ErrNotFound) {
			prevDir = ""
			err = nil
			break
		}
		if err != nil {
			return api.VoteSummary{}, err
		}
		prevDir = prev.Direction
		break
	}
	if err != nil {
		return api.VoteSummary{}, err
	}

	ownerID := s.resolveCommentOwner(ctx, target, accountID)
	var setAuthorLiked *bool
	if ownerID != "" && ownerID == accountID {
		liked := direction == api.VoteUp
		setAuthorLiked = &liked
	}

	deltaUp, deltaDown := commentVoteDelta(prevDir, direction)
	if deltaUp == 0 && deltaDown == 0 && (setAuthorLiked == nil || *setAuthorLiked == target.AuthorLiked) {
		return api.VoteSummary{
			CommentID:   commentID,
			Upvotes:     target.Upvotes,
			Downvotes:   target.Downvotes,
			ViewerVote:  direction,
			AuthorLiked: target.AuthorLiked,
		}, nil
	}
	up, down, authorLiked, err := s.applyVoteDelta(ctx, comments, commentID, deltaUp, deltaDown, setAuthorLiked)
	if err != nil {
		return api.VoteSummary{}, err
	}
	return api.VoteSummary{
		CommentID:   commentID,
		Upvotes:     up,
		Downvotes:   down,
		ViewerVote:  direction,
		AuthorLiked: authorLiked,
	}, nil
}

func (s *CommentStore) RemoveVote(ctx context.Context, commentID, accountID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	comments := st.Collection("video-comments")
	votes := st.Collection("video-comment-votes")
	var target commentDoc
	if err := comments.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{
		Projection: []string{"commentId", "targetType", "targetId", "targetOwnerAccountId", "videoUuid"},
	}, &target); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return err
	}
	var deleted struct {
		Direction string `store:"direction"`
	}
	err = votes.FindOneAndDelete(
		ctx,
		datastore.And(datastore.Eq("commentId", commentID), datastore.Eq("accountId", accountID)),
		datastore.FindOneOptions{Projection: []string{"direction"}},
		&deleted,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	ownerID := s.resolveCommentOwner(ctx, target, accountID)
	var setAuthorLiked *bool
	if ownerID != "" && ownerID == accountID {
		cleared := false
		setAuthorLiked = &cleared
	}
	deltaUp, deltaDown := commentVoteDelta(deleted.Direction, "")
	if deltaUp == 0 && deltaDown == 0 && setAuthorLiked == nil {
		return nil
	}
	_, _, _, err = s.applyVoteDelta(ctx, comments, commentID, deltaUp, deltaDown, setAuthorLiked)
	if errors.Is(err, api.ErrNotFound) {
		return nil
	}
	return err
}

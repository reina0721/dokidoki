package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/richparse"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	maxCommentVoteUpsertRetries = 4
	maxPreviewReplies           = 5
	maxCommentImages            = 4
	commentImageAssetPurpose    = "comment-image"
	millisPerDay                = int64(86400 * 1000)
)

type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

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
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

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
	DB                 docconn.Connection
	Tx                 transaction.Transactor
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
	Raw     string  `bson:"raw"`
	Seconds float64 `bson:"seconds"`
	Offset  int     `bson:"offset"`
	Length  int     `bson:"length"`
}

type ipRegionDoc struct {
	CountryCode string `bson:"countryCode,omitempty"`
	RegionName  string `bson:"regionName,omitempty"`
}

type commentDoc struct {
	CommentID            string         `bson:"commentId"`
	TargetType           string         `bson:"targetType,omitempty"`
	TargetID             string         `bson:"targetId,omitempty"`
	TargetOwnerAccountID string         `bson:"targetOwnerAccountId,omitempty"`
	VideoUUID            string         `bson:"videoUuid,omitempty"`
	VideoID              int64          `bson:"videoId,omitempty"`
	Floor                int64          `bson:"floor,omitempty"`
	RootCommentID        string         `bson:"rootCommentId"`
	ParentCommentID      string         `bson:"parentCommentId,omitempty"`
	ReplyToAccountID     string         `bson:"replyToAccountId,omitempty"`
	ReplyToUID           int64          `bson:"replyToUid,omitempty"`
	ReplyCount           int64          `bson:"replyCount"`
	Tombstoned           bool           `bson:"tombstoned,omitempty"`
	HotScore             float64        `bson:"hotScore"`
	IsTargetAuthor       bool           `bson:"isTargetAuthor,omitempty"`
	Pinned               bool           `bson:"pinned,omitempty"`
	Featured             bool           `bson:"featured,omitempty"`
	AuthorLiked          bool           `bson:"authorLiked,omitempty"`
	AuthorReplied        bool           `bson:"authorReplied,omitempty"`
	AuthorAccountID      string         `bson:"accountId"`
	AuthorUID            int64          `bson:"uid"`
	Text                 string         `bson:"text"`
	Images               []string       `bson:"images,omitempty"`
	StickerID            string         `bson:"stickerId,omitempty"`
	Timestamps           []timestampDoc `bson:"timestamps,omitempty"`
	MentionAccountIDs    []string       `bson:"mentionAccountIds,omitempty"`
	MentionUIDs          []int64        `bson:"mentionUids,omitempty"`
	ModerationStatus     string         `bson:"moderationStatus,omitempty"`
	ParagraphHash        string         `bson:"paragraphHash,omitempty"`
	IPRegion             *ipRegionDoc   `bson:"ipRegion,omitempty"`
	Upvotes              int64          `bson:"upvotes"`
	Downvotes            int64          `bson:"downvotes"`
	CreatedAt            int64          `bson:"createdAt"`
	UpdatedAt            int64          `bson:"updatedAt"`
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
		ParagraphHash:        d.ParagraphHash,
		IPRegion:             ipReg,
		Upvotes:              d.Upvotes,
		Downvotes:            d.Downvotes,
		CreatedAt:            d.CreatedAt,
		UpdatedAt:            d.UpdatedAt,
	}
}

func (s *CommentStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("comments database unavailable")
	}
	return db, nil
}

func (s *CommentStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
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

func targetMatchFilter(targetType, targetID string) bson.M {
	if targetType == api.DefaultTargetType {
		return bson.M{"$or": bson.A{
			bson.M{"targetType": api.DefaultTargetType, "targetId": targetID},
			bson.M{"targetType": bson.M{"$exists": false}, "videoUuid": targetID},
			bson.M{"targetType": "", "videoUuid": targetID},
		}}
	}
	return bson.M{"targetType": targetType, "targetId": targetID}
}

func floorSequenceKey(targetType, targetID string) string {
	if targetType == api.DefaultTargetType {
		return "video-comment:" + targetID
	}
	return "comment:" + targetType + ":" + targetID
}

// hotScorePipelineStage returns an aggregation-pipeline $set stage that atomically
// recomputes hotScore on the server using the exact same formula as richparse.ComputeHotScore.
func hotScorePipelineStage() bson.M {
	sExpr := bson.M{
		"$add": bson.A{
			bson.M{"$subtract": bson.A{
				bson.M{"$ifNull": bson.A{"$upvotes", int64(0)}},
				bson.M{"$ifNull": bson.A{"$downvotes", int64(0)}},
			}},
			bson.M{"$multiply": bson.A{
				bson.M{"$ifNull": bson.A{"$replyCount", int64(0)}},
				1.5,
			}},
			bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$authorLiked", true}}, 15.0, 0.0}},
			bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$authorReplied", true}}, 20.0, 0.0}},
		},
	}
	return bson.M{
		"$set": bson.M{
			"hotScore": bson.M{
				"$let": bson.M{
					"vars": bson.M{"s": sExpr},
					"in": bson.M{
						"$add": bson.A{
							bson.M{
								"$multiply": bson.A{
									bson.M{"$cond": bson.A{
										bson.M{"$gt": bson.A{"$$s", 0}},
										1.0,
										bson.M{"$cond": bson.A{bson.M{"$lt": bson.A{"$$s", 0}}, -1.0, 0.0}},
									}},
									bson.M{"$log10": bson.M{"$max": bson.A{bson.M{"$abs": "$$s"}, 1.0}}},
								},
							},
							bson.M{
								"$divide": bson.A{
									bson.M{"$subtract": bson.A{
										bson.M{"$divide": bson.A{bson.M{"$ifNull": bson.A{"$createdAt", int64(0)}}, 1000.0}},
										1700000000.0,
									}},
									45000.0,
								},
							},
						},
					},
				},
			},
		},
	}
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
// to avoid WriteConflict storms on hot works; child replies set floor = 0 and atomically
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

	// Paragraph anchor validation (#51).
	paragraphHash := strings.TrimSpace(in.ParagraphHash)
	if paragraphHash != "" && target.ParagraphExists != nil && !target.ParagraphExists(paragraphHash) {
		return api.Comment{}, api.ErrInvalidParagraphAnchor
	}

	db, err := s.database()
	if err != nil {
		return api.Comment{}, err
	}
	commentsCol := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))

	// Two-level nested reply resolution (#46).
	var (
		rootCommentID    string
		parentCommentID  string
		replyToAccountID string
		replyToUID       int64
	)
	if parentID := strings.TrimSpace(in.ParentCommentID); parentID != "" {
		var parent commentDoc
		if err := commentsCol.FindOne(ctx, bson.M{"commentId": parentID}).Decode(&parent); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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
		var seq struct {
			Val int64 `bson:"sequenceValue"`
		}
		err = db.Collection("sequence-values", options.Collection().SetReadPreference(readpref.Primary())).FindOneAndUpdate(
			ctx,
			bson.M{"_id": floorSequenceKey(target.TargetType, target.TargetID)},
			bson.M{"$inc": bson.M{"sequenceValue": int64(1)}},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&seq)
		if err != nil {
			return api.Comment{}, err
		}
		floor = seq.Val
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
		ParagraphHash:        paragraphHash,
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
			if _, iErr := commentsCol.InsertOne(tx, saved); iErr != nil {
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
		_, err = commentsCol.InsertOne(ctx, saved)
	}
	if err != nil {
		return api.Comment{}, err
	}

	out := []api.Comment{toAPIComment(saved)}
	s.hydrateComments(ctx, db, out, in.AuthorAccountID)
	return out[0], nil
}

func (s *CommentStore) incrementRootReplyState(ctx context.Context, commentsCol *mongo.Collection, rootCommentID string, isTargetAuthor bool) error {
	setStage := bson.M{
		"replyCount": bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$replyCount", int64(0)}}, int64(1)}},
	}
	if isTargetAuthor {
		setStage["authorReplied"] = true
	}
	res, err := commentsCol.UpdateOne(
		ctx,
		bson.M{"commentId": rootCommentID},
		bson.A{
			bson.M{"$set": setStage},
			hotScorePipelineStage(),
		},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return api.ErrParentNotFound
	}
	return nil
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

func publicModerationFilter(viewerAccountID string) bson.M {
	approved := bson.M{"moderationStatus": bson.M{"$in": bson.A{api.ModerationApproved, "", nil}}}
	if viewerAccountID == "" {
		return approved
	}
	return bson.M{"$or": bson.A{
		approved,
		bson.M{"moderationStatus": api.ModerationPending, "accountId": viewerAccountID},
	}}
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}

	andClauses := bson.A{
		targetMatchFilter(target.TargetType, target.TargetID),
		bson.M{"rootCommentId": bson.M{"$in": bson.A{"", nil}}},
		publicModerationFilter(q.ViewerAccountID),
	}
	if q.AuthorOnly {
		if target.TargetType == api.DefaultTargetType && target.OwnerAccountID != "" {
			andClauses = append(andClauses, bson.M{"$or": bson.A{
				bson.M{"isTargetAuthor": true},
				bson.M{"accountId": target.OwnerAccountID},
			}})
		} else {
			andClauses = append(andClauses, bson.M{"isTargetAuthor": true})
		}
	}
	if ph := strings.TrimSpace(q.ParagraphHash); ph != "" {
		andClauses = append(andClauses, bson.M{"paragraphHash": ph})
	}
	blockedAuthors, textMatch := s.viewerBlockingRules(ctx, q.ViewerAccountID)
	if len(blockedAuthors) > 0 {
		andClauses = append(andClauses, bson.M{"accountId": bson.M{"$nin": blockedAuthors}})
	}
	filter := bson.M{"$and": andClauses}

	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Comment{}, 0, nil
	}

	dir := int32(1)
	if q.SortOrder == "desc" {
		dir = -1
	}
	var sortSpec bson.D
	switch q.SortBy {
	case "hot":
		sortSpec = bson.D{{Key: "pinned", Value: int32(-1)}, {Key: "hotScore", Value: dir}, {Key: "commentId", Value: dir}}
	case "createdAt":
		sortSpec = bson.D{{Key: "pinned", Value: int32(-1)}, {Key: "createdAt", Value: dir}, {Key: "commentId", Value: dir}}
	default:
		sortSpec = bson.D{{Key: "pinned", Value: int32(-1)}, {Key: "floor", Value: dir}, {Key: "commentId", Value: dir}}
	}

	fetch := func(skip int64) ([]commentDoc, error) {
		cur, fErr := col.Find(ctx, filter, options.Find().
			SetSort(sortSpec).
			SetSkip(skip).
			SetLimit(int64(q.PageSize)))
		if fErr != nil {
			return nil, fErr
		}
		defer cur.Close(ctx)
		var docs []commentDoc
		if aErr := cur.All(ctx, &docs); aErr != nil {
			return nil, aErr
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
	for _, d := range kept {
		out = append(out, toAPIComment(d))
		if d.ReplyCount > 0 {
			rootIDsWithReplies = append(rootIDsWithReplies, d.CommentID)
		}
	}

	// Single batched $in + $topN aggregation for preview replies (zero N+1).
	previewLimit := q.PreviewReplies
	if previewLimit > maxPreviewReplies {
		previewLimit = maxPreviewReplies
	}
	if previewLimit > 0 && len(rootIDsWithReplies) > 0 {
		previewMap, pErr := s.fetchPreviewReplies(ctx, col, rootIDsWithReplies, q.ViewerAccountID, blockedAuthors, textMatch, previewLimit)
		if pErr == nil {
			for i := range out {
				if replies := previewMap[out[i].CommentID]; len(replies) > 0 {
					out[i].PreviewReplies = replies
				}
			}
		}
	}

	s.hydrateComments(ctx, db, out, q.ViewerAccountID)
	return out, total, nil
}

func (s *CommentStore) fetchPreviewReplies(
	ctx context.Context,
	col *mongo.Collection,
	rootIDs []string,
	viewerAccountID string,
	blockedAuthors []string,
	textMatch func(string) bool,
	previewLimit int,
) (map[string][]api.Comment, error) {
	matchClauses := bson.A{
		bson.M{"rootCommentId": bson.M{"$in": rootIDs}},
		publicModerationFilter(viewerAccountID),
	}
	if len(blockedAuthors) > 0 {
		matchClauses = append(matchClauses, bson.M{"accountId": bson.M{"$nin": blockedAuthors}})
	}
	fetchN := previewLimit
	if textMatch != nil {
		fetchN = previewLimit * 2
	}
	pipeline := bson.A{
		bson.M{"$match": bson.M{"$and": matchClauses}},
		bson.M{"$group": bson.M{
			"_id": "$rootCommentId",
			"replies": bson.M{
				"$topN": bson.M{
					"n":      fetchN,
					"sortBy": bson.D{{Key: "createdAt", Value: int32(1)}, {Key: "commentId", Value: int32(1)}},
					"output": "$$ROOT",
				},
			},
		}},
	}
	cur, err := col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var groups []struct {
		RootID  string       `bson:"_id"`
		Replies []commentDoc `bson:"replies"`
	}
	if err := cur.All(ctx, &groups); err != nil {
		return nil, err
	}
	out := make(map[string][]api.Comment, len(groups))
	for _, g := range groups {
		items := make([]api.Comment, 0, min(len(g.Replies), previewLimit))
		for _, r := range g.Replies {
			if textMatch != nil && textMatch(r.Text) {
				continue
			}
			items = append(items, toAPIComment(r))
			if len(items) >= previewLimit {
				break
			}
		}
		if len(items) > 0 {
			out[g.RootID] = items
		}
	}
	return out, nil
}

// hydrateComments batch-hydrates profile cards, reply-to names, official badges,
// equipped decorations, and viewer votes across comments and nested preview replies
// in one call per dependency (zero N+1).
func (s *CommentStore) hydrateComments(ctx context.Context, db *mongo.Database, items []api.Comment, viewerAccountID string) {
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
		vcur, vErr := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).Find(ctx, bson.M{
			"commentId": bson.M{"$in": commentIDs},
			"accountId": viewerAccountID,
		})
		if vErr == nil {
			defer vcur.Close(ctx)
			votes := make(map[string]string, len(commentIDs))
			for vcur.Next(ctx) {
				var row struct {
					CommentID string `bson:"commentId"`
					Direction string `bson:"direction"`
				}
				if vcur.Decode(&row) == nil {
					votes[row.CommentID] = row.Direction
				}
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
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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

	return s.withTx(ctx, func(tx context.Context) error {
		var latest commentDoc
		if err := col.FindOne(tx, bson.M{"commentId": commentID}).Decode(&latest); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if latest.Tombstoned {
			return api.ErrNotFound
		}
		snapshot := latest
		snapshot.UpdatedAt = now
		if _, err := db.Collection("removed-video-comments").InsertOne(tx, snapshot); err != nil && !mongo.IsDuplicateKeyError(err) {
			return err
		}
		if err := s.detachCommentAssets(tx, latest); err != nil {
			return err
		}

		// Tombstone root comment if it still anchors child replies (#46).
		if latest.RootCommentID == "" && latest.ReplyCount > 0 {
			_, err := col.UpdateOne(tx, bson.M{"commentId": commentID}, bson.M{
				"$set": bson.M{
					"tombstoned": true,
					"text":       "",
					"pinned":     false,
					"featured":   false,
					"updatedAt":  now,
				},
				"$unset": bson.M{
					"images":            "",
					"stickerId":         "",
					"timestamps":        "",
					"mentionAccountIds": "",
					"mentionUids":       "",
				},
			})
			return err
		}

		// Hard delete leaf root or child reply.
		if _, err := col.DeleteOne(tx, bson.M{"commentId": commentID}); err != nil {
			return err
		}
		if _, err := db.Collection("video-comment-votes").DeleteMany(tx, bson.M{"commentId": commentID}); err != nil {
			return err
		}

		// If this was an approved child reply, decrement parent root replyCount,
		// refresh authorReplied, and purge an empty tombstone root (#46, #48).
		if latest.RootCommentID != "" && effectiveModerationStatus(latest.ModerationStatus) == api.ModerationApproved {
			var afterRoot commentDoc
			decErr := col.FindOneAndUpdate(
				tx,
				bson.M{"commentId": latest.RootCommentID},
				bson.A{
					bson.M{"$set": bson.M{
						"replyCount": bson.M{"$max": bson.A{int64(0), bson.M{"$subtract": bson.A{bson.M{"$ifNull": bson.A{"$replyCount", int64(0)}}, int64(1)}}}},
					}},
					hotScorePipelineStage(),
				},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&afterRoot)
			if errors.Is(decErr, mongo.ErrNoDocuments) {
				return nil
			}
			if decErr != nil {
				return decErr
			}
			if afterRoot.Tombstoned && afterRoot.ReplyCount <= 0 {
				if _, err := col.DeleteOne(tx, bson.M{"commentId": afterRoot.CommentID}); err != nil {
					return err
				}
				_, err := db.Collection("video-comment-votes").DeleteMany(tx, bson.M{"commentId": afterRoot.CommentID})
				return err
			}
			rootOwner := afterRoot.TargetOwnerAccountID
			if latest.IsTargetAuthor || (rootOwner != "" && latest.AuthorAccountID == rootOwner) {
				authorFilter := bson.M{
					"rootCommentId":    afterRoot.CommentID,
					"moderationStatus": bson.M{"$in": bson.A{api.ModerationApproved, "", nil}},
				}
				if rootOwner != "" {
					authorFilter["$or"] = bson.A{
						bson.M{"isTargetAuthor": true},
						bson.M{"accountId": rootOwner},
					}
				} else {
					authorFilter["isTargetAuthor"] = true
				}
				remaining, cErr := col.CountDocuments(tx, authorFilter, options.Count().SetLimit(1))
				if cErr != nil {
					return cErr
				}
				stillReplied := remaining > 0
				if stillReplied != afterRoot.AuthorReplied {
					_, uErr := col.UpdateOne(tx, bson.M{"commentId": afterRoot.CommentID}, bson.A{
						bson.M{"$set": bson.M{"authorReplied": stillReplied}},
						hotScorePipelineStage(),
					})
					return uErr
				}
			}
		}
		return nil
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

func (s *CommentStore) applyVoteDelta(ctx context.Context, comments *mongo.Collection, commentID string, deltaUp, deltaDown int64, setAuthorLiked *bool) (int64, int64, bool, error) {
	setFields := bson.M{
		"upvotes":   bson.M{"$max": bson.A{int64(0), bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$upvotes", int64(0)}}, deltaUp}}}},
		"downvotes": bson.M{"$max": bson.A{int64(0), bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$downvotes", int64(0)}}, deltaDown}}}},
	}
	if setAuthorLiked != nil {
		setFields["authorLiked"] = *setAuthorLiked
	}
	pipeline := bson.A{
		bson.M{"$set": setFields},
		hotScorePipelineStage(),
	}
	var updated struct {
		Upvotes     int64 `bson:"upvotes"`
		Downvotes   int64 `bson:"downvotes"`
		AuthorLiked bool  `bson:"authorLiked"`
	}
	err := comments.FindOneAndUpdate(
		ctx,
		bson.M{"commentId": commentID},
		pipeline,
		options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"upvotes": 1, "downvotes": 1, "authorLiked": 1}),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, 0, false, api.ErrNotFound
	}
	return updated.Upvotes, updated.Downvotes, updated.AuthorLiked, err
}

func (s *CommentStore) Vote(ctx context.Context, commentID, accountID, direction string, now int64) (api.VoteSummary, error) {
	db, err := s.database()
	if err != nil {
		return api.VoteSummary{}, err
	}
	comments := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	votes := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.Primary()))

	var target commentDoc
	if err := comments.FindOne(ctx, bson.M{"commentId": commentID}, options.FindOne().SetProjection(bson.M{
		"commentId": 1, "targetType": 1, "targetId": 1, "targetOwnerAccountId": 1,
		"videoUuid": 1, "accountId": 1, "uid": 1, "upvotes": 1, "downvotes": 1,
		"authorLiked": 1, "tombstoned": 1, "moderationStatus": 1,
	})).Decode(&target); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
			Direction string `bson:"direction"`
		}
		err = votes.FindOneAndUpdate(
			ctx,
			bson.M{"commentId": commentID, "accountId": accountID},
			bson.M{
				"$set":         bson.M{"direction": direction, "updatedAt": now},
				"$setOnInsert": bson.M{"commentId": commentID, "accountId": accountID, "createdAt": now},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.Before).SetProjection(bson.M{"direction": 1}),
		).Decode(&prev)
		if mongo.IsDuplicateKeyError(err) {
			continue
		}
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	comments := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	votes := db.Collection("video-comment-votes", options.Collection().SetReadPreference(readpref.Primary()))
	var target commentDoc
	if err := comments.FindOne(ctx, bson.M{"commentId": commentID}, options.FindOne().SetProjection(bson.M{
		"commentId": 1, "targetType": 1, "targetId": 1, "targetOwnerAccountId": 1, "videoUuid": 1,
	})).Decode(&target); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		return err
	}
	var deleted struct {
		Direction string `bson:"direction"`
	}
	err = votes.FindOneAndDelete(
		ctx,
		bson.M{"commentId": commentID, "accountId": accountID},
		options.FindOneAndDelete().SetProjection(bson.M{"direction": 1}),
	).Decode(&deleted)
	if errors.Is(err, mongo.ErrNoDocuments) {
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

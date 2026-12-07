package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	detailCacheName       = "videos-detail"
	detailCacheTTL        = 30 * time.Second
	detailCacheMaxEntries = 8192
)

type Database = docconn.Connection

type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type SearchProjection = struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}

type SearchWriter interface {
	Enabled() bool
	Publish(context.Context, SearchProjection) error
	Delete(context.Context, int64) error
}

type IndexIntents interface {
	Intent(ctx context.Context, id int64) (int64, error)
	Confirm(ctx context.Context, id, generation int64) (bool, error)
	Fence(ctx context.Context, id int64) error
	Recheck(ctx context.Context, id int64) error
}

type TagTerms interface {
	BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error)
}

type VideoStore struct {
	DB          docconn.Connection
	Tx          transaction.Transactor
	Clock       clock.Source
	References  AssetReferences
	Index       SearchWriter
	Intents     IndexIntents
	Tags        TagTerms
	JumpPolicy  identifier.IDJumpPolicy
	detailCache hotcache.Namespace
}

func (s *VideoStore) nowMillis() int64 {
	return clock.Now(s.Clock).UnixMilli()
}

func (s *VideoStore) InitCache(factory hotcache.Factory) error {
	if factory == nil {
		return nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       detailCacheName,
		MaxEntries: detailCacheMaxEntries,
		DefaultTTL: detailCacheTTL,
	})
	if err != nil {
		return err
	}
	s.detailCache = ns
	return nil
}

func (s *VideoStore) invalidateCache(videoUUID string, videoID int64) {
	if s.detailCache == nil {
		return
	}
	if videoUUID != "" {
		s.detailCache.Delete("uuid:" + strings.ToLower(videoUUID))
	}
	if videoID > 0 {
		s.detailCache.Delete("id:" + strconv.FormatInt(videoID, 10))
	}
}

type chapterDoc struct {
	Title        string  `bson:"title"`
	StartSeconds float64 `bson:"startSeconds"`
	EndSeconds   float64 `bson:"endSeconds"`
}

type partSegmentsDoc struct {
	IntroStartSeconds *float64 `bson:"introStartSeconds,omitempty"`
	IntroEndSeconds   *float64 `bson:"introEndSeconds,omitempty"`
	OutroStartSeconds *float64 `bson:"outroStartSeconds,omitempty"`
	OutroEndSeconds   *float64 `bson:"outroEndSeconds,omitempty"`
}

type videoPartDoc struct {
	PartID   int              `bson:"id"`
	Title    string           `bson:"videoPartTitle"`
	Link     string           `bson:"link"`
	Duration float64          `bson:"duration,omitempty"`
	Chapters []chapterDoc     `bson:"chapters,omitempty"`
	Segments *partSegmentsDoc `bson:"segments,omitempty"`
}

type commentPolicyDoc struct {
	Mode          string `bson:"mode,omitempty"`
	MinFollowDays int    `bson:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `bson:"countryCode,omitempty"`
	RegionName  string `bson:"regionName,omitempty"`
}

type collaboratorDoc struct {
	AccountID   string `bson:"accountId"`
	UID         int64  `bson:"uid"`
	Role        string `bson:"role"`
	Status      string `bson:"status"`
	InvitedAt   int64  `bson:"invitedAt"`
	RespondedAt int64  `bson:"respondedAt,omitempty"`
}

type videoDoc struct {
	VideoUUID                     string            `bson:"videoUuid"`
	VideoID                       int64             `bson:"videoId,omitempty"`
	PendingReview                 bool              `bson:"pendingReview"`
	Status                        string            `bson:"status"`
	RejectReason                  string            `bson:"rejectReason,omitempty"`
	ScheduledPublishAt            int64             `bson:"scheduledPublishAt,omitempty"`
	Visibility                    string            `bson:"visibility,omitempty"`
	AccessPasswordHash            string            `bson:"accessPasswordHash,omitempty"`
	UnlockSecret                  string            `bson:"unlockSecret,omitempty"`
	AgeRating                     string            `bson:"ageRating,omitempty"`
	YouthPoolApproved             bool              `bson:"youthPoolApproved,omitempty"`
	CommentPolicy                 *commentPolicyDoc `bson:"commentPolicy,omitempty"`
	IPRegion                      *ipRegionDoc      `bson:"ipRegion,omitempty"`
	Format                        string            `bson:"format,omitempty"`
	AspectWidth                   int               `bson:"aspectWidth,omitempty"`
	AspectHeight                  int               `bson:"aspectHeight,omitempty"`
	ExpiresAt                     int64             `bson:"expiresAt,omitempty"`
	StoryArchivedAt               int64             `bson:"storyArchivedAt,omitempty"`
	Collaborators                 []collaboratorDoc `bson:"collaborators,omitempty"`
	AcceptedParticipantAccountIDs []string          `bson:"acceptedParticipantAccountIds,omitempty"`
	AcceptedParticipantUIDs       []int64           `bson:"acceptedParticipantUids,omitempty"`
	Title                         string            `bson:"title"`
	Description                   string            `bson:"description,omitempty"`
	Cover                         string            `bson:"image,omitempty"`
	Category                      string            `bson:"videoCategory,omitempty"`
	Partition                     string            `bson:"partition,omitempty"`
	SubPartition                  string            `bson:"subPartition,omitempty"`
	Copyright                     string            `bson:"copyright,omitempty"`
	OriginalAuthor                string            `bson:"originalAuthor,omitempty"`
	OriginalLink                  string            `bson:"originalLink,omitempty"`
	Duration                      float64           `bson:"duration"`
	TagIDs                        []int64           `bson:"tagIds,omitempty"`
	Parts                         []videoPartDoc    `bson:"videoPart"`
	AuthorAccountID               string            `bson:"uploaderUUID"`
	AuthorUID                     int64             `bson:"uploaderId"`
	WatchedCount                  int64             `bson:"watchedCount"`
	UploadedAt                    int64             `bson:"uploadDate"`
	UpdatedAt                     int64             `bson:"editDateTime"`
}

func effectiveStatus(d videoDoc) string {
	if d.Status != "" {
		return d.Status
	}
	if d.PendingReview {
		return api.StatusPending
	}
	return api.StatusPublished
}

func effectiveVisibility(d videoDoc) string {
	if v := NormalizeVisibility(d.Visibility); v != "" {
		return v
	}
	return api.VisibilityPublic
}

func effectiveFormat(d videoDoc) string {
	if f := NormalizeFormat(d.Format); f != "" {
		return f
	}
	return api.FormatStandard
}

func effectiveAgeRating(d videoDoc) string {
	if r := NormalizeAgeRating(d.AgeRating); r != "" {
		return r
	}
	return "all"
}

func isStoryExpired(d videoDoc, now int64) bool {
	return effectiveFormat(d) == api.FormatStory && d.ExpiresAt > 0 && d.ExpiresAt <= now
}

func isSearchIndexable(d videoDoc, now int64) bool {
	return effectiveStatus(d) == api.StatusPublished &&
		d.VideoID > 0 &&
		effectiveVisibility(d) == api.VisibilityPublic &&
		!isStoryExpired(d, now)
}

func publishedStatusFilter() bson.M {
	return bson.M{"$or": bson.A{
		bson.M{"status": api.StatusPublished},
		bson.M{"status": bson.M{"$exists": false}, "pendingReview": false},
		bson.M{"status": "", "pendingReview": false},
	}}
}

func publicVisibilityFilter() bson.M {
	return bson.M{"$or": bson.A{
		bson.M{"visibility": bson.M{"$exists": false}},
		bson.M{"visibility": ""},
		bson.M{"visibility": api.VisibilityPublic},
	}}
}

func activeStoryFilter(now int64) bson.M {
	return bson.M{"$or": bson.A{
		bson.M{"format": bson.M{"$ne": api.FormatStory}},
		bson.M{"expiresAt": bson.M{"$gt": now}},
	}}
}

func toAPIPart(p videoPartDoc) api.VideoPart {
	out := api.VideoPart{
		PartID:   p.PartID,
		Title:    p.Title,
		Link:     p.Link,
		Duration: p.Duration,
	}
	if len(p.Chapters) > 0 {
		out.Chapters = make([]api.Chapter, 0, len(p.Chapters))
		for _, ch := range p.Chapters {
			out.Chapters = append(out.Chapters, api.Chapter{
				Title:        ch.Title,
				StartSeconds: ch.StartSeconds,
				EndSeconds:   ch.EndSeconds,
			})
		}
	}
	if p.Segments != nil {
		seg := &api.PartSegments{}
		if p.Segments.IntroStartSeconds != nil {
			v := *p.Segments.IntroStartSeconds
			seg.IntroStartSeconds = &v
		}
		if p.Segments.IntroEndSeconds != nil {
			v := *p.Segments.IntroEndSeconds
			seg.IntroEndSeconds = &v
		}
		if p.Segments.OutroStartSeconds != nil {
			v := *p.Segments.OutroStartSeconds
			seg.OutroStartSeconds = &v
		}
		if p.Segments.OutroEndSeconds != nil {
			v := *p.Segments.OutroEndSeconds
			seg.OutroEndSeconds = &v
		}
		out.Segments = seg
	}
	return out
}

func toAPIVideo(d videoDoc) api.Video {
	parts := make([]api.VideoPart, 0, len(d.Parts))
	for _, p := range d.Parts {
		parts = append(parts, toAPIPart(p))
	}
	tagIDs := d.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	status := effectiveStatus(d)
	sc := ""
	if d.VideoID > 0 {
		sc, _ = shortcode.Encode(d.VideoID)
	}
	cp := api.CommentPolicy{Mode: api.CommentPolicyOpen}
	if d.CommentPolicy != nil && d.CommentPolicy.Mode != "" {
		cp.Mode = d.CommentPolicy.Mode
		cp.MinFollowDays = d.CommentPolicy.MinFollowDays
	}
	var ipReg *api.IPRegion
	if d.IPRegion != nil && (d.IPRegion.CountryCode != "" || d.IPRegion.RegionName != "") {
		ipReg = &api.IPRegion{
			CountryCode: d.IPRegion.CountryCode,
			RegionName:  d.IPRegion.RegionName,
		}
	}
	collabs := make([]api.Collaborator, 0, len(d.Collaborators))
	for _, c := range d.Collaborators {
		collabs = append(collabs, api.Collaborator{
			AccountID:   c.AccountID,
			UID:         c.UID,
			Role:        c.Role,
			Status:      c.Status,
			InvitedAt:   c.InvitedAt,
			RespondedAt: c.RespondedAt,
		})
	}
	accIDs := slices.Clone(d.AcceptedParticipantAccountIDs)
	if len(accIDs) == 0 && d.AuthorAccountID != "" {
		accIDs = []string{d.AuthorAccountID}
	}
	accUIDs := slices.Clone(d.AcceptedParticipantUIDs)
	if len(accUIDs) == 0 && d.AuthorUID > 0 {
		accUIDs = []int64{d.AuthorUID}
	}
	partition := d.Partition
	if partition == "" {
		partition = d.Category
	}
	return api.Video{
		VideoUUID:                     d.VideoUUID,
		VideoID:                       d.VideoID,
		ShortCode:                     sc,
		Status:                        status,
		RejectReason:                  d.RejectReason,
		ScheduledPublishAt:            d.ScheduledPublishAt,
		Visibility:                    effectiveVisibility(d),
		HasPassword:                   d.AccessPasswordHash != "",
		AgeRating:                     effectiveAgeRating(d),
		YouthPoolApproved:             d.YouthPoolApproved,
		CommentPolicy:                 cp,
		IPRegion:                      ipReg,
		Format:                        effectiveFormat(d),
		AspectWidth:                   d.AspectWidth,
		AspectHeight:                  d.AspectHeight,
		ExpiresAt:                     d.ExpiresAt,
		StoryArchivedAt:               d.StoryArchivedAt,
		Collaborators:                 collabs,
		AcceptedParticipantAccountIDs: accIDs,
		AcceptedParticipantUIDs:       accUIDs,
		Title:                         d.Title,
		Description:                   d.Description,
		Cover:                         d.Cover,
		Category:                      d.Category,
		Partition:                     partition,
		SubPartition:                  d.SubPartition,
		Copyright:                     d.Copyright,
		OriginalAuthor:                d.OriginalAuthor,
		OriginalLink:                  d.OriginalLink,
		Duration:                      d.Duration,
		TagIDs:                        tagIDs,
		Parts:                         parts,
		AuthorAccountID:               d.AuthorAccountID,
		AuthorUID:                     d.AuthorUID,
		WatchedCount:                  d.WatchedCount,
		UploadedAt:                    d.UploadedAt,
		UpdatedAt:                     d.UpdatedAt,
	}
}

func (s *VideoStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("videos database unavailable")
	}
	return db, nil
}

func (s *VideoStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *VideoStore) allocateVideoID(ctx context.Context, db *mongo.Database, specific *int64) (int64, error) {
	if specific != nil {
		id := *specific
		if id <= 0 || id > identifier.MaxVideoID {
			return 0, api.ErrInvalidVideoID
		}
		for _, colName := range []string{"videos", "removed-videos"} {
			n, err := db.Collection(colName).CountDocuments(ctx, bson.M{"videoId": id}, options.Count().SetLimit(1))
			if err != nil {
				return 0, err
			}
			if n > 0 {
				return 0, api.ErrVideoIDTaken
			}
		}
		_, err := db.Collection("sequence-values").UpdateOne(
			ctx,
			bson.M{"_id": "video"},
			bson.M{"$max": bson.M{"sequenceValue": id}},
			options.UpdateOne().SetUpsert(true),
		)
		return id, err
	}
	var seq struct {
		Val int64 `bson:"sequenceValue"`
	}
	err := db.Collection("sequence-values").FindOneAndUpdate(
		ctx,
		bson.M{"_id": "video"},
		bson.M{"$inc": bson.M{"sequenceValue": int64(1)}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&seq)
	if err != nil {
		return 0, err
	}
	candidate := seq.Val
	if s.JumpPolicy != nil {
		eligible := s.JumpPolicy.NextEligible(candidate)
		if eligible > candidate {
			if eligible > identifier.MaxVideoID {
				return 0, api.ErrInvalidVideoID
			}
			_, err = db.Collection("sequence-values").UpdateOne(
				ctx,
				bson.M{"_id": "video"},
				bson.M{"$max": bson.M{"sequenceValue": eligible}},
				options.UpdateOne().SetUpsert(true),
			)
			if err != nil {
				return 0, err
			}
			candidate = eligible
		}
	}
	return candidate, nil
}

// CreateDraft persists a new video submission bound only to its UUIDv7 videoUuid.
// When SaveAsDraft is true, it is stored as a private draft (pendingReview: false, status: "draft")
// and never enters the moderation queue until submitted.
func (s *VideoStore) CreateDraft(ctx context.Context, in api.CreateDraftInput) (api.Video, error) {
	db, err := s.database()
	if err != nil {
		return api.Video{}, err
	}
	vis := NormalizeVisibility(in.Visibility)
	if vis == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	format := NormalizeFormat(in.Format)
	if format == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	ageRating := NormalizeAgeRating(in.AgeRating)
	if ageRating == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	cp, cpOK := NormalizeCommentPolicy(in.CommentPolicy)
	if !cpOK {
		return api.Video{}, api.ErrInvalidInput
	}
	var passwordHash, unlockSecret string
	if vis == api.VisibilityPassword {
		if in.Password == "" && !in.SaveAsDraft {
			return api.Video{}, api.ErrInvalidInput
		}
		if in.Password != "" {
			passwordHash, err = HashAccessPassword(in.Password)
			if err != nil {
				return api.Video{}, err
			}
			unlockSecret, err = GenerateUnlockSecret()
			if err != nil {
				return api.Video{}, err
			}
		}
	}
	vidUUID, err := identifier.NewVideoUUID()
	if err != nil {
		return api.Video{}, err
	}
	parts := make([]videoPartDoc, 0, len(in.Parts))
	for i, p := range in.Parts {
		pid := p.PartID
		if pid <= 0 {
			pid = i + 1
		}
		maxDur := p.Duration
		if maxDur <= 0 {
			maxDur = in.Duration
		}
		chDocs, segDoc, vErr := ValidatePartChaptersAndSegments(p.Chapters, p.Segments, maxDur)
		if vErr != nil {
			return api.Video{}, vErr
		}
		parts = append(parts, videoPartDoc{
			PartID:   pid,
			Title:    p.Title,
			Link:     p.Link,
			Duration: p.Duration,
			Chapters: chDocs,
			Segments: segDoc,
		})
	}
	status := api.StatusPending
	pendingReview := true
	if in.SaveAsDraft {
		status = api.StatusDraft
		pendingReview = false
	}
	expiresAt := in.ExpiresAt
	if format == api.FormatStory && expiresAt <= 0 {
		expiresAt = in.Now + int64((24 * time.Hour).Milliseconds())
	}
	var ipReg *ipRegionDoc
	if in.IPRegion != nil && (in.IPRegion.CountryCode != "" || in.IPRegion.RegionName != "") {
		ipReg = &ipRegionDoc{CountryCode: in.IPRegion.CountryCode, RegionName: in.IPRegion.RegionName}
	}
	var accIDs []string
	if in.AuthorAccountID != "" {
		accIDs = []string{in.AuthorAccountID}
	}
	var accUIDs []int64
	if in.AuthorUID > 0 {
		accUIDs = []int64{in.AuthorUID}
	}
	partition := strings.TrimSpace(in.Partition)
	if partition == "" {
		partition = strings.TrimSpace(in.Category)
	}
	doc := videoDoc{
		VideoUUID:                     vidUUID,
		PendingReview:                 pendingReview,
		Status:                        status,
		ScheduledPublishAt:            in.ScheduledPublishAt,
		Visibility:                    vis,
		AccessPasswordHash:            passwordHash,
		UnlockSecret:                  unlockSecret,
		AgeRating:                     ageRating,
		YouthPoolApproved:             in.YouthPoolApproved,
		CommentPolicy:                 &commentPolicyDoc{Mode: cp.Mode, MinFollowDays: cp.MinFollowDays},
		IPRegion:                      ipReg,
		Format:                        format,
		AspectWidth:                   in.AspectWidth,
		AspectHeight:                  in.AspectHeight,
		ExpiresAt:                     expiresAt,
		AcceptedParticipantAccountIDs: accIDs,
		AcceptedParticipantUIDs:       accUIDs,
		Title:                         in.Title,
		Description:                   in.Description,
		Cover:                         in.Cover,
		Category:                      in.Category,
		Partition:                     partition,
		SubPartition:                  strings.TrimSpace(in.SubPartition),
		Copyright:                     in.Copyright,
		OriginalAuthor:                in.OriginalAuthor,
		OriginalLink:                  in.OriginalLink,
		Duration:                      in.Duration,
		TagIDs:                        in.TagIDs,
		Parts:                         parts,
		AuthorAccountID:               in.AuthorAccountID,
		AuthorUID:                     in.AuthorUID,
		UploadedAt:                    in.Now,
		UpdatedAt:                     in.Now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if _, err := db.Collection("videos").InsertOne(tx, doc); err != nil {
			return err
		}
		if s.References != nil {
			entity := "video/" + vidUUID
			owner := strconv.FormatInt(in.AuthorUID, 10)
			if in.Cover != "" {
				if err := s.References.Attach(tx, owner, "video-cover", entity, "cover", in.Cover); err != nil {
					return err
				}
			}
			for i, p := range parts {
				if p.Link != "" {
					if err := s.References.Attach(tx, owner, "video-stream", entity, "part/"+strconv.Itoa(i), p.Link); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	return toAPIVideo(doc), nil
}

// UpdateVideo allows an author to edit metadata on drafts, rejected videos (re-submitting
// them to pending review), scheduled, or published videos (reconciling search projection and cache).
func (s *VideoStore) UpdateVideo(ctx context.Context, in api.UpdateVideoInput) (api.Video, error) {
	db, err := s.database()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
		var cur videoDoc
		if err := col.FindOne(tx, bson.M{"videoUuid": in.VideoUUID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		set := bson.M{"editDateTime": in.Now}
		unset := bson.M{}
		if in.Title != nil {
			set["title"] = *in.Title
		}
		if in.Description != nil {
			set["description"] = *in.Description
		}
		if in.Cover != nil {
			set["image"] = *in.Cover
		}
		if in.Category != nil {
			set["videoCategory"] = *in.Category
			if in.Partition == nil && cur.Partition == "" {
				set["partition"] = *in.Category
			}
		}
		if in.Partition != nil {
			p := strings.TrimSpace(*in.Partition)
			if p == "" {
				if in.Category != nil {
					p = strings.TrimSpace(*in.Category)
				} else {
					p = cur.Category
				}
			}
			set["partition"] = p
		}
		if in.SubPartition != nil {
			set["subPartition"] = strings.TrimSpace(*in.SubPartition)
		}
		if in.Copyright != nil {
			set["copyright"] = *in.Copyright
		}
		if in.OriginalAuthor != nil {
			set["originalAuthor"] = *in.OriginalAuthor
		}
		if in.OriginalLink != nil {
			set["originalLink"] = *in.OriginalLink
		}
		if in.Duration != nil {
			set["duration"] = *in.Duration
		}
		if in.TagIDs != nil {
			set["tagIds"] = *in.TagIDs
		}
		targetVis := effectiveVisibility(cur)
		if in.Visibility != nil {
			v := NormalizeVisibility(*in.Visibility)
			if v == "" {
				return api.ErrInvalidInput
			}
			targetVis = v
			set["visibility"] = v
			if v != api.VisibilityPassword {
				unset["accessPasswordHash"] = ""
				unset["unlockSecret"] = ""
			}
		}
		if in.Password != nil && *in.Password != "" {
			hash, hErr := HashAccessPassword(*in.Password)
			if hErr != nil {
				return hErr
			}
			secret, sErr := GenerateUnlockSecret()
			if sErr != nil {
				return sErr
			}
			set["accessPasswordHash"] = hash
			set["unlockSecret"] = secret
		} else if targetVis == api.VisibilityPassword && cur.AccessPasswordHash == "" && effectiveStatus(cur) != api.StatusDraft {
			return api.ErrInvalidInput
		}
		if in.AgeRating != nil {
			r := NormalizeAgeRating(*in.AgeRating)
			if r == "" {
				return api.ErrInvalidInput
			}
			set["ageRating"] = r
		}
		if in.YouthPoolApproved != nil {
			set["youthPoolApproved"] = *in.YouthPoolApproved
		}
		if in.CommentPolicy != nil {
			cp, ok := NormalizeCommentPolicy(in.CommentPolicy)
			if !ok {
				return api.ErrInvalidInput
			}
			set["commentPolicy"] = commentPolicyDoc{Mode: cp.Mode, MinFollowDays: cp.MinFollowDays}
		}
		if in.Format != nil {
			f := NormalizeFormat(*in.Format)
			if f == "" {
				return api.ErrInvalidInput
			}
			set["format"] = f
		}
		if in.AspectWidth != nil {
			set["aspectWidth"] = *in.AspectWidth
		}
		if in.AspectHeight != nil {
			set["aspectHeight"] = *in.AspectHeight
		}
		if in.ExpiresAt != nil {
			set["expiresAt"] = *in.ExpiresAt
		}
		if in.Parts != nil {
			parts := make([]videoPartDoc, 0, len(*in.Parts))
			for i, p := range *in.Parts {
				pid := p.PartID
				if pid <= 0 {
					pid = i + 1
				}
				maxDur := p.Duration
				if maxDur <= 0 {
					if in.Duration != nil {
						maxDur = *in.Duration
					} else {
						maxDur = cur.Duration
					}
				}
				chDocs, segDoc, vErr := ValidatePartChaptersAndSegments(p.Chapters, p.Segments, maxDur)
				if vErr != nil {
					return vErr
				}
				parts = append(parts, videoPartDoc{
					PartID:   pid,
					Title:    p.Title,
					Link:     p.Link,
					Duration: p.Duration,
					Chapters: chDocs,
					Segments: segDoc,
				})
			}
			set["videoPart"] = parts
		}
		if cur.Status == api.StatusRejected {
			set["status"] = api.StatusPending
			set["pendingReview"] = true
			unset["rejectReason"] = ""
		}
		update := bson.M{"$set": set}
		if len(unset) > 0 {
			update["$unset"] = unset
		}
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"videoUuid": in.VideoUUID},
			update,
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return err
		}
		if s.References != nil && in.Cover != nil && *in.Cover != "" {
			owner := strconv.FormatInt(cur.AuthorUID, 10)
			if err := s.References.Attach(tx, owner, "video-cover", "video/"+in.VideoUUID, "cover", *in.Cover); err != nil {
				return err
			}
		}
		if updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
			if err := s.Intents.Fence(tx, updated.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	s.syncSearchIndex(ctx, updated, in.Now)
	return toAPIVideo(updated), nil
}

func (s *VideoStore) syncSearchIndex(ctx context.Context, doc videoDoc, now int64) {
	if s.Index == nil || !s.Index.Enabled() || doc.VideoID <= 0 {
		return
	}
	var gen int64
	if s.Intents != nil {
		gen, _ = s.Intents.Intent(ctx, doc.VideoID)
	}
	var err error
	if isSearchIndexable(doc, now) {
		err = s.Index.Publish(ctx, s.buildProjection(ctx, doc))
	} else {
		err = s.Index.Delete(ctx, doc.VideoID)
	}
	if err == nil && s.Intents != nil && gen > 0 {
		_, _ = s.Intents.Confirm(ctx, doc.VideoID, gen)
	}
}

// ApproveDraft allocates the sequential public videoId inside the approval transaction
// and transitions the submission to published (or scheduled when scheduledPublishAt > now).
func (s *VideoStore) ApproveDraft(ctx context.Context, in api.ApproveInput) (api.Video, error) {
	db, err := s.database()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
		var cur videoDoc
		if err := col.FindOne(tx, bson.M{"videoUuid": in.VideoUUID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		st := effectiveStatus(cur)
		if st == api.StatusPublished || st == api.StatusScheduled {
			return api.ErrAlreadyPublished
		}
		if st == api.StatusDraft {
			return api.ErrInvalidState
		}
		vidID := cur.VideoID
		if vidID <= 0 {
			allocated, err := s.allocateVideoID(tx, db, in.AssignVideoID)
			if err != nil {
				return err
			}
			vidID = allocated
		}
		targetStatus := api.StatusPublished
		unset := bson.M{"rejectReason": ""}
		if cur.ScheduledPublishAt > in.Now {
			targetStatus = api.StatusScheduled
		} else if cur.ScheduledPublishAt > 0 {
			unset["scheduledPublishAt"] = ""
		}
		err := col.FindOneAndUpdate(
			tx,
			bson.M{"videoUuid": in.VideoUUID},
			bson.M{
				"$set": bson.M{
					"videoId":       vidID,
					"pendingReview": false,
					"status":        targetStatus,
					"editDateTime":  in.Now,
				},
				"$unset": unset,
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if mongo.IsDuplicateKeyError(err) {
			return api.ErrVideoIDTaken
		}
		if err != nil {
			return err
		}
		if s.References != nil {
			if err := s.References.Mark(tx, "video/"+in.VideoUUID, "approved"); err != nil {
				return err
			}
		}
		if targetStatus == api.StatusPublished && s.Intents != nil && s.Index != nil && s.Index.Enabled() && isSearchIndexable(updated, in.Now) {
			if err := s.Intents.Fence(tx, vidID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	if isSearchIndexable(updated, in.Now) {
		s.syncSearchIndex(ctx, updated, in.Now)
	}
	return toAPIVideo(updated), nil
}

// RejectDraft marks a pending draft as rejected with a moderation reason so the author
// can inspect, edit, and resubmit it.
func (s *VideoStore) RejectDraft(ctx context.Context, in api.RejectInput) (api.Video, error) {
	db, err := s.database()
	if err != nil {
		return api.Video{}, err
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
	var cur videoDoc
	if err := col.FindOne(ctx, bson.M{"videoUuid": in.VideoUUID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Video{}, api.ErrNotFound
		}
		return api.Video{}, err
	}
	st := effectiveStatus(cur)
	if st == api.StatusPublished || st == api.StatusScheduled {
		return api.Video{}, api.ErrAlreadyPublished
	}
	if st == api.StatusDraft {
		return api.Video{}, api.ErrInvalidState
	}
	var updated videoDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"videoUuid": in.VideoUUID, "pendingReview": true},
		bson.M{"$set": bson.M{
			"status":       api.StatusRejected,
			"rejectReason": in.Reason,
			"editDateTime": in.Now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Video{}, api.ErrAlreadyPublished
	}
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

func (s *VideoStore) buildProjection(ctx context.Context, d videoDoc) SearchProjection {
	marshal := func(v any) json.RawMessage {
		b, _ := json.Marshal(v)
		return b
	}
	tagTerms := make([]string, 0, len(d.TagIDs)*2)
	if len(d.TagIDs) > 0 && s.Tags != nil {
		if byID, err := s.Tags.BatchTermsByIDs(ctx, d.TagIDs); err == nil {
			seen := make(map[string]struct{})
			for _, id := range d.TagIDs {
				for _, term := range byID[id] {
					if term == "" {
						continue
					}
					if _, dup := seen[term]; !dup {
						seen[term] = struct{}{}
						tagTerms = append(tagTerms, term)
					}
				}
			}
		}
	}
	return SearchProjection{
		VideoID:     d.VideoID,
		Title:       marshal(d.Title),
		Description: marshal(d.Description),
		Category:    marshal(d.Category),
		Tags:        marshal(tagTerms),
	}
}

func (s *VideoStore) DeleteByUUID(ctx context.Context, videoUUID, actorAccountID string, isAdmin bool, now int64) (int64, error) {
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	var removed videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
		if err := col.FindOne(tx, bson.M{"videoUuid": videoUUID}).Decode(&removed); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && removed.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		removed.UpdatedAt = now
		if _, err := db.Collection("removed-videos").InsertOne(tx, removed); err != nil {
			return err
		}
		if _, err := col.DeleteOne(tx, bson.M{"videoUuid": videoUUID}); err != nil {
			return err
		}
		if s.References != nil {
			_ = s.References.Mark(tx, "video/"+videoUUID, "archived") // Archival reference mark is best-effort during delete transaction.
		}
		if s.Intents != nil && s.Index != nil && s.Index.Enabled() && removed.VideoID > 0 {
			if err := s.Intents.Fence(tx, removed.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateCache(removed.VideoUUID, removed.VideoID)
	if s.Index != nil && s.Index.Enabled() && removed.VideoID > 0 {
		var gen int64
		if s.Intents != nil {
			gen, _ = s.Intents.Intent(ctx, removed.VideoID)
		}
		if err := s.Index.Delete(ctx, removed.VideoID); err == nil && s.Intents != nil && gen > 0 {
			_, _ = s.Intents.Confirm(ctx, removed.VideoID, gen)
		}
	}
	return removed.VideoID, nil
}

func parseVideoRefFilter(ref string) (filter bson.M, cacheKey string, ok bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, "", false
	}
	if strings.HasPrefix(ref, shortcode.Prefix) {
		id, err := shortcode.Decode(ref)
		if err != nil {
			return nil, "", false
		}
		return bson.M{"videoId": id}, "id:" + strconv.FormatInt(id, 10), true
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil && id > 0 {
		return bson.M{"videoId": id}, "id:" + strconv.FormatInt(id, 10), true
	}
	if len(ref) == 36 && strings.Count(ref, "-") == 4 {
		lower := strings.ToLower(ref)
		return bson.M{"videoUuid": lower}, "uuid:" + lower, true
	}
	return nil, "", false
}

func (s *VideoStore) GetByRef(ctx context.Context, ref string, includePending bool) (api.Video, error) {
	filter, cacheKey, ok := parseVideoRefFilter(ref)
	if !ok {
		return api.Video{}, api.ErrNotFound
	}
	load := func(loadCtx context.Context, rp *readpref.ReadPref) (api.Video, error) {
		db, err := s.database()
		if err != nil {
			return api.Video{}, err
		}
		q := bson.M{}
		if !includePending {
			q = bson.M{"$and": bson.A{filter, publishedStatusFilter()}}
		} else {
			for k, v := range filter {
				q[k] = v
			}
		}
		var doc videoDoc
		err = db.Collection("videos", options.Collection().SetReadPreference(rp)).FindOne(loadCtx, q).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Video{}, api.ErrNotFound
		}
		if err != nil {
			return api.Video{}, err
		}
		return toAPIVideo(doc), nil
	}
	if !includePending && s.detailCache != nil && cacheKey != "" {
		return hotcache.GetOrLoad(ctx, s.detailCache, cacheKey, func(loadCtx context.Context) (api.Video, error) {
			return load(loadCtx, readpref.SecondaryPreferred())
		})
	}
	rp := readpref.SecondaryPreferred()
	if includePending {
		rp = readpref.Primary()
	}
	return load(ctx, rp)
}

func (s *VideoStore) Resolve(ctx context.Context, ref string) (api.ResolvedVideo, bool, error) {
	v, err := s.GetByRef(ctx, ref, false)
	if errors.Is(err, api.ErrNotFound) {
		v, err = s.GetByRef(ctx, ref, true)
	}
	if errors.Is(err, api.ErrNotFound) {
		return api.ResolvedVideo{}, false, nil
	}
	if err != nil {
		return api.ResolvedVideo{}, false, err
	}
	return api.ResolvedVideo{
		VideoUUID:       v.VideoUUID,
		VideoID:         v.VideoID,
		ShortCode:       v.ShortCode,
		AuthorAccountID: v.AuthorAccountID,
		AuthorUID:       v.AuthorUID,
		Published:       v.Status == api.StatusPublished && v.VideoID > 0,
	}, true, nil
}

func (s *VideoStore) BatchByRefs(ctx context.Context, refs []string) (map[string]api.VideoCard, error) {
	if len(refs) == 0 {
		return map[string]api.VideoCard{}, nil
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	var ids []int64
	var uuids []string
	for _, ref := range refs {
		if strings.HasPrefix(ref, shortcode.Prefix) {
			if id, e := shortcode.Decode(ref); e == nil {
				ids = append(ids, id)
			}
		} else if id, e := strconv.ParseInt(ref, 10, 64); e == nil && id > 0 {
			ids = append(ids, id)
		} else if len(ref) == 36 {
			uuids = append(uuids, strings.ToLower(ref))
		}
	}
	var or []bson.M
	if len(ids) > 0 {
		or = append(or, bson.M{"videoId": bson.M{"$in": ids}})
	}
	if len(uuids) > 0 {
		or = append(or, bson.M{"videoUuid": bson.M{"$in": uuids}})
	}
	if len(or) == 0 {
		return map[string]api.VideoCard{}, nil
	}
	filter := bson.M{"$and": bson.A{
		publishedStatusFilter(),
		bson.M{"$or": or},
	}}
	cur, err := db.Collection("videos", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []videoDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make(map[string]api.VideoCard, len(docs)*2)
	for _, d := range docs {
		card := api.VideoCard{
			VideoUUID:       d.VideoUUID,
			VideoID:         d.VideoID,
			Title:           d.Title,
			Cover:           d.Cover,
			Duration:        d.Duration,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
		}
		if d.VideoUUID != "" {
			out[d.VideoUUID] = card
		}
		if d.VideoID > 0 {
			out[strconv.FormatInt(d.VideoID, 10)] = card
			if sc, e := shortcode.Encode(d.VideoID); e == nil {
				out[sc] = card
			}
		}
	}
	return out, nil
}

func (s *VideoStore) ListPublished(ctx context.Context, q api.ListQuery) ([]api.Video, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	now := q.Now
	if now <= 0 {
		now = s.nowMillis()
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	clauses := bson.A{
		publishedStatusFilter(),
		publicVisibilityFilter(),
		activeStoryFilter(now),
	}
	if q.AuthorUID != nil {
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"uploaderId": *q.AuthorUID},
			bson.M{"acceptedParticipantUids": *q.AuthorUID},
		}})
	}
	if q.Format != "" {
		clauses = append(clauses, bson.M{"format": q.Format})
	}
	if p := strings.TrimSpace(q.Partition); p != "" {
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"partition": p},
			bson.M{"partition": bson.M{"$exists": false}, "videoCategory": p},
			bson.M{"partition": "", "videoCategory": p},
		}})
	}
	if sp := strings.TrimSpace(q.SubPartition); sp != "" {
		clauses = append(clauses, bson.M{"subPartition": sp})
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"videoCategory": cat},
			bson.M{"partition": cat},
		}})
	}
	if q.YouthOnly {
		clauses = append(clauses, bson.M{"youthPoolApproved": true})
	}
	if q.MinUploadedAt > 0 {
		clauses = append(clauses, bson.M{"uploadDate": bson.M{"$gte": q.MinUploadedAt}})
	}
	if len(q.TagIDs) > 0 || len(q.BlockedTags) > 0 {
		tagFilter := bson.M{}
		if len(q.TagIDs) > 0 {
			tagFilter["$all"] = q.TagIDs
		}
		if len(q.BlockedTags) > 0 {
			tagFilter["$nin"] = q.BlockedTags
		}
		clauses = append(clauses, bson.M{"tagIds": tagFilter})
	}
	if q.CandidateIDs != nil {
		if len(q.CandidateIDs) == 0 {
			return []api.Video{}, 0, nil
		}
		clauses = append(clauses, bson.M{"videoId": bson.M{"$in": q.CandidateIDs}})
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, bson.M{"uploaderUUID": bson.M{"$nin": q.BlockedAuthors}})
	}
	filter := bson.M{"$and": clauses}

	// Preserve search engine relevance ordering when candidate IDs are provided.
	if q.SortBy == "relevance" && len(q.CandidateIDs) > 0 {
		cur, err := col.Find(ctx, filter, options.Find().SetLimit(int64(len(q.CandidateIDs))))
		if err != nil {
			return nil, 0, err
		}
		defer cur.Close(ctx)
		var docs []videoDoc
		if err := cur.All(ctx, &docs); err != nil {
			return nil, 0, err
		}
		byID := make(map[int64]videoDoc, len(docs))
		for _, d := range docs {
			byID[d.VideoID] = d
		}
		ordered := make([]api.Video, 0, len(docs))
		for _, id := range q.CandidateIDs {
			if d, ok := byID[id]; ok {
				ordered = append(ordered, toAPIVideo(d))
			}
		}
		total := int64(len(ordered))
		start := (q.Page - 1) * q.PageSize
		if start >= len(ordered) {
			return []api.Video{}, total, nil
		}
		end := start + q.PageSize
		if end > len(ordered) {
			end = len(ordered)
		}
		return ordered[start:end], total, nil
	}

	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	dir := int32(-1)
	if q.SortOrder == "asc" {
		dir = 1
	}
	sortField := "uploadDate"
	if q.SortBy == "watchedCount" {
		sortField = "watchedCount"
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: sortField, Value: dir}, {Key: "videoId", Value: dir}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []videoDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

func (s *VideoStore) ListPending(ctx context.Context, page, pageSize int) ([]api.Video, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
	filter := bson.M{"pendingReview": true, "status": bson.M{"$nin": bson.A{api.StatusRejected, api.StatusDraft}}}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "editDateTime", Value: -1}, {Key: "videoUuid", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []videoDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

func (s *VideoStore) ListByAuthor(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]api.Video, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
	clauses := bson.A{bson.M{"uploaderUUID": authorAccountID}}
	switch status {
	case api.StatusDraft:
		clauses = append(clauses, bson.M{"status": api.StatusDraft})
	case api.StatusScheduled:
		clauses = append(clauses, bson.M{"status": api.StatusScheduled})
	case api.StatusPublished:
		clauses = append(clauses, publishedStatusFilter())
	case api.StatusPending:
		clauses = append(clauses, bson.M{"pendingReview": true, "status": bson.M{"$nin": bson.A{api.StatusRejected, api.StatusDraft}}})
	case api.StatusRejected:
		clauses = append(clauses, bson.M{"status": api.StatusRejected})
	}
	filter := bson.M{"$and": clauses}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "uploadDate", Value: -1}, {Key: "videoId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []videoDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

// RestoreIndex reconciles the search index projection for one videoId (used by videoindexworker).
func (s *VideoStore) RestoreIndex(ctx context.Context, id int64, fence func(context.Context) error) error {
	if s.Index == nil || !s.Index.Enabled() {
		return errors.New("video search repair unavailable")
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	now := s.nowMillis()
	return s.withTx(ctx, func(tx context.Context) error {
		var doc videoDoc
		err := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary())).
			FindOne(tx, bson.M{"videoId": id}).Decode(&doc)
		found := err == nil
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return err
		}
		if fence != nil {
			if err := fence(tx); err != nil {
				return err
			}
		}
		if found && isSearchIndexable(doc, now) {
			return s.Index.Publish(tx, s.buildProjection(tx, doc))
		}
		return s.Index.Delete(tx, id)
	})
}

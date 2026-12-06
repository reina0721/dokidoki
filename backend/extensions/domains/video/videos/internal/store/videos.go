package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	detailCacheName       = "videos-detail"
	detailCacheTTL        = 30 * time.Second
	detailCacheMaxEntries = 8192
	detailCacheMaxBytes   = 16 << 20
)

type Database = dbconn.Connection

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
	DB          dbconn.Connection
	Tx          transaction.Transactor
	Clock       clock.Source
	References  AssetReferences
	Index       SearchWriter
	Intents     IndexIntents
	Tags        TagTerms
	JumpPolicy  identifier.IDJumpPolicy
	detailCache hotcache.Namespace
}

func (s *VideoStore) InitCache(factory hotcache.Factory) error {
	if factory == nil {
		return nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       detailCacheName,
		MaxEntries: detailCacheMaxEntries,
		MaxBytes:   detailCacheMaxBytes,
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

func estimateVideoBytes(v api.Video) int64 {
	size := int64(512 + len(v.Title) + len(v.Description) + len(v.Cover) + len(v.TagIDs)*8 + len(v.Parts)*128)
	if size < 512 {
		return 512
	}
	return size
}

type videoPartDoc struct {
	PartID   int     `bson:"id"`
	Title    string  `bson:"videoPartTitle"`
	Link     string  `bson:"link"`
	Duration float64 `bson:"duration,omitempty"`
}

type videoDoc struct {
	VideoUUID       string         `bson:"videoUuid"`
	VideoID         int64          `bson:"videoId,omitempty"`
	PendingReview   bool           `bson:"pendingReview"`
	Status          string         `bson:"status"`
	RejectReason    string         `bson:"rejectReason,omitempty"`
	Title           string         `bson:"title"`
	Description     string         `bson:"description,omitempty"`
	Cover           string         `bson:"image,omitempty"`
	Category        string         `bson:"videoCategory,omitempty"`
	Copyright       string         `bson:"copyright,omitempty"`
	OriginalAuthor  string         `bson:"originalAuthor,omitempty"`
	OriginalLink    string         `bson:"originalLink,omitempty"`
	Duration        float64        `bson:"duration"`
	TagIDs          []int64        `bson:"tagIds,omitempty"`
	Parts           []videoPartDoc `bson:"videoPart"`
	AuthorAccountID string         `bson:"uploaderUUID"`
	AuthorUID       int64          `bson:"uploaderId"`
	WatchedCount    int64          `bson:"watchedCount"`
	UploadedAt      int64          `bson:"uploadDate"`
	UpdatedAt       int64          `bson:"editDateTime"`
}

func toAPIVideo(d videoDoc) api.Video {
	parts := make([]api.VideoPart, 0, len(d.Parts))
	for _, p := range d.Parts {
		parts = append(parts, api.VideoPart{PartID: p.PartID, Title: p.Title, Link: p.Link, Duration: p.Duration})
	}
	tagIDs := d.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	status := d.Status
	if status == "" {
		if d.PendingReview {
			status = api.StatusPending
		} else {
			status = api.StatusPublished
		}
	}
	sc := ""
	if d.VideoID > 0 {
		sc, _ = shortcode.Encode(d.VideoID)
	}
	return api.Video{
		VideoUUID:       d.VideoUUID,
		VideoID:         d.VideoID,
		ShortCode:       sc,
		Status:          status,
		RejectReason:    d.RejectReason,
		Title:           d.Title,
		Description:     d.Description,
		Cover:           d.Cover,
		Category:        d.Category,
		Copyright:       d.Copyright,
		OriginalAuthor:  d.OriginalAuthor,
		OriginalLink:    d.OriginalLink,
		Duration:        d.Duration,
		TagIDs:          tagIDs,
		Parts:           parts,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		WatchedCount:    d.WatchedCount,
		UploadedAt:      d.UploadedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s *VideoStore) database() (*mongo.Database, error) {
	db := dbconn.Database(s.DB)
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

// CreateDraft persists a new pending video draft bound only to its UUIDv7 videoUuid.
func (s *VideoStore) CreateDraft(ctx context.Context, in api.CreateDraftInput) (api.Video, error) {
	db, err := s.database()
	if err != nil {
		return api.Video{}, err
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
		parts = append(parts, videoPartDoc{PartID: pid, Title: p.Title, Link: p.Link, Duration: p.Duration})
	}
	doc := videoDoc{
		VideoUUID:       vidUUID,
		PendingReview:   true,
		Status:          api.StatusPending,
		Title:           in.Title,
		Description:     in.Description,
		Cover:           in.Cover,
		Category:        in.Category,
		Copyright:       in.Copyright,
		OriginalAuthor:  in.OriginalAuthor,
		OriginalLink:    in.OriginalLink,
		Duration:        in.Duration,
		TagIDs:          in.TagIDs,
		Parts:           parts,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		UploadedAt:      in.Now,
		UpdatedAt:       in.Now,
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
// them to pending review), or published videos (refreshing search projection and cache).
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
		if in.Parts != nil {
			parts := make([]videoPartDoc, 0, len(*in.Parts))
			for i, p := range *in.Parts {
				pid := p.PartID
				if pid <= 0 {
					pid = i + 1
				}
				parts = append(parts, videoPartDoc{PartID: pid, Title: p.Title, Link: p.Link, Duration: p.Duration})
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
		if !updated.PendingReview && updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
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
	if !updated.PendingReview && updated.VideoID > 0 && s.Index != nil && s.Index.Enabled() {
		var gen int64
		if s.Intents != nil {
			gen, _ = s.Intents.Intent(ctx, updated.VideoID)
		}
		if err := s.Index.Publish(ctx, s.buildProjection(ctx, updated)); err == nil && s.Intents != nil && gen > 0 {
			_, _ = s.Intents.Confirm(ctx, updated.VideoID, gen)
		}
	}
	return toAPIVideo(updated), nil
}

// ApproveDraft allocates the sequential public videoId inside the approval transaction
// and transitions the draft to published.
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
		if !cur.PendingReview && cur.VideoID > 0 {
			return api.ErrAlreadyPublished
		}
		vidID := cur.VideoID
		if vidID <= 0 {
			allocated, err := s.allocateVideoID(tx, db, in.AssignVideoID)
			if err != nil {
				return err
			}
			vidID = allocated
		}
		err := col.FindOneAndUpdate(
			tx,
			bson.M{"videoUuid": in.VideoUUID},
			bson.M{
				"$set": bson.M{
					"videoId":       vidID,
					"pendingReview": false,
					"status":        api.StatusPublished,
					"editDateTime":  in.Now,
				},
				"$unset": bson.M{"rejectReason": ""},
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
		if s.Intents != nil && s.Index != nil && s.Index.Enabled() {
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
	if s.Index != nil && s.Index.Enabled() && updated.VideoID > 0 {
		var gen int64
		if s.Intents != nil {
			gen, _ = s.Intents.Intent(ctx, updated.VideoID)
		}
		if err := s.Index.Publish(ctx, s.buildProjection(ctx, updated)); err == nil && s.Intents != nil && gen > 0 {
			_, _ = s.Intents.Confirm(ctx, updated.VideoID, gen)
		}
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
	if !cur.PendingReview && cur.VideoID > 0 {
		return api.Video{}, api.ErrAlreadyPublished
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
			_ = s.References.Mark(tx, "video/"+videoUUID, "archived")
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
		for k, v := range filter {
			q[k] = v
		}
		if !includePending {
			q["pendingReview"] = false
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
		return hotcache.Load(ctx, s.detailCache, cacheKey, func(loadCtx context.Context) (api.Video, int64, time.Duration, error) {
			v, err := load(loadCtx, readpref.SecondaryPreferred())
			if err != nil {
				return api.Video{}, 0, 0, err
			}
			return v, estimateVideoBytes(v), 0, nil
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
	cur, err := db.Collection("videos", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"pendingReview": false, "$or": or})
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
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := bson.M{"pendingReview": false}
	if q.AuthorUID != nil {
		filter["uploaderId"] = *q.AuthorUID
	}
	if len(q.TagIDs) > 0 || len(q.BlockedTags) > 0 {
		tagFilter := bson.M{}
		if len(q.TagIDs) > 0 {
			tagFilter["$all"] = q.TagIDs
		}
		if len(q.BlockedTags) > 0 {
			tagFilter["$nin"] = q.BlockedTags
		}
		filter["tagIds"] = tagFilter
	}
	if q.CandidateIDs != nil {
		if len(q.CandidateIDs) == 0 {
			return []api.Video{}, 0, nil
		}
		filter["videoId"] = bson.M{"$in": q.CandidateIDs}
	}
	if len(q.BlockedAuthors) > 0 {
		filter["uploaderUUID"] = bson.M{"$nin": q.BlockedAuthors}
	}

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
	filter := bson.M{"pendingReview": true, "status": bson.M{"$ne": api.StatusRejected}}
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
	filter := bson.M{"uploaderUUID": authorAccountID}
	switch status {
	case api.StatusPublished:
		filter["pendingReview"] = false
	case api.StatusPending:
		filter["pendingReview"] = true
		filter["status"] = bson.M{"$ne": api.StatusRejected}
	case api.StatusRejected:
		filter["pendingReview"] = true
		filter["status"] = api.StatusRejected
	}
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
	return s.withTx(ctx, func(tx context.Context) error {
		var doc videoDoc
		err := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary())).
			FindOne(tx, bson.M{"videoId": id, "pendingReview": false}).Decode(&doc)
		published := err == nil
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return err
		}
		if fence != nil {
			if err := fence(tx); err != nil {
				return err
			}
		}
		if published {
			return s.Index.Publish(tx, s.buildProjection(tx, doc))
		}
		return s.Index.Delete(tx, id)
	})
}

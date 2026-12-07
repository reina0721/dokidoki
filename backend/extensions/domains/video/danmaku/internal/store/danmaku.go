package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/masksvg"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	defaultHighUpvoteThreshold = 10
	maxBatchActionIDs          = 100
	maxStudioAuthorVideos      = 500
	maxEvictPerEmit            = 50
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

type AuthorFeedItem = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Description     string
	Duration        float64
	UploadedAt      int64
	EditedAt        int64
	WatchedCount    int64
	AuthorAccountID string
	AuthorUID       int64
}

type AuthorVideos interface {
	PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error)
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

type DanmakuStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Resolver   VideoResolver
	AuthorFeed AuthorVideos
	Blocking   ContentPolicy
	Relations  BlockRelations
}

type scriptDoc struct {
	X           float64 `bson:"x"`
	Y           float64 `bson:"y"`
	EndX        float64 `bson:"endX"`
	EndY        float64 `bson:"endY"`
	DurationMs  int     `bson:"durationMs"`
	Opacity     float64 `bson:"opacity"`
	FontFamily  string  `bson:"fontFamily,omitempty"`
	ZIndex      int     `bson:"zIndex"`
	Anchor      string  `bson:"anchor,omitempty"`
	RotationDeg float64 `bson:"rotationDeg"`
}

type danmakuDoc struct {
	DanmakuID     string     `bson:"danmakuId"`
	VideoUUID     string     `bson:"videoUuid"`
	VideoID       int64      `bson:"videoId"`
	PartID        int        `bson:"partId"`
	AccountID     string     `bson:"accountId"`
	UID           int64      `bson:"uid"`
	TimeSeconds   float64    `bson:"timeSeconds"`
	Text          string     `bson:"text"`
	Color         string     `bson:"color"`
	Mode          string     `bson:"mode"`
	FontSize      string     `bson:"fontSize"`
	EnableRainbow bool       `bson:"enableRainbow,omitempty"`
	Pool          string     `bson:"pool,omitempty"`
	Script        *scriptDoc `bson:"script,omitempty"`
	UpvoteCount   int64      `bson:"upvoteCount,omitempty"`
	DayKey        string     `bson:"dayKey,omitempty"`
	CreatedAt     int64      `bson:"createdAt"`
}

type removedDanmakuDoc struct {
	DanmakuID     string     `bson:"danmakuId"`
	VideoUUID     string     `bson:"videoUuid"`
	VideoID       int64      `bson:"videoId"`
	PartID        int        `bson:"partId,omitempty"`
	AccountID     string     `bson:"accountId"`
	UID           int64      `bson:"uid"`
	TimeSeconds   float64    `bson:"timeSeconds"`
	Text          string     `bson:"text"`
	Color         string     `bson:"color"`
	Mode          string     `bson:"mode"`
	FontSize      string     `bson:"fontSize"`
	EnableRainbow bool       `bson:"enableRainbow,omitempty"`
	Pool          string     `bson:"pool,omitempty"`
	Script        *scriptDoc `bson:"script,omitempty"`
	UpvoteCount   int64      `bson:"upvoteCount,omitempty"`
	DayKey        string     `bson:"dayKey,omitempty"`
	CreatedAt     int64      `bson:"createdAt"`
	RemovedAt     int64      `bson:"removedAt"`
	RemovedBy     string     `bson:"removedBy"`
}

type danmakuUpvoteDoc struct {
	DanmakuID string `bson:"danmakuId"`
	VideoUUID string `bson:"videoUuid"`
	AccountID string `bson:"accountId"`
	CreatedAt int64  `bson:"createdAt"`
}

type maskKeyframeDoc struct {
	TimeMs int64  `bson:"timeMs"`
	SVG    string `bson:"svg"`
}

type maskSegmentDoc struct {
	VideoUUID    string            `bson:"videoUuid"`
	PartID       int               `bson:"partId"`
	SegmentIndex int               `bson:"segmentIndex"`
	Format       string            `bson:"format"`
	StartMs      int64             `bson:"startMs"`
	EndMs        int64             `bson:"endMs"`
	Version      int64             `bson:"version"`
	Keyframes    []maskKeyframeDoc `bson:"keyframes"`
	UpdatedBy    string            `bson:"updatedBy"`
	UpdatedAt    int64             `bson:"updatedAt"`
}

func dayKeyUTC(millis int64) string {
	if millis <= 0 {
		return ""
	}
	return time.UnixMilli(millis).UTC().Format("2006-01-02")
}

func effectiveThreshold(t int) int64 {
	if t <= 0 {
		return defaultHighUpvoteThreshold
	}
	return int64(t)
}

func toScriptDoc(s *api.ScriptSpec) *scriptDoc {
	if s == nil {
		return nil
	}
	return &scriptDoc{
		X:           s.X,
		Y:           s.Y,
		EndX:        s.EndX,
		EndY:        s.EndY,
		DurationMs:  s.DurationMs,
		Opacity:     s.Opacity,
		FontFamily:  s.FontFamily,
		ZIndex:      s.ZIndex,
		Anchor:      s.Anchor,
		RotationDeg: s.RotationDeg,
	}
}

func toAPIScript(s *scriptDoc) *api.ScriptSpec {
	if s == nil {
		return nil
	}
	return &api.ScriptSpec{
		X:           s.X,
		Y:           s.Y,
		EndX:        s.EndX,
		EndY:        s.EndY,
		DurationMs:  s.DurationMs,
		Opacity:     s.Opacity,
		FontFamily:  s.FontFamily,
		ZIndex:      s.ZIndex,
		Anchor:      s.Anchor,
		RotationDeg: s.RotationDeg,
	}
}

func toAPIItem(d danmakuDoc, threshold int) api.Item {
	dayKey := d.DayKey
	if dayKey == "" && d.CreatedAt > 0 {
		dayKey = dayKeyUTC(d.CreatedAt)
	}
	upvotes := d.UpvoteCount
	if upvotes < 0 {
		upvotes = 0
	}
	return api.Item{
		DanmakuID:     d.DanmakuID,
		VideoUUID:     d.VideoUUID,
		VideoID:       d.VideoID,
		PartID:        api.NormalizePartID(d.PartID),
		AccountID:     d.AccountID,
		TimeSeconds:   d.TimeSeconds,
		Text:          d.Text,
		Color:         d.Color,
		Mode:          d.Mode,
		FontSize:      d.FontSize,
		EnableRainbow: d.EnableRainbow,
		Pool:          api.NormalizePool(d.Pool),
		Script:        toAPIScript(d.Script),
		UpvoteCount:   upvotes,
		HighWeight:    upvotes >= effectiveThreshold(threshold),
		DayKey:        dayKey,
		CreatedAt:     d.CreatedAt,
	}
}

func partFilterClause(partID int) bson.M {
	p := api.NormalizePartID(partID)
	if p == 1 {
		return bson.M{"$or": bson.A{
			bson.M{"partId": 1},
			bson.M{"partId": bson.M{"$exists": false}},
			bson.M{"partId": 0},
		}}
	}
	return bson.M{"partId": p}
}

func poolFilterClause(pool string) bson.M {
	p := api.NormalizePool(pool)
	if p == api.PoolStandard {
		return bson.M{"$or": bson.A{
			bson.M{"pool": api.PoolStandard},
			bson.M{"pool": bson.M{"$exists": false}},
			bson.M{"pool": ""},
		}}
	}
	return bson.M{"pool": p}
}

func combineFilter(clauses ...bson.M) bson.M {
	nonEmpty := make([]bson.M, 0, len(clauses))
	for _, c := range clauses {
		if len(c) > 0 {
			nonEmpty = append(nonEmpty, c)
		}
	}
	if len(nonEmpty) == 0 {
		return bson.M{}
	}
	if len(nonEmpty) == 1 {
		return nonEmpty[0]
	}
	arr := make(bson.A, 0, len(nonEmpty))
	for _, c := range nonEmpty {
		arr = append(arr, c)
	}
	return bson.M{"$and": arr}
}

func (s *DanmakuStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("danmaku database unavailable")
	}
	return db, nil
}

func (s *DanmakuStore) col() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("danmakus"), nil
}

func (s *DanmakuStore) readCol() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("danmakus", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *DanmakuStore) upvoteReadCol() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("danmaku-upvotes", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *DanmakuStore) maskReadCol() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("danmaku-mask-segments", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *DanmakuStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *DanmakuStore) resolveVideo(ctx context.Context, ref string) (ResolvedVideo, error) {
	if s.Resolver == nil {
		return ResolvedVideo{}, errors.New("video resolver unavailable")
	}
	v, found, err := s.Resolver.Resolve(ctx, ref)
	if err != nil {
		return ResolvedVideo{}, err
	}
	if !found || !v.Published {
		return ResolvedVideo{}, api.ErrVideoNotFound
	}
	return v, nil
}

func (s *DanmakuStore) resolveAnyVideo(ctx context.Context, ref string) (ResolvedVideo, error) {
	if s.Resolver == nil {
		return ResolvedVideo{}, errors.New("video resolver unavailable")
	}
	v, found, err := s.Resolver.Resolve(ctx, ref)
	if err != nil {
		return ResolvedVideo{}, err
	}
	if !found {
		return ResolvedVideo{}, api.ErrVideoNotFound
	}
	return v, nil
}

func (s *DanmakuStore) ResolveVideoOwnership(ctx context.Context, ref, _ string) (api.VideoOwnership, error) {
	v, err := s.resolveAnyVideo(ctx, ref)
	if err != nil {
		return api.VideoOwnership{}, err
	}
	return api.VideoOwnership{
		VideoUUID:       v.VideoUUID,
		VideoID:         v.VideoID,
		AuthorAccountID: v.AuthorAccountID,
		Published:       v.Published,
	}, nil
}

func (s *DanmakuStore) Emit(ctx context.Context, in api.EmitInput) (api.Item, error) {
	v, err := s.resolveVideo(ctx, in.VideoRef)
	if err != nil {
		return api.Item{}, err
	}
	if s.Relations != nil && v.AuthorAccountID != "" && v.AuthorAccountID != in.AccountID {
		blocked, byOther, _, err := s.Relations.BlockRelations(ctx, in.AccountID, v.AuthorAccountID, v.AuthorUID)
		if err != nil {
			return api.Item{}, err
		}
		if blocked || byOther {
			return api.Item{}, api.ErrBlocked
		}
	}

	partID := api.NormalizePartID(in.PartID)
	pool := api.NormalizePool(in.Pool)
	if !api.ValidPool(pool) {
		return api.Item{}, api.ErrInvalidInput
	}
	if pool == api.PoolAdvancedScript || pool == api.PoolSubtitleProtected {
		if !in.PrivilegedPoolAllowed && v.AuthorAccountID != in.AccountID {
			return api.Item{}, api.ErrPoolForbidden
		}
	}

	col, err := s.col()
	if err != nil {
		return api.Item{}, err
	}

	// Enforce independent per-video and per-user quotas for privileged pools,
	// or bounded standard-pool eviction that NEVER touches protected/script pools.
	switch pool {
	case api.PoolAdvancedScript:
		videoFilter := combineFilter(bson.M{"videoUuid": v.VideoUUID}, partFilterClause(partID), poolFilterClause(api.PoolAdvancedScript))
		if in.QuotasConfigured || in.AdvancedQuotaPerVideo > 0 {
			cnt, cErr := col.CountDocuments(ctx, videoFilter)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if cnt >= int64(in.AdvancedQuotaPerVideo) {
				return api.Item{}, api.ErrQuotaExceeded
			}
		}
		if in.QuotasConfigured || in.AdvancedQuotaPerUser > 0 {
			userFilter := combineFilter(videoFilter, bson.M{"accountId": in.AccountID})
			cnt, cErr := col.CountDocuments(ctx, userFilter)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if cnt >= int64(in.AdvancedQuotaPerUser) {
				return api.Item{}, api.ErrQuotaExceeded
			}
		}
	case api.PoolSubtitleProtected:
		if in.QuotasConfigured || in.ProtectedQuotaPerVideo > 0 {
			protFilter := combineFilter(bson.M{"videoUuid": v.VideoUUID}, partFilterClause(partID), poolFilterClause(api.PoolSubtitleProtected))
			cnt, cErr := col.CountDocuments(ctx, protFilter)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if cnt >= int64(in.ProtectedQuotaPerVideo) {
				return api.Item{}, api.ErrQuotaExceeded
			}
		}
	case api.PoolStandard:
		if in.StandardPoolLimit > 0 {
			stdFilter := combineFilter(bson.M{"videoUuid": v.VideoUUID}, partFilterClause(partID), poolFilterClause(api.PoolStandard))
			cnt, cErr := col.CountDocuments(ctx, stdFilter)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if cnt >= int64(in.StandardPoolLimit) {
				evictCount := cnt - int64(in.StandardPoolLimit) + 1
				if evictCount > maxEvictPerEmit {
					evictCount = maxEvictPerEmit
				}
				cur, fErr := col.Find(ctx, stdFilter, options.Find().
					SetSort(bson.D{{Key: "createdAt", Value: 1}}).
					SetLimit(evictCount).
					SetProjection(bson.M{"_id": 0, "danmakuId": 1}))
				if fErr != nil {
					return api.Item{}, fErr
				}
				var victims []struct {
					DanmakuID string `bson:"danmakuId"`
				}
				allErr := cur.All(ctx, &victims)
				closeErr := cur.Close(ctx)
				if allErr != nil {
					return api.Item{}, allErr
				}
				if closeErr != nil {
					return api.Item{}, closeErr
				}
				if len(victims) > 0 {
					ids := make([]string, 0, len(victims))
					for _, victim := range victims {
						if victim.DanmakuID != "" {
							ids = append(ids, victim.DanmakuID)
						}
					}
					if len(ids) > 0 {
						if _, dErr := col.DeleteMany(ctx, combineFilter(bson.M{"danmakuId": bson.M{"$in": ids}}, poolFilterClause(api.PoolStandard))); dErr != nil {
							return api.Item{}, dErr
						}
					}
				}
			}
		}
	}

	id, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Item{}, err
	}
	doc := danmakuDoc{
		DanmakuID:     id,
		VideoUUID:     v.VideoUUID,
		VideoID:       v.VideoID,
		PartID:        partID,
		AccountID:     in.AccountID,
		UID:           in.UID,
		TimeSeconds:   in.TimeSeconds,
		Text:          in.Text,
		Color:         in.Color,
		Mode:          in.Mode,
		FontSize:      in.FontSize,
		EnableRainbow: in.EnableRainbow,
		Pool:          pool,
		Script:        toScriptDoc(in.Script),
		UpvoteCount:   0,
		DayKey:        dayKeyUTC(in.Now),
		CreatedAt:     in.Now,
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.Item{}, err
	}
	return toAPIItem(doc, in.HighUpvoteThreshold), nil
}

func (s *DanmakuStore) Delete(ctx context.Context, danmakuID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("danmakus")
	var doc danmakuDoc
	err = col.FindOne(ctx, bson.M{"danmakuId": danmakuID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !isAdmin && doc.AccountID != actorAccountID {
		allowed := false
		if s.Resolver != nil && doc.VideoUUID != "" {
			if v, found, rErr := s.Resolver.Resolve(ctx, doc.VideoUUID); rErr == nil && found && v.AuthorAccountID == actorAccountID {
				allowed = true
			}
		}
		if !allowed {
			return api.ErrForbidden
		}
	}
	archived := toRemovedDoc(doc, actorAccountID, now)
	return s.withTx(ctx, func(tx context.Context) error {
		res, err := col.DeleteOne(tx, bson.M{"danmakuId": danmakuID})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return api.ErrNotFound
		}
		_, err = db.Collection("removed-danmakus").InsertOne(tx, archived)
		if mongo.IsDuplicateKeyError(err) {
			return nil
		}
		return err
	})
}

func toRemovedDoc(doc danmakuDoc, actorAccountID string, now int64) removedDanmakuDoc {
	return removedDanmakuDoc{
		DanmakuID:     doc.DanmakuID,
		VideoUUID:     doc.VideoUUID,
		VideoID:       doc.VideoID,
		PartID:        api.NormalizePartID(doc.PartID),
		AccountID:     doc.AccountID,
		UID:           doc.UID,
		TimeSeconds:   doc.TimeSeconds,
		Text:          doc.Text,
		Color:         doc.Color,
		Mode:          doc.Mode,
		FontSize:      doc.FontSize,
		EnableRainbow: doc.EnableRainbow,
		Pool:          api.NormalizePool(doc.Pool),
		Script:        doc.Script,
		UpvoteCount:   doc.UpvoteCount,
		DayKey:        doc.DayKey,
		CreatedAt:     doc.CreatedAt,
		RemovedAt:     now,
		RemovedBy:     actorAccountID,
	}
}

func (s *DanmakuStore) MigrateLegacyPartIDs(ctx context.Context, limit int) (api.MigrationReport, error) {
	col, err := s.col()
	if err != nil {
		return api.MigrationReport{}, err
	}
	if limit <= 0 {
		limit = 1000
	}
	if limit > 50000 {
		limit = 50000
	}
	legacyFilter := bson.M{"$or": bson.A{
		bson.M{"partId": bson.M{"$exists": false}},
		bson.M{"partId": 0},
	}}
	cur, err := col.Find(ctx, legacyFilter, options.Find().
		SetLimit(int64(limit)).
		SetProjection(bson.M{"_id": 0, "danmakuId": 1}))
	if err != nil {
		return api.MigrationReport{}, err
	}
	var batch []struct {
		DanmakuID string `bson:"danmakuId"`
	}
	allErr := cur.All(ctx, &batch)
	closeErr := cur.Close(ctx)
	if allErr != nil {
		return api.MigrationReport{}, allErr
	}
	if closeErr != nil {
		return api.MigrationReport{}, closeErr
	}

	var report api.MigrationReport
	if len(batch) > 0 {
		ids := make([]string, 0, len(batch))
		for _, row := range batch {
			if row.DanmakuID != "" {
				ids = append(ids, row.DanmakuID)
			}
		}
		if len(ids) > 0 {
			res, uErr := col.UpdateMany(ctx,
				combineFilter(bson.M{"danmakuId": bson.M{"$in": ids}}, legacyFilter),
				bson.M{"$set": bson.M{"partId": 1}},
			)
			if uErr != nil {
				return api.MigrationReport{}, uErr
			}
			report.MatchedCount = res.MatchedCount
			report.ModifiedCount = res.ModifiedCount
		}
	}
	remaining, err := col.CountDocuments(ctx, legacyFilter)
	if err != nil {
		return report, err
	}
	report.RemainingCount = remaining
	return report, nil
}

func (s *DanmakuStore) Upvote(ctx context.Context, danmakuID, accountID string, now int64) (api.UpvoteState, error) {
	db, err := s.database()
	if err != nil {
		return api.UpvoteState{}, err
	}
	col := db.Collection("danmakus")
	upvotes := db.Collection("danmaku-upvotes")

	var existing danmakuDoc
	err = col.FindOne(ctx, bson.M{"danmakuId": danmakuID}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.UpvoteState{}, api.ErrNotFound
	}
	if err != nil {
		return api.UpvoteState{}, err
	}

	var state api.UpvoteState
	err = s.withTx(ctx, func(tx context.Context) error {
		_, insErr := upvotes.InsertOne(tx, danmakuUpvoteDoc{
			DanmakuID: danmakuID,
			VideoUUID: existing.VideoUUID,
			AccountID: accountID,
			CreatedAt: now,
		})
		if mongo.IsDuplicateKeyError(insErr) {
			var cur danmakuDoc
			if fErr := col.FindOne(tx, bson.M{"danmakuId": danmakuID}).Decode(&cur); fErr != nil {
				if errors.Is(fErr, mongo.ErrNoDocuments) {
					return api.ErrNotFound
				}
				return fErr
			}
			state = api.UpvoteState{
				DanmakuID:     danmakuID,
				UpvoteCount:   max(cur.UpvoteCount, 0),
				ViewerUpvoted: true,
			}
			return nil
		}
		if insErr != nil {
			return insErr
		}
		var updated danmakuDoc
		uErr := col.FindOneAndUpdate(
			tx,
			bson.M{"danmakuId": danmakuID},
			bson.M{"$inc": bson.M{"upvoteCount": 1}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if errors.Is(uErr, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if uErr != nil {
			return uErr
		}
		state = api.UpvoteState{
			DanmakuID:     danmakuID,
			UpvoteCount:   max(updated.UpvoteCount, 0),
			ViewerUpvoted: true,
		}
		return nil
	})
	return state, err
}

func (s *DanmakuStore) RemoveUpvote(ctx context.Context, danmakuID, accountID string) (api.UpvoteState, error) {
	db, err := s.database()
	if err != nil {
		return api.UpvoteState{}, err
	}
	col := db.Collection("danmakus")
	upvotes := db.Collection("danmaku-upvotes")

	var existing danmakuDoc
	err = col.FindOne(ctx, bson.M{"danmakuId": danmakuID}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.UpvoteState{}, api.ErrNotFound
	}
	if err != nil {
		return api.UpvoteState{}, err
	}

	var state api.UpvoteState
	err = s.withTx(ctx, func(tx context.Context) error {
		delRes, dErr := upvotes.DeleteOne(tx, bson.M{"danmakuId": danmakuID, "accountId": accountID})
		if dErr != nil {
			return dErr
		}
		if delRes.DeletedCount == 0 {
			var cur danmakuDoc
			if fErr := col.FindOne(tx, bson.M{"danmakuId": danmakuID}).Decode(&cur); fErr != nil {
				if errors.Is(fErr, mongo.ErrNoDocuments) {
					return api.ErrNotFound
				}
				return fErr
			}
			state = api.UpvoteState{
				DanmakuID:     danmakuID,
				UpvoteCount:   max(cur.UpvoteCount, 0),
				ViewerUpvoted: false,
			}
			return nil
		}
		var updated danmakuDoc
		uErr := col.FindOneAndUpdate(
			tx,
			bson.M{"danmakuId": danmakuID, "upvoteCount": bson.M{"$gt": 0}},
			bson.M{"$inc": bson.M{"upvoteCount": -1}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if errors.Is(uErr, mongo.ErrNoDocuments) {
			state = api.UpvoteState{
				DanmakuID:     danmakuID,
				UpvoteCount:   0,
				ViewerUpvoted: false,
			}
			return nil
		}
		if uErr != nil {
			return uErr
		}
		state = api.UpvoteState{
			DanmakuID:     danmakuID,
			UpvoteCount:   max(updated.UpvoteCount, 0),
			ViewerUpvoted: false,
		}
		return nil
	})
	return state, err
}

func (s *DanmakuStore) populateViewerUpvotes(ctx context.Context, viewerAccountID string, items []api.Item) {
	if viewerAccountID == "" || len(items) == 0 {
		return
	}
	col, err := s.upvoteReadCol()
	if err != nil {
		return
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		if it.DanmakuID != "" {
			ids = append(ids, it.DanmakuID)
		}
	}
	if len(ids) == 0 {
		return
	}
	cur, err := col.Find(ctx,
		bson.M{"accountId": viewerAccountID, "danmakuId": bson.M{"$in": ids}},
		options.Find().SetProjection(bson.M{"_id": 0, "danmakuId": 1}),
	)
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	var rows []struct {
		DanmakuID string `bson:"danmakuId"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return
	}
	upvoted := make(map[string]bool, len(rows))
	for _, row := range rows {
		upvoted[row.DanmakuID] = true
	}
	for i := range items {
		if upvoted[items[i].DanmakuID] {
			items[i].ViewerUpvoted = true
		}
	}
}

func (s *DanmakuStore) List(ctx context.Context, q api.RangeQuery) ([]api.Item, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return nil, err
	}
	col, err := s.readCol()
	if err != nil {
		return nil, err
	}
	clauses := []bson.M{
		{"videoUuid": v.VideoUUID},
		partFilterClause(q.PartID),
	}
	if q.Pool != "" {
		clauses = append(clauses, poolFilterClause(q.Pool))
	}
	if q.FromSeconds != nil || q.ToSeconds != nil {
		rng := bson.M{}
		if q.FromSeconds != nil {
			rng["$gte"] = *q.FromSeconds
		}
		if q.ToSeconds != nil {
			rng["$lte"] = *q.ToSeconds
		}
		clauses = append(clauses, bson.M{"timeSeconds": rng})
	}
	var textMatch func(string) bool
	if q.ViewerAccountID != "" && s.Blocking != nil {
		if rules, e := s.Blocking.ForAccount(ctx, q.ViewerAccountID); e == nil {
			var blocked []string
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					blocked = append(blocked, *a)
				}
			}
			if len(blocked) > 0 {
				clauses = append(clauses, bson.M{"accountId": bson.M{"$nin": blocked}})
			}
		}
		textMatch, _ = s.Blocking.TextFilter(ctx, q.ViewerAccountID)
	}
	filter := combineFilter(clauses...)

	limit := int64(q.Limit)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	sortSpec := bson.D{{Key: "timeSeconds", Value: 1}, {Key: "createdAt", Value: 1}}
	fetch := func(skip int64) ([]danmakuDoc, error) {
		cur, err := col.Find(ctx, filter, options.Find().SetSort(sortSpec).SetSkip(skip).SetLimit(limit))
		if err != nil {
			return nil, err
		}
		defer cur.Close(ctx)
		var docs []danmakuDoc
		if err := cur.All(ctx, &docs); err != nil {
			return nil, err
		}
		return docs, nil
	}
	docs, err := fetch(0)
	if err != nil {
		return nil, err
	}
	out := make([]api.Item, 0, len(docs))
	for _, d := range docs {
		if textMatch != nil && textMatch(d.Text) {
			continue
		}
		out = append(out, toAPIItem(d, q.HighUpvoteThreshold))
	}
	// Backfill at most 1 extra page when post-query text filtering removes items.
	if textMatch != nil && len(out) < int(limit) && int64(len(docs)) == limit {
		if extra, extraErr := fetch(limit); extraErr == nil {
			for _, d := range extra {
				if textMatch(d.Text) {
					continue
				}
				out = append(out, toAPIItem(d, q.HighUpvoteThreshold))
				if len(out) >= int(limit) {
					break
				}
			}
		}
	}
	s.populateViewerUpvotes(ctx, q.ViewerAccountID, out)
	return out, nil
}

func (s *DanmakuStore) UpsertMaskSegments(ctx context.Context, in api.UpsertMasksInput) (api.MaskBatchMeta, error) {
	v, err := s.resolveAnyVideo(ctx, in.VideoRef)
	if err != nil {
		return api.MaskBatchMeta{}, err
	}
	if !in.IsAdmin && v.AuthorAccountID != in.ActorAccountID {
		return api.MaskBatchMeta{}, api.ErrForbidden
	}
	clean, err := masksvg.ValidateSegments(in.Format, in.Segments)
	if err != nil {
		return api.MaskBatchMeta{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.MaskBatchMeta{}, err
	}
	col := db.Collection("danmaku-mask-segments")
	partID := api.NormalizePartID(in.PartID)

	var nextVersion int64
	err = s.withTx(ctx, func(tx context.Context) error {
		var latest maskSegmentDoc
		fErr := col.FindOne(
			tx,
			bson.M{"videoUuid": v.VideoUUID, "partId": partID},
			options.FindOne().SetSort(bson.D{{Key: "version", Value: -1}}),
		).Decode(&latest)
		if fErr != nil && !errors.Is(fErr, mongo.ErrNoDocuments) {
			return fErr
		}
		nextVersion = latest.Version + 1

		if in.ReplaceAll {
			if _, dErr := col.DeleteMany(tx, bson.M{"videoUuid": v.VideoUUID, "partId": partID}); dErr != nil {
				return dErr
			}
		}

		for _, seg := range clean {
			kfs := make([]maskKeyframeDoc, 0, len(seg.Keyframes))
			for _, kf := range seg.Keyframes {
				kfs = append(kfs, maskKeyframeDoc{
					TimeMs: kf.TimeMs,
					SVG:    kf.SVG,
				})
			}
			doc := maskSegmentDoc{
				VideoUUID:    v.VideoUUID,
				PartID:       partID,
				SegmentIndex: seg.SegmentIndex,
				Format:       seg.Format,
				StartMs:      seg.StartMs,
				EndMs:        seg.EndMs,
				Version:      nextVersion,
				Keyframes:    kfs,
				UpdatedBy:    in.ActorAccountID,
				UpdatedAt:    in.Now,
			}
			_, uErr := col.ReplaceOne(
				tx,
				bson.M{"videoUuid": v.VideoUUID, "partId": partID, "segmentIndex": seg.SegmentIndex},
				doc,
				options.Replace().SetUpsert(true),
			)
			if uErr != nil {
				return uErr
			}
		}
		return nil
	})
	if err != nil {
		return api.MaskBatchMeta{}, err
	}
	return api.MaskBatchMeta{
		VideoUUID:    v.VideoUUID,
		PartID:       partID,
		Version:      nextVersion,
		SegmentCount: len(clean),
	}, nil
}

func (s *DanmakuStore) ListMaskSegments(ctx context.Context, q api.MaskQuery) (api.MaskList, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return api.MaskList{}, err
	}
	col, err := s.maskReadCol()
	if err != nil {
		return api.MaskList{}, err
	}
	partID := api.NormalizePartID(q.PartID)
	clauses := []bson.M{
		{"videoUuid": v.VideoUUID},
		{"partId": partID},
	}
	if q.FromMs != nil {
		clauses = append(clauses, bson.M{"endMs": bson.M{"$gte": *q.FromMs}})
	}
	if q.ToMs != nil {
		clauses = append(clauses, bson.M{"startMs": bson.M{"$lte": *q.ToMs}})
	}
	limit := int64(q.Limit)
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	cur, err := col.Find(ctx, combineFilter(clauses...), options.Find().
		SetSort(bson.D{{Key: "segmentIndex", Value: 1}}).
		SetLimit(limit))
	if err != nil {
		return api.MaskList{}, err
	}
	defer cur.Close(ctx)
	var docs []maskSegmentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return api.MaskList{}, err
	}

	out := api.MaskList{
		VideoUUID: v.VideoUUID,
		PartID:    partID,
		Segments:  make([]api.MaskSegment, 0, len(docs)),
	}
	for _, d := range docs {
		if d.Version > out.Version {
			out.Version = d.Version
		}
		kfs := make([]api.MaskKeyframe, 0, len(d.Keyframes))
		for _, kf := range d.Keyframes {
			kfs = append(kfs, api.MaskKeyframe{
				TimeMs: kf.TimeMs,
				SVG:    kf.SVG,
			})
		}
		out.Segments = append(out.Segments, api.MaskSegment{
			SegmentIndex: d.SegmentIndex,
			Format:       d.Format,
			StartMs:      d.StartMs,
			EndMs:        d.EndMs,
			Version:      d.Version,
			Keyframes:    kfs,
			UpdatedAt:    d.UpdatedAt,
		})
	}
	return out, nil
}

func (s *DanmakuStore) ListHistoryDates(ctx context.Context, videoRef string, partID, limit int) ([]api.HistoryDate, error) {
	v, err := s.resolveVideo(ctx, videoRef)
	if err != nil {
		return nil, err
	}
	col, err := s.readCol()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 366 {
		limit = 90
	}
	matchFilter := combineFilter(bson.M{"videoUuid": v.VideoUUID}, partFilterClause(partID))
	dayExpr := bson.M{"$cond": bson.A{
		bson.M{"$and": bson.A{
			bson.M{"$ne": bson.A{"$dayKey", ""}},
			bson.M{"$ne": bson.A{"$dayKey", nil}},
		}},
		"$dayKey",
		bson.M{"$cond": bson.A{
			bson.M{"$gt": bson.A{"$createdAt", 0}},
			bson.M{"$dateToString": bson.M{
				"format": "%Y-%m-%d",
				"date":   bson.M{"$toDate": "$createdAt"},
			}},
			"",
		}},
	}}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: matchFilter}},
		{{Key: "$project", Value: bson.M{"resolvedDay": dayExpr}}},
		{{Key: "$match", Value: bson.M{"resolvedDay": bson.M{"$ne": ""}}}},
		{{Key: "$group", Value: bson.M{"_id": "$resolvedDay", "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: -1}}}},
		{{Key: "$limit", Value: limit}},
	}
	cur, err := col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rows []struct {
		Date  string `bson:"_id"`
		Count int64  `bson:"count"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	out := make([]api.HistoryDate, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.HistoryDate{Date: r.Date, Count: r.Count})
	}
	return out, nil
}

func (s *DanmakuStore) ListHistory(ctx context.Context, q api.HistoryQuery) ([]api.Item, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return nil, err
	}
	col, err := s.readCol()
	if err != nil {
		return nil, err
	}
	clauses := []bson.M{
		{"videoUuid": v.VideoUUID},
		partFilterClause(q.PartID),
		{"createdAt": bson.M{"$lt": q.EndOfDayExclusiveMs}},
	}
	var textMatch func(string) bool
	if q.ViewerAccountID != "" && s.Blocking != nil {
		if rules, e := s.Blocking.ForAccount(ctx, q.ViewerAccountID); e == nil {
			var blocked []string
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					blocked = append(blocked, *a)
				}
			}
			if len(blocked) > 0 {
				clauses = append(clauses, bson.M{"accountId": bson.M{"$nin": blocked}})
			}
		}
		textMatch, _ = s.Blocking.TextFilter(ctx, q.ViewerAccountID)
	}
	limit := int64(q.Limit)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	cur, err := col.Find(ctx, combineFilter(clauses...), options.Find().
		SetSort(bson.D{{Key: "timeSeconds", Value: 1}, {Key: "createdAt", Value: 1}}).
		SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []danmakuDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Item, 0, len(docs))
	for _, d := range docs {
		if textMatch != nil && textMatch(d.Text) {
			continue
		}
		out = append(out, toAPIItem(d, q.HighUpvoteThreshold))
	}
	s.populateViewerUpvotes(ctx, q.ViewerAccountID, out)
	return out, nil
}

func (s *DanmakuStore) SearchStudio(ctx context.Context, q api.StudioSearchQuery) ([]api.Item, int64, error) {
	var videoUUIDs []string
	if strings.TrimSpace(q.VideoRef) != "" {
		v, err := s.resolveAnyVideo(ctx, q.VideoRef)
		if err != nil {
			return nil, 0, err
		}
		if v.AuthorAccountID != q.ActorAccountID {
			return nil, 0, api.ErrForbidden
		}
		videoUUIDs = []string{v.VideoUUID}
	} else {
		if s.AuthorFeed == nil {
			return []api.Item{}, 0, nil
		}
		videos, _, err := s.AuthorFeed.PageByAuthors(ctx, []string{q.ActorAccountID}, 1, maxStudioAuthorVideos)
		if err != nil {
			return nil, 0, err
		}
		seen := make(map[string]bool, len(videos))
		for _, v := range videos {
			if v.VideoUUID != "" && !seen[v.VideoUUID] {
				seen[v.VideoUUID] = true
				videoUUIDs = append(videoUUIDs, v.VideoUUID)
			}
		}
		if len(videoUUIDs) == 0 {
			return []api.Item{}, 0, nil
		}
	}

	col, err := s.readCol()
	if err != nil {
		return nil, 0, err
	}
	clauses := []bson.M{
		{"videoUuid": bson.M{"$in": videoUUIDs}},
	}
	if q.PartID > 0 {
		clauses = append(clauses, partFilterClause(q.PartID))
	}
	if q.Pool != "" {
		clauses = append(clauses, poolFilterClause(q.Pool))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, bson.M{"text": bson.M{
			"$regex":   regexp.QuoteMeta(kw),
			"$options": "i",
		}})
	}
	filter := combineFilter(clauses...)

	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	skip := int64(page-1) * int64(pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []danmakuDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Item, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIItem(d, q.HighUpvoteThreshold))
	}
	return out, total, nil
}

func (s *DanmakuStore) BatchAction(ctx context.Context, in api.BatchActionInput) (api.BatchActionReport, error) {
	switch in.Action {
	case api.BatchActionDelete, api.BatchActionProtect, api.BatchActionUnprotect:
	default:
		return api.BatchActionReport{}, api.ErrInvalidInput
	}
	ids := dedupeNonEmptyIDs(in.DanmakuIDs)
	if len(ids) == 0 || len(ids) > maxBatchActionIDs {
		return api.BatchActionReport{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.BatchActionReport{}, err
	}
	col := db.Collection("danmakus")
	cur, err := col.Find(ctx, bson.M{"danmakuId": bson.M{"$in": ids}})
	if err != nil {
		return api.BatchActionReport{}, err
	}
	var docs []danmakuDoc
	allErr := cur.All(ctx, &docs)
	closeErr := cur.Close(ctx)
	if allErr != nil {
		return api.BatchActionReport{}, allErr
	}
	if closeErr != nil {
		return api.BatchActionReport{}, closeErr
	}

	// Verify ownership of every video referenced by matched danmaku BEFORE any mutation.
	verifiedVideos := make(map[string]bool)
	foundIDs := make(map[string]bool, len(docs))
	matchedIDs := make([]string, 0, len(docs))
	for _, d := range docs {
		foundIDs[d.DanmakuID] = true
		matchedIDs = append(matchedIDs, d.DanmakuID)
		if d.VideoUUID == "" {
			return api.BatchActionReport{}, api.ErrForbidden
		}
		if verifiedVideos[d.VideoUUID] {
			continue
		}
		v, vErr := s.resolveAnyVideo(ctx, d.VideoUUID)
		if vErr != nil {
			if errors.Is(vErr, api.ErrVideoNotFound) {
				return api.BatchActionReport{}, api.ErrForbidden
			}
			return api.BatchActionReport{}, vErr
		}
		if v.AuthorAccountID != in.ActorAccountID {
			return api.BatchActionReport{}, api.ErrForbidden
		}
		verifiedVideos[d.VideoUUID] = true
	}

	notFound := make([]string, 0)
	for _, id := range ids {
		if !foundIDs[id] {
			notFound = append(notFound, id)
		}
	}

	report := api.BatchActionReport{
		Action:         in.Action,
		RequestedCount: len(ids),
		NotFoundIDs:    notFound,
	}
	if len(matchedIDs) == 0 {
		return report, nil
	}

	err = s.withTx(ctx, func(tx context.Context) error {
		switch in.Action {
		case api.BatchActionDelete:
			res, dErr := col.DeleteMany(tx, bson.M{"danmakuId": bson.M{"$in": matchedIDs}})
			if dErr != nil {
				return dErr
			}
			report.AffectedCount = res.DeletedCount
			removedCol := db.Collection("removed-danmakus")
			for _, doc := range docs {
				_, insErr := removedCol.InsertOne(tx, toRemovedDoc(doc, in.ActorAccountID, in.Now))
				if insErr != nil && !mongo.IsDuplicateKeyError(insErr) {
					return insErr
				}
			}
		case api.BatchActionProtect:
			res, uErr := col.UpdateMany(tx,
				bson.M{"danmakuId": bson.M{"$in": matchedIDs}},
				bson.M{"$set": bson.M{"pool": api.PoolSubtitleProtected}},
			)
			if uErr != nil {
				return uErr
			}
			report.AffectedCount = res.ModifiedCount
		case api.BatchActionUnprotect:
			res, uErr := col.UpdateMany(tx,
				bson.M{"danmakuId": bson.M{"$in": matchedIDs}, "pool": api.PoolSubtitleProtected},
				bson.M{"$set": bson.M{"pool": api.PoolStandard}},
			)
			if uErr != nil {
				return uErr
			}
			report.AffectedCount = res.ModifiedCount
		}
		return nil
	})
	return report, err
}

func dedupeNonEmptyIDs(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

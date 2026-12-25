package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/masksvg"
)

const (
	defaultHighUpvoteThreshold = 10
	maxBatchActionIDs          = 100
	maxStudioAuthorVideos      = 500
	maxEvictPerEmit            = 50
	maxLegacyHistoryDateScan   = 5000
)

type ResolvedVideo = domain.ResolvedVideo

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
	Store      datastore.Store
	Resolver   VideoResolver
	AuthorFeed AuthorVideos
	Blocking   ContentPolicy
	Relations  BlockRelations
}

type scriptDoc struct {
	X           float64 `store:"x"`
	Y           float64 `store:"y"`
	EndX        float64 `store:"endX"`
	EndY        float64 `store:"endY"`
	DurationMs  int     `store:"durationMs"`
	Opacity     float64 `store:"opacity"`
	FontFamily  string  `store:"fontFamily,omitempty"`
	ZIndex      int     `store:"zIndex"`
	Anchor      string  `store:"anchor,omitempty"`
	RotationDeg float64 `store:"rotationDeg"`
}

type danmakuDoc struct {
	DanmakuID     string     `store:"danmakuId"`
	VideoUUID     string     `store:"videoUuid"`
	VideoID       int64      `store:"videoId"`
	PartID        int        `store:"partId"`
	AccountID     string     `store:"accountId"`
	UID           int64      `store:"uid"`
	TimeSeconds   float64    `store:"timeSeconds"`
	Text          string     `store:"text"`
	Color         string     `store:"color"`
	Mode          string     `store:"mode"`
	FontSize      string     `store:"fontSize"`
	EnableRainbow bool       `store:"enableRainbow,omitempty"`
	Pool          string     `store:"pool,omitempty"`
	Script        *scriptDoc `store:"script,omitempty"`
	UpvoteCount   int64      `store:"upvoteCount,omitempty"`
	DayKey        string     `store:"dayKey,omitempty"`
	CreatedAt     int64      `store:"createdAt"`
}

type removedDanmakuDoc struct {
	DanmakuID     string     `store:"danmakuId"`
	VideoUUID     string     `store:"videoUuid"`
	VideoID       int64      `store:"videoId"`
	PartID        int        `store:"partId,omitempty"`
	AccountID     string     `store:"accountId"`
	UID           int64      `store:"uid"`
	TimeSeconds   float64    `store:"timeSeconds"`
	Text          string     `store:"text"`
	Color         string     `store:"color"`
	Mode          string     `store:"mode"`
	FontSize      string     `store:"fontSize"`
	EnableRainbow bool       `store:"enableRainbow,omitempty"`
	Pool          string     `store:"pool,omitempty"`
	Script        *scriptDoc `store:"script,omitempty"`
	UpvoteCount   int64      `store:"upvoteCount,omitempty"`
	DayKey        string     `store:"dayKey,omitempty"`
	CreatedAt     int64      `store:"createdAt"`
	RemovedAt     int64      `store:"removedAt"`
	RemovedBy     string     `store:"removedBy"`
}

type danmakuUpvoteDoc struct {
	DanmakuID string `store:"danmakuId"`
	VideoUUID string `store:"videoUuid"`
	AccountID string `store:"accountId"`
	CreatedAt int64  `store:"createdAt"`
}

type maskKeyframeDoc struct {
	TimeMs int64  `store:"timeMs"`
	SVG    string `store:"svg"`
}

type maskSegmentDoc struct {
	VideoUUID    string            `store:"videoUuid"`
	PartID       int               `store:"partId"`
	SegmentIndex int               `store:"segmentIndex"`
	Format       string            `store:"format"`
	StartMs      int64             `store:"startMs"`
	EndMs        int64             `store:"endMs"`
	Version      int64             `store:"version"`
	Keyframes    []maskKeyframeDoc `store:"keyframes"`
	UpdatedBy    string            `store:"updatedBy"`
	UpdatedAt    int64             `store:"updatedAt"`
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
		UID:           d.UID,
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

func partFilterClause(partID int) datastore.Filter {
	p := api.NormalizePartID(partID)
	if p == 1 {
		return datastore.Or(
			datastore.Eq("partId", 1),
			datastore.Exists("partId", false),
			datastore.Eq("partId", 0),
		)
	}
	return datastore.Eq("partId", p)
}

func poolFilterClause(pool string) datastore.Filter {
	p := api.NormalizePool(pool)
	if p == api.PoolStandard {
		return datastore.Or(
			datastore.Eq("pool", api.PoolStandard),
			datastore.Exists("pool", false),
			datastore.Eq("pool", ""),
		)
	}
	return datastore.Eq("pool", p)
}

func (s *DanmakuStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("danmaku datastore unavailable")
	}
	return s.Store, nil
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

	st, err := s.requireStore()
	if err != nil {
		return api.Item{}, err
	}
	col := st.Collection(DanmakuCollection)

	// Enforce independent per-video and per-user quotas for privileged pools via bounded Skip+Limit probes,
	// or bounded standard-pool eviction that NEVER touches protected/script pools or scans unbounded rows.
	switch pool {
	case api.PoolAdvancedScript:
		videoFilter := datastore.And(datastore.Eq("videoUuid", v.VideoUUID), partFilterClause(partID), poolFilterClause(api.PoolAdvancedScript))
		if in.QuotasConfigured || in.AdvancedQuotaPerVideo > 0 {
			exceeded, cErr := hasAtLeastCount(ctx, col, videoFilter, in.AdvancedQuotaPerVideo)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if exceeded {
				return api.Item{}, api.ErrQuotaExceeded
			}
		}
		if in.QuotasConfigured || in.AdvancedQuotaPerUser > 0 {
			userFilter := datastore.And(videoFilter, datastore.Eq("accountId", in.AccountID))
			exceeded, cErr := hasAtLeastCount(ctx, col, userFilter, in.AdvancedQuotaPerUser)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if exceeded {
				return api.Item{}, api.ErrQuotaExceeded
			}
		}
	case api.PoolSubtitleProtected:
		if in.QuotasConfigured || in.ProtectedQuotaPerVideo > 0 {
			protFilter := datastore.And(datastore.Eq("videoUuid", v.VideoUUID), partFilterClause(partID), poolFilterClause(api.PoolSubtitleProtected))
			exceeded, cErr := hasAtLeastCount(ctx, col, protFilter, in.ProtectedQuotaPerVideo)
			if cErr != nil {
				return api.Item{}, cErr
			}
			if exceeded {
				return api.Item{}, api.ErrQuotaExceeded
			}
		}
	case api.PoolStandard:
		if in.StandardPoolLimit > 0 {
			stdFilter := datastore.And(datastore.Eq("videoUuid", v.VideoUUID), partFilterClause(partID), poolFilterClause(api.PoolStandard))
			var overflowProbe []struct {
				DanmakuID string `store:"danmakuId"`
			}
			if pErr := col.Find(ctx, stdFilter, datastore.FindOptions{
				Skip:       int64(in.StandardPoolLimit - 1),
				Limit:      maxEvictPerEmit,
				Projection: []string{"danmakuId"},
			}, &overflowProbe); pErr != nil {
				return api.Item{}, pErr
			}
			if evictCount := int64(len(overflowProbe)); evictCount > 0 {
				var victims []struct {
					DanmakuID string `store:"danmakuId"`
				}
				if fErr := col.Find(ctx, stdFilter, datastore.FindOptions{
					Sort:       []datastore.SortField{datastore.Asc("createdAt")},
					Limit:      evictCount,
					Projection: []string{"danmakuId"},
				}, &victims); fErr != nil {
					return api.Item{}, fErr
				}
				if len(victims) > 0 {
					ids := make([]string, 0, len(victims))
					for _, victim := range victims {
						if victim.DanmakuID != "" {
							ids = append(ids, victim.DanmakuID)
						}
					}
					if len(ids) > 0 {
						if _, dErr := col.DeleteMany(ctx, datastore.And(datastore.In("danmakuId", ids), poolFilterClause(api.PoolStandard))); dErr != nil {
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
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.Item{}, err
	}
	return toAPIItem(doc, in.HighUpvoteThreshold), nil
}

func (s *DanmakuStore) Delete(ctx context.Context, danmakuID, actorAccountID string, isAdmin bool, now int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	col := st.Collection(DanmakuCollection)
	var doc danmakuDoc
	err = col.FindOne(ctx, datastore.Eq("danmakuId", danmakuID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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
	return st.WithinTx(ctx, func(tx context.Context) error {
		deleted, err := col.DeleteOne(tx, datastore.Eq("danmakuId", danmakuID))
		if err != nil {
			return err
		}
		if deleted == 0 {
			return api.ErrNotFound
		}
		err = st.Collection(RemovedDanmakuCollection).InsertOne(tx, archived)
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	st, err := s.requireStore()
	if err != nil {
		return api.MigrationReport{}, err
	}
	col := st.Collection(DanmakuCollection)
	if limit <= 0 {
		limit = 1000
	}
	if limit > 50000 {
		limit = 50000
	}
	legacyFilter := datastore.Or(
		datastore.Exists("partId", false),
		datastore.Eq("partId", 0),
	)
	var batch []struct {
		DanmakuID string `store:"danmakuId"`
	}
	if err := col.Find(ctx, legacyFilter, datastore.FindOptions{
		Limit:      int64(limit),
		Projection: []string{"danmakuId"},
	}, &batch); err != nil {
		return api.MigrationReport{}, err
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
			res, uErr := col.UpdateMany(
				ctx,
				datastore.And(datastore.In("danmakuId", ids), legacyFilter),
				datastore.NewMutation().Set("partId", 1),
			)
			if uErr != nil {
				return api.MigrationReport{}, uErr
			}
			report.MatchedCount = res.Matched
			report.ModifiedCount = res.Modified
		}
	}
	remaining, err := col.Count(ctx, legacyFilter)
	if err != nil {
		return report, err
	}
	report.RemainingCount = remaining
	return report, nil
}

func (s *DanmakuStore) Upvote(ctx context.Context, danmakuID, accountID string, now int64) (api.UpvoteState, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.UpvoteState{}, err
	}
	col := st.Collection(DanmakuCollection)
	upvotes := st.Collection(DanmakuUpvotesCollection)

	var existing danmakuDoc
	err = col.FindOne(ctx, datastore.Eq("danmakuId", danmakuID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.UpvoteState{}, api.ErrNotFound
	}
	if err != nil {
		return api.UpvoteState{}, err
	}

	var state api.UpvoteState
	err = st.WithinTx(ctx, func(tx context.Context) error {
		insErr := upvotes.InsertOne(tx, danmakuUpvoteDoc{
			DanmakuID: danmakuID,
			VideoUUID: existing.VideoUUID,
			AccountID: accountID,
			CreatedAt: now,
		})
		if errors.Is(insErr, datastore.ErrDuplicateKey) {
			var cur danmakuDoc
			if fErr := col.FindOne(tx, datastore.Eq("danmakuId", danmakuID), datastore.FindOneOptions{}, &cur); fErr != nil {
				if errors.Is(fErr, datastore.ErrNotFound) {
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
			datastore.Eq("danmakuId", danmakuID),
			datastore.NewMutation().Inc("upvoteCount", int64(1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(uErr, datastore.ErrNotFound) {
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
	st, err := s.requireStore()
	if err != nil {
		return api.UpvoteState{}, err
	}
	col := st.Collection(DanmakuCollection)
	upvotes := st.Collection(DanmakuUpvotesCollection)

	var existing danmakuDoc
	err = col.FindOne(ctx, datastore.Eq("danmakuId", danmakuID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.UpvoteState{}, api.ErrNotFound
	}
	if err != nil {
		return api.UpvoteState{}, err
	}

	var state api.UpvoteState
	err = st.WithinTx(ctx, func(tx context.Context) error {
		deleted, dErr := upvotes.DeleteOne(tx, datastore.And(
			datastore.Eq("danmakuId", danmakuID),
			datastore.Eq("accountId", accountID),
		))
		if dErr != nil {
			return dErr
		}
		if deleted == 0 {
			var cur danmakuDoc
			if fErr := col.FindOne(tx, datastore.Eq("danmakuId", danmakuID), datastore.FindOneOptions{}, &cur); fErr != nil {
				if errors.Is(fErr, datastore.ErrNotFound) {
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
			datastore.And(
				datastore.Eq("danmakuId", danmakuID),
				datastore.Gt("upvoteCount", int64(0)),
			),
			datastore.NewMutation().Inc("upvoteCount", int64(-1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(uErr, datastore.ErrNotFound) {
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
	st, err := s.requireStore()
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
	var rows []struct {
		DanmakuID string `store:"danmakuId"`
	}
	if err := st.Collection(DanmakuUpvotesCollection).Find(
		ctx,
		datastore.And(
			datastore.Eq("accountId", viewerAccountID),
			datastore.In("danmakuId", ids),
		),
		datastore.FindOptions{Projection: []string{"danmakuId"}},
		&rows,
	); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	col := st.Collection(DanmakuCollection)
	clauses := []datastore.Filter{
		datastore.Eq("videoUuid", v.VideoUUID),
		partFilterClause(q.PartID),
	}
	if q.Pool != "" {
		clauses = append(clauses, poolFilterClause(q.Pool))
	}
	if q.FromSeconds != nil {
		clauses = append(clauses, datastore.Gte("timeSeconds", *q.FromSeconds))
	}
	if q.ToSeconds != nil {
		clauses = append(clauses, datastore.Lte("timeSeconds", *q.ToSeconds))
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
				clauses = append(clauses, datastore.Nin("accountId", blocked))
			}
		}
		textMatch, _ = s.Blocking.TextFilter(ctx, q.ViewerAccountID)
	}
	filter := datastore.And(clauses...)

	limit := int64(q.Limit)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	sortSpec := []datastore.SortField{datastore.Asc("timeSeconds"), datastore.Asc("createdAt")}
	fetch := func(skip int64) ([]danmakuDoc, error) {
		var docs []danmakuDoc
		if err := col.Find(ctx, filter, datastore.FindOptions{
			Sort:  sortSpec,
			Skip:  skip,
			Limit: limit,
		}, &docs); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return api.MaskBatchMeta{}, err
	}
	col := st.Collection(MaskSegmentsCollection)
	partID := api.NormalizePartID(in.PartID)

	var nextVersion int64
	err = st.WithinTx(ctx, func(tx context.Context) error {
		var latest maskSegmentDoc
		fErr := col.FindOne(
			tx,
			datastore.And(
				datastore.Eq("videoUuid", v.VideoUUID),
				datastore.Eq("partId", partID),
			),
			datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("version")}},
			&latest,
		)
		if fErr != nil && !errors.Is(fErr, datastore.ErrNotFound) {
			return fErr
		}
		nextVersion = latest.Version + 1

		if in.ReplaceAll {
			if _, dErr := col.DeleteMany(tx, datastore.And(
				datastore.Eq("videoUuid", v.VideoUUID),
				datastore.Eq("partId", partID),
			)); dErr != nil {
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
				datastore.And(
					datastore.Eq("videoUuid", v.VideoUUID),
					datastore.Eq("partId", partID),
					datastore.Eq("segmentIndex", seg.SegmentIndex),
				),
				doc,
				true,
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
	st, err := s.requireStore()
	if err != nil {
		return api.MaskList{}, err
	}
	partID := api.NormalizePartID(q.PartID)
	clauses := []datastore.Filter{
		datastore.Eq("videoUuid", v.VideoUUID),
		datastore.Eq("partId", partID),
	}
	if q.FromMs != nil {
		clauses = append(clauses, datastore.Gte("endMs", *q.FromMs))
	}
	if q.ToMs != nil {
		clauses = append(clauses, datastore.Lte("startMs", *q.ToMs))
	}
	limit := int64(q.Limit)
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	var docs []maskSegmentDoc
	if err := st.Collection(MaskSegmentsCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("segmentIndex")},
			Limit: limit,
		},
		&docs,
	); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 366 {
		limit = 90
	}
	col := st.Collection(DanmakuCollection)
	matchFilter := datastore.And(datastore.Eq("videoUuid", v.VideoUUID), partFilterClause(partID))

	var grouped []struct {
		Date  string `store:"_id"`
		Count int64  `store:"count"`
	}
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match: datastore.And(
			matchFilter,
			datastore.Exists("dayKey", true),
			datastore.NinAny("dayKey", "", nil),
		),
		GroupBy: []string{"dayKey"},
		Metrics: []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
		Sort:    []datastore.SortField{datastore.Desc("dayKey")},
	}, &grouped); err != nil {
		return nil, err
	}

	countsByDate := make(map[string]int64, len(grouped))
	for _, r := range grouped {
		if r.Date != "" {
			countsByDate[r.Date] += r.Count
		}
	}

	// Fold bounded legacy documents written without dayKey using UTC day derived from createdAt.
	var legacy []struct {
		CreatedAt int64 `store:"createdAt"`
	}
	if err := col.Find(ctx, datastore.And(
		matchFilter,
		datastore.Or(
			datastore.Exists("dayKey", false),
			datastore.Eq("dayKey", ""),
			datastore.Eq("dayKey", nil),
		),
		datastore.Gt("createdAt", int64(0)),
	), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Desc("createdAt")},
		Limit:      maxLegacyHistoryDateScan,
		Projection: []string{"createdAt"},
	}, &legacy); err != nil {
		return nil, err
	}
	for _, row := range legacy {
		if d := dayKeyUTC(row.CreatedAt); d != "" {
			countsByDate[d]++
		}
	}

	out := make([]api.HistoryDate, 0, len(countsByDate))
	for date, count := range countsByDate {
		out = append(out, api.HistoryDate{Date: date, Count: count})
	}
	slices.SortFunc(out, func(a, b api.HistoryDate) int {
		return strings.Compare(b.Date, a.Date)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *DanmakuStore) ListHistory(ctx context.Context, q api.HistoryQuery) ([]api.Item, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return nil, err
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	clauses := []datastore.Filter{
		datastore.Eq("videoUuid", v.VideoUUID),
		partFilterClause(q.PartID),
		datastore.Lt("createdAt", q.EndOfDayExclusiveMs),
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
				clauses = append(clauses, datastore.Nin("accountId", blocked))
			}
		}
		textMatch, _ = s.Blocking.TextFilter(ctx, q.ViewerAccountID)
	}
	limit := int64(q.Limit)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	var docs []danmakuDoc
	if err := st.Collection(DanmakuCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("timeSeconds"), datastore.Asc("createdAt")},
			Limit: limit,
		},
		&docs,
	); err != nil {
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

	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection(DanmakuCollection)
	clauses := []datastore.Filter{
		datastore.In("videoUuid", videoUUIDs),
	}
	if q.PartID > 0 {
		clauses = append(clauses, partFilterClause(q.PartID))
	}
	if q.Pool != "" {
		clauses = append(clauses, poolFilterClause(q.Pool))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Contains("text", kw, true))
	}
	filter := datastore.And(clauses...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	skip := int64(page-1) * int64(pageSize)
	var docs []danmakuDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return api.BatchActionReport{}, err
	}
	col := st.Collection(DanmakuCollection)
	var docs []danmakuDoc
	if err := col.Find(ctx, datastore.In("danmakuId", ids), datastore.FindOptions{}, &docs); err != nil {
		return api.BatchActionReport{}, err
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

	err = st.WithinTx(ctx, func(tx context.Context) error {
		switch in.Action {
		case api.BatchActionDelete:
			deleted, dErr := col.DeleteMany(tx, datastore.In("danmakuId", matchedIDs))
			if dErr != nil {
				return dErr
			}
			report.AffectedCount = deleted
			removedCol := st.Collection(RemovedDanmakuCollection)
			for _, doc := range docs {
				insErr := removedCol.InsertOne(tx, toRemovedDoc(doc, in.ActorAccountID, in.Now))
				if insErr != nil && !errors.Is(insErr, datastore.ErrDuplicateKey) {
					return insErr
				}
			}
		case api.BatchActionProtect:
			res, uErr := col.UpdateMany(
				tx,
				datastore.In("danmakuId", matchedIDs),
				datastore.NewMutation().Set("pool", api.PoolSubtitleProtected),
			)
			if uErr != nil {
				return uErr
			}
			report.AffectedCount = res.Modified
		case api.BatchActionUnprotect:
			res, uErr := col.UpdateMany(
				tx,
				datastore.And(
					datastore.In("danmakuId", matchedIDs),
					datastore.Eq("pool", api.PoolSubtitleProtected),
				),
				datastore.NewMutation().Set("pool", api.PoolStandard),
			)
			if uErr != nil {
				return uErr
			}
			report.AffectedCount = res.Modified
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

// hasAtLeastCount checks whether at least quota matching documents exist without scanning beyond row quota.
func hasAtLeastCount(ctx context.Context, col datastore.Collection, filter datastore.Filter, quota int) (bool, error) {
	if quota <= 0 {
		return true, nil
	}
	var probe []struct {
		DanmakuID string `store:"danmakuId"`
	}
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Skip:       int64(quota - 1),
		Limit:      1,
		Projection: []string{"danmakuId"},
	}, &probe); err != nil {
		return false, err
	}
	return len(probe) > 0, nil
}

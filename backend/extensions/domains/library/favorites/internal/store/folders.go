package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

const (
	collectionFavorites          = "favorites"
	collectionFavoriteItems      = "favorite-items"
	collectionFavoriteSubs       = "favorite-subscriptions"
	collectionFavoriteCollabs    = "favorite-collaborators"
	collectionFavoriteCollabLogs = "favorite-collab-logs"

	libraryConfigNamespace  = "library"
	defaultFavoriteMaxItems = 1000
	folderPreviewLimit      = 10
)

// Consumer-owned unnamed struct aliases (zero cross-domain Go imports).
type ResolvedVideo = domain.ResolvedVideo

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type VideoCard = domain.VideoCard

type VideoCards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

// WorkLookup structurally matches space.work-lookup@1.0.0 without cross-leaf imports.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// AssetReferences structurally matches assets.references@1.0.0 without cross-leaf imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type Privacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Dependencies struct {
	Videos     VideoResolver
	Cards      VideoCards
	Works      WorkLookup
	Accounts   AccountDirectory
	Privacy    Privacy
	Following  Following
	Blocking   BlockRelations
	References AssetReferences
	RuntimeCfg runtimecfg.Reader
	Random     io.Reader
}

type Store struct {
	store datastore.Store
	deps  Dependencies
}

func New(store datastore.Store, deps ...Dependencies) Store {
	var d Dependencies
	if len(deps) > 0 {
		d = deps[0]
	}
	return Store{store: store, deps: d}
}

type folderDoc struct {
	FavoriteID      int64  `store:"favoritesId"`
	OwnerAccountID  string `store:"ownerAccountId"`
	OwnerUID        int64  `store:"creator"`
	Title           string `store:"title"`
	Description     string `store:"description,omitempty"`
	Cover           string `store:"cover,omitempty"`
	Visibility      string `store:"visibility"`
	SubscriberCount int64  `store:"subscriberCount,omitempty"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
}

type favoriteItemDoc struct {
	FavoriteID       int64   `store:"favoriteId"`
	TargetType       string  `store:"targetType,omitempty"`
	TargetRef        string  `store:"targetRef,omitempty"`
	VideoUUID        string  `store:"videoUuid"`
	VideoID          int64   `store:"videoId,omitempty"`
	Title            string  `store:"title,omitempty"`
	Cover            string  `store:"cover,omitempty"`
	Duration         float64 `store:"duration,omitempty"`
	AuthorAccountID  string  `store:"authorAccountId,omitempty"`
	AuthorUID        int64   `store:"authorUid,omitempty"`
	Note             string  `store:"note,omitempty"`
	SortWeight       int64   `store:"sortWeight,omitempty"`
	AddedByAccountID string  `store:"addedByAccountId,omitempty"`
	AddedAt          int64   `store:"addedAt"`
	UpdatedAt        int64   `store:"updatedAt,omitempty"`
}

type libraryRuntimePolicy struct {
	FavoriteMaxItems int
}

func (s Store) maxItemsPerFolder(ctx context.Context) int {
	cfg, _, err := runtimecfg.Load(ctx, s.deps.RuntimeCfg, libraryConfigNamespace, libraryRuntimePolicy{
		FavoriteMaxItems: defaultFavoriteMaxItems,
	})
	if err != nil || cfg.FavoriteMaxItems < 1 {
		return defaultFavoriteMaxItems
	}
	return cfg.FavoriteMaxItems
}

func itemSlotKey(targetType, targetRef string) string {
	if targetType == "" || targetType == api.TargetVideo {
		return targetRef
	}
	return targetType + ":" + targetRef
}

func normalizeItemDoc(d favoriteItemDoc) favoriteItemDoc {
	if d.TargetType == "" {
		d.TargetType = api.TargetVideo
	}
	if d.TargetRef == "" && d.TargetType == api.TargetVideo {
		d.TargetRef = d.VideoUUID
	}
	if d.UpdatedAt == 0 {
		d.UpdatedAt = d.AddedAt
	}
	return d
}

func toAPIFavoriteItem(d favoriteItemDoc) api.FavoriteItem {
	d = normalizeItemDoc(d)
	return api.FavoriteItem{
		FavoriteID:       d.FavoriteID,
		TargetType:       d.TargetType,
		TargetRef:        d.TargetRef,
		VideoID:          d.VideoID,
		Title:            d.Title,
		Cover:            d.Cover,
		Duration:         d.Duration,
		AuthorAccountID:  d.AuthorAccountID,
		AuthorUID:        d.AuthorUID,
		Note:             d.Note,
		SortWeight:       d.SortWeight,
		AddedByAccountID: d.AddedByAccountID,
		AddedAt:          d.AddedAt,
		UpdatedAt:        d.UpdatedAt,
		Available:        true,
	}
}

func folderEntityID(favoriteID int64) string {
	return "favorite/" + strconv.FormatInt(favoriteID, 10)
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s Store) detachTx(ctx context.Context) context.Context {
	if s.store != nil {
		return s.store.DetachTx(ctx)
	}
	return ctx
}

func (s Store) syncCoverAsset(ctx context.Context, ownerAccountID string, favoriteID int64, oldCover, newCover string) error {
	if s.deps.References == nil || oldCover == newCover {
		return nil
	}
	extCtx := s.detachTx(ctx)
	entity := folderEntityID(favoriteID)
	if newCover != "" {
		return mapAssetRefError(s.deps.References.Attach(extCtx, ownerAccountID, api.PurposeFavoriteCover, entity, "cover", newCover))
	}
	return mapAssetRefError(s.deps.References.Detach(extCtx, ownerAccountID, api.PurposeFavoriteCover, entity, "cover"))
}

func (s Store) newLogID(nowMillis int64) string {
	id, err := entropy.UUIDv7At(entropy.Reader(s.deps.Random), time.UnixMilli(nowMillis))
	if err != nil {
		return strconv.FormatInt(nowMillis, 36)
	}
	return id
}

func toAPIFolder(d folderDoc) api.Folder {
	vis := d.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	return api.Folder{
		FavoriteID:      d.FavoriteID,
		OwnerAccountID:  d.OwnerAccountID,
		OwnerUID:        d.OwnerUID,
		Title:           d.Title,
		Description:     d.Description,
		Cover:           d.Cover,
		Visibility:      vis,
		SubscriberCount: d.SubscriberCount,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s Store) ds() (datastore.Store, error) {
	if s.store == nil {
		return nil, errors.New("favorites datastore unavailable")
	}
	return s.store, nil
}

func (s Store) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.store != nil {
		return s.store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s Store) checkViewerAccess(ctx context.Context, targetAccountID string, targetUID int64, viewerAccountID string) error {
	if viewerAccountID == targetAccountID {
		return nil
	}
	extCtx := s.detachTx(ctx)
	if s.deps.Blocking != nil && viewerAccountID != "" {
		blocked, byOther, _, err := s.deps.Blocking.BlockRelations(extCtx, viewerAccountID, targetAccountID, targetUID)
		if err != nil {
			return err
		}
		if blocked || byOther {
			return api.ErrPrivacyRestricted
		}
	}
	if s.deps.Privacy == nil {
		return nil
	}
	entries, err := s.deps.Privacy.RelationshipPrivacy(extCtx, targetAccountID)
	if err != nil {
		var absent interface{ PrivacySettingsAbsent() bool }
		if errors.As(err, &absent) && absent.PrivacySettingsAbsent() {
			return nil
		}
		return err
	}
	vis := "public"
	for _, e := range entries {
		if e.Key == "favorites" && e.Visibility != "" {
			vis = e.Visibility
			break
		}
	}
	switch vis {
	case "public", "":
		return nil
	case "private":
		return api.ErrPrivacyRestricted
	case "followers":
		if viewerAccountID == "" || s.deps.Following == nil {
			return api.ErrPrivacyRestricted
		}
		ok, err := s.deps.Following.IsFollowing(extCtx, viewerAccountID, targetAccountID)
		if err != nil {
			return err
		}
		if !ok {
			return api.ErrPrivacyRestricted
		}
		return nil
	default:
		return nil
	}
}

func (s Store) Create(ctx context.Context, in api.CreateFolderInput) (api.Folder, error) {
	var saved folderDoc
	err := s.withTx(ctx, func(tx context.Context) error {
		ds, err := s.ds()
		if err != nil {
			return err
		}
		id, err := next(tx, ds)
		if err != nil {
			return err
		}
		saved = folderDoc{
			FavoriteID:     id,
			OwnerAccountID: in.OwnerAccountID,
			OwnerUID:       in.OwnerUID,
			Title:          in.Title,
			Description:    in.Description,
			Cover:          in.Cover,
			Visibility:     in.Visibility,
			CreatedAt:      in.Now,
			UpdatedAt:      in.Now,
		}
		if err := ds.Collection(collectionFavorites).InsertOne(tx, saved); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return api.Folder{}, err
	}
	if err := s.syncCoverAsset(ctx, in.OwnerAccountID, saved.FavoriteID, "", in.Cover); err != nil {
		if ds, dsErr := s.ds(); dsErr == nil {
			_, _ = ds.Collection(collectionFavorites).DeleteOne(context.WithoutCancel(ctx), datastore.Eq("favoritesId", saved.FavoriteID))
		}
		return api.Folder{}, err
	}
	return toAPIFolder(saved), nil
}

func (s Store) listFolders(ctx context.Context, filter datastore.Filter, page, pageSize int, sortBy, sortOrder string) ([]api.Folder, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	col := ds.Collection(collectionFavorites)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Folder{}, 0, nil
	}
	desc := sortOrder != "asc"
	sortField := "createdAt"
	switch sortBy {
	case "updatedAt":
		sortField = "updatedAt"
	case "favoriteId":
		sortField = "favoritesId"
	}
	sortSpec := []datastore.SortField{
		{Field: sortField, Desc: desc},
		{Field: "favoritesId", Desc: desc},
	}
	skip := int64((page - 1) * pageSize)
	var docs []folderDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Folder, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIFolder(d))
	}
	return out, total, nil
}

func (s Store) ListByOwner(ctx context.Context, q api.ListQuery) ([]api.Folder, int64, error) {
	return s.listFolders(ctx, datastore.Eq("ownerAccountId", q.OwnerAccountID), q.Page, q.PageSize, q.SortBy, q.SortOrder)
}

func (s Store) ListPublicByUID(ctx context.Context, q api.PublicListQuery) ([]api.Folder, int64, error) {
	if s.deps.Accounts == nil {
		return nil, 0, errors.New("account directory unavailable")
	}
	target, found, err := s.deps.Accounts.ByUID(ctx, q.TargetUID)
	if err != nil {
		return nil, 0, err
	}
	if !found || target.AccountID == "" {
		return nil, 0, api.ErrTargetNotFound
	}
	if err := s.checkViewerAccess(ctx, target.AccountID, target.UID, q.ViewerAccountID); err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("ownerAccountId", target.AccountID)
	if q.ViewerAccountID != target.AccountID {
		filter = datastore.And(filter, datastore.In("visibility", []string{api.VisibilityPublic, ""}))
	}
	return s.listFolders(ctx, filter, q.Page, q.PageSize, q.SortBy, q.SortOrder)
}

func (s Store) Update(ctx context.Context, in api.UpdateFolderInput) (api.Folder, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Folder{}, err
	}
	var (
		existing folderDoc
		updated  folderDoc
		newCover string
	)
	err = s.withTx(ctx, func(tx context.Context) error {
		col := ds.Collection(collectionFavorites)
		err := col.FindOne(tx, datastore.Eq("favoritesId", in.FavoriteID), datastore.FindOneOptions{}, &existing)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if existing.OwnerAccountID != in.OwnerAccountID {
			return api.ErrForbidden
		}
		mut := datastore.NewMutation().Set("updatedAt", in.Now)
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Description != nil {
			mut = mut.Set("description", *in.Description)
		}
		newCover = existing.Cover
		if in.Cover != nil {
			mut = mut.Set("cover", *in.Cover)
			newCover = *in.Cover
		}
		if in.Visibility != nil {
			mut = mut.Set("visibility", *in.Visibility)
		}
		err = col.FindOneAndUpdate(
			tx,
			datastore.And(datastore.Eq("favoritesId", in.FavoriteID), datastore.Eq("ownerAccountId", in.OwnerAccountID)),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return err
	})
	if err != nil {
		return api.Folder{}, err
	}
	if err := s.syncCoverAsset(ctx, existing.OwnerAccountID, existing.FavoriteID, existing.Cover, newCover); err != nil {
		_, _ = ds.Collection(collectionFavorites).UpdateOne(
			context.WithoutCancel(ctx),
			datastore.And(datastore.Eq("favoritesId", existing.FavoriteID), datastore.Eq("ownerAccountId", existing.OwnerAccountID)),
			datastore.NewMutation().Set("cover", existing.Cover),
			false,
		)
		return api.Folder{}, err
	}
	return toAPIFolder(updated), nil
}

func (s Store) Delete(ctx context.Context, ownerAccountID string, favoriteID int64) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	col := ds.Collection(collectionFavorites)
	var existing folderDoc
	err = col.FindOne(ctx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.OwnerAccountID != ownerAccountID {
		return api.ErrForbidden
	}
	if err := s.withTx(ctx, func(tx context.Context) error {
		deleted, err := col.DeleteOne(tx, datastore.And(datastore.Eq("favoritesId", favoriteID), datastore.Eq("ownerAccountId", ownerAccountID)))
		if err != nil {
			return err
		}
		if deleted == 0 {
			return api.ErrNotFound
		}
		if _, err := ds.Collection(collectionFavoriteItems).DeleteMany(tx, datastore.Eq("favoriteId", favoriteID)); err != nil {
			return err
		}
		if _, err := ds.Collection(collectionFavoriteSubs).DeleteMany(tx, datastore.Eq("favoriteId", favoriteID)); err != nil {
			return err
		}
		if _, err := ds.Collection(collectionFavoriteCollabs).DeleteMany(tx, datastore.Eq("favoriteId", favoriteID)); err != nil {
			return err
		}
		if _, err := ds.Collection(collectionFavoriteCollabLogs).DeleteMany(tx, datastore.Eq("favoriteId", favoriteID)); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if existing.Cover != "" {
		return s.syncCoverAsset(ctx, existing.OwnerAccountID, existing.FavoriteID, existing.Cover, "")
	}
	return nil
}

func (s Store) AddVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) (api.FavoriteVideo, error) {
	if s.deps.Videos == nil {
		return api.FavoriteVideo{}, errors.New("video resolver unavailable")
	}
	item, err := s.AddItem(ctx, api.UpsertItemInput{
		ActorAccountID: ownerAccountID,
		FavoriteID:     favoriteID,
		TargetType:     api.TargetVideo,
		TargetRef:      videoRef,
		Now:            now,
	})
	if err != nil {
		return api.FavoriteVideo{}, err
	}
	return api.FavoriteVideo{
		FavoriteID:      item.FavoriteID,
		VideoUUID:       item.TargetRef,
		VideoID:         item.VideoID,
		Title:           item.Title,
		Cover:           item.Cover,
		Duration:        item.Duration,
		AuthorAccountID: item.AuthorAccountID,
		AuthorUID:       item.AuthorUID,
		AddedAt:         item.AddedAt,
	}, nil
}

// AddVideoToDefault idempotently adds a published video to the user's earliest
// favorite folder, creating a default public folder when the user has none yet.
func (s Store) AddVideoToDefault(ctx context.Context, ownerAccountID string, ownerUID int64, videoRef string, now int64) (favoriteID int64, added bool, err error) {
	if s.deps.Videos == nil {
		return 0, false, errors.New("video resolver unavailable")
	}
	ds, err := s.ds()
	if err != nil {
		return 0, false, err
	}
	v, found, err := s.deps.Videos.Resolve(ctx, videoRef)
	if err != nil {
		return 0, false, err
	}
	if !found || !v.Published {
		return 0, false, api.ErrVideoNotFound
	}
	var folder folderDoc
	findErr := ds.Collection(collectionFavorites).FindOne(
		ctx,
		datastore.Eq("ownerAccountId", ownerAccountID),
		datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("favoritesId")}},
		&folder,
	)
	switch {
	case findErr == nil:
		favoriteID = folder.FavoriteID
	case errors.Is(findErr, datastore.ErrNotFound):
		created, cErr := s.Create(ctx, api.CreateFolderInput{
			OwnerAccountID: ownerAccountID,
			OwnerUID:       ownerUID,
			Title:          "Default",
			Visibility:     api.VisibilityPublic,
			Now:            now,
		})
		if cErr != nil {
			return 0, false, cErr
		}
		favoriteID = created.FavoriteID
	default:
		return 0, false, findErr
	}
	res, err := ds.Collection(collectionFavoriteItems).UpdateOne(
		ctx,
		datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("videoUuid", v.VideoUUID)),
		datastore.NewMutation().
			SetOnInsert("favoriteId", favoriteID).
			SetOnInsert("targetType", api.TargetVideo).
			SetOnInsert("targetRef", v.VideoUUID).
			SetOnInsert("videoUuid", v.VideoUUID).
			SetOnInsert("videoId", v.VideoID).
			SetOnInsert("authorAccountId", v.AuthorAccountID).
			SetOnInsert("authorUid", v.AuthorUID).
			SetOnInsert("addedByAccountId", ownerAccountID).
			SetOnInsert("addedAt", now).
			SetOnInsert("updatedAt", now),
		true,
	)
	if err != nil && !errors.Is(err, datastore.ErrDuplicateKey) {
		return 0, false, err
	}
	if res.Upserted > 0 {
		added = true
		// Best-effort folder mtime update after item insertion succeeds.
		_, _ = ds.Collection(collectionFavorites).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("favoritesId", favoriteID), datastore.Eq("ownerAccountId", ownerAccountID)),
			datastore.NewMutation().Set("updatedAt", now),
			false,
		)
	}
	return favoriteID, added, nil
}

// AddItemToDefault idempotently adds a polymorphic work (article, post, moment,
// illustration, answer, podcast, or video) to the user's earliest favorite folder,
// creating a default public folder when the user has none yet.
func (s Store) AddItemToDefault(ctx context.Context, ownerAccountID string, ownerUID int64, targetType, targetRef string, now int64) (favoriteID int64, added bool, err error) {
	tt := strings.ToLower(strings.TrimSpace(targetType))
	if tt == "" || tt == api.TargetVideo {
		return s.AddVideoToDefault(ctx, ownerAccountID, ownerUID, targetRef, now)
	}
	if !api.ValidTargetType(tt) || strings.TrimSpace(targetRef) == "" {
		return 0, false, api.ErrItemNotFound
	}
	ds, err := s.ds()
	if err != nil {
		return 0, false, err
	}
	canonicalRef, videoID, title, _, cover, duration, authorAccountID, authorUID, err := s.resolveTargetMetadata(
		ctx, ownerAccountID, tt, strings.TrimSpace(targetRef), nil,
	)
	if err != nil {
		return 0, false, err
	}
	var folder folderDoc
	findErr := ds.Collection(collectionFavorites).FindOne(
		ctx,
		datastore.Eq("ownerAccountId", ownerAccountID),
		datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("favoritesId")}},
		&folder,
	)
	switch {
	case findErr == nil:
		favoriteID = folder.FavoriteID
	case errors.Is(findErr, datastore.ErrNotFound):
		created, cErr := s.Create(ctx, api.CreateFolderInput{
			OwnerAccountID: ownerAccountID,
			OwnerUID:       ownerUID,
			Title:          "Default",
			Visibility:     api.VisibilityPublic,
			Now:            now,
		})
		if cErr != nil {
			return 0, false, cErr
		}
		favoriteID = created.FavoriteID
	default:
		return 0, false, findErr
	}
	slotKey := itemSlotKey(tt, canonicalRef)
	mut := datastore.NewMutation().
		SetOnInsert("favoriteId", favoriteID).
		SetOnInsert("targetType", tt).
		SetOnInsert("targetRef", canonicalRef).
		SetOnInsert("videoUuid", slotKey).
		SetOnInsert("addedByAccountId", ownerAccountID).
		SetOnInsert("addedAt", now).
		SetOnInsert("updatedAt", now)
	if videoID > 0 {
		mut = mut.SetOnInsert("videoId", videoID)
	}
	if title != "" {
		mut = mut.SetOnInsert("title", title)
	}
	if cover != "" {
		mut = mut.SetOnInsert("cover", cover)
	}
	if duration > 0 {
		mut = mut.SetOnInsert("duration", duration)
	}
	if authorAccountID != "" {
		mut = mut.SetOnInsert("authorAccountId", authorAccountID)
	}
	if authorUID > 0 {
		mut = mut.SetOnInsert("authorUid", authorUID)
	}
	res, err := ds.Collection(collectionFavoriteItems).UpdateOne(
		ctx,
		datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("videoUuid", slotKey)),
		mut,
		true,
	)
	if err != nil && !errors.Is(err, datastore.ErrDuplicateKey) {
		return 0, false, err
	}
	if res.Upserted > 0 {
		added = true
		_, _ = ds.Collection(collectionFavorites).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("favoritesId", favoriteID), datastore.Eq("ownerAccountId", ownerAccountID)),
			datastore.NewMutation().Set("updatedAt", now),
			false,
		)
	}
	return favoriteID, added, nil
}

func (s Store) RemoveVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) error {
	return s.RemoveItem(ctx, ownerAccountID, 0, favoriteID, api.TargetVideo, videoRef, now)
}

func (s Store) ListVideos(ctx context.Context, viewerAccountID string, favoriteID int64, page, pageSize int) ([]api.FavoriteVideo, int64, error) {
	items, total, err := s.ListItems(ctx, api.ListItemsQuery{
		ViewerAccountID: viewerAccountID,
		FavoriteID:      favoriteID,
		TargetType:      api.TargetVideo,
		Sort:            api.SortAddedDesc,
		Page:            page,
		PageSize:        pageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.FavoriteVideo, 0, len(items))
	for _, it := range items {
		out = append(out, api.FavoriteVideo{
			FavoriteID:      it.FavoriteID,
			VideoUUID:       it.TargetRef,
			VideoID:         it.VideoID,
			Title:           it.Title,
			Cover:           it.Cover,
			Duration:        it.Duration,
			AuthorAccountID: it.AuthorAccountID,
			AuthorUID:       it.AuthorUID,
			AddedAt:         it.AddedAt,
		})
	}
	return out, total, nil
}

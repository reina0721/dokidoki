package api

import (
	"context"
	"errors"
)

const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"

	TargetVideo        = "video"
	TargetMoment       = "moment"
	TargetIllustration = "illustration"
	TargetArticle      = "article"
	TargetPost         = "post"
	TargetAnswer       = "answer"
	TargetPodcast      = "podcast"

	RoleOwner  = "owner"
	RoleEditor = "editor"
	RoleViewer = "viewer"

	SortCustom    = "custom"
	SortAddedDesc = "added_desc"
	SortAddedAsc  = "added_asc"

	TransferModeMove = "move"
	TransferModeCopy = "copy"

	PurposeFavoriteCover = "favorite-cover"

	ActionAddItem            = "add_item"
	ActionRemoveItem         = "remove_item"
	ActionReorder            = "reorder"
	ActionTransferIn         = "transfer_in"
	ActionTransferOut        = "transfer_out"
	ActionAddCollaborator    = "add_collaborator"
	ActionRemoveCollaborator = "remove_collaborator"
)

func ValidTargetType(t string) bool {
	switch t {
	case TargetVideo, TargetMoment, TargetIllustration, TargetArticle, TargetPost, TargetAnswer, TargetPodcast:
		return true
	default:
		return false
	}
}

func ValidCollaboratorRole(role string) bool {
	return role == RoleEditor || role == RoleViewer
}

func ValidItemSort(sort string) bool {
	return sort == "" || sort == SortCustom || sort == SortAddedDesc || sort == SortAddedAsc
}

var (
	ErrNotFound               = errors.New("favorite folder not found")
	ErrForbidden              = errors.New("favorite folder forbidden")
	ErrVideoNotFound          = errors.New("video not found")
	ErrItemNotFound           = errors.New("favorite item not found")
	ErrTargetNotFound         = errors.New("target user not found")
	ErrPrivacyRestricted      = errors.New("favorite folders are private")
	ErrFolderFull             = errors.New("favorite folder item limit reached")
	ErrAssetOwnershipMismatch = errors.New("asset ownership mismatch")
	ErrInvalidTransfer        = errors.New("invalid favorite batch transfer")
	ErrSelfOperation          = errors.New("cannot perform this action on own folder or account")
)

type Folder struct {
	FavoriteID      int64
	OwnerAccountID  string
	OwnerUID        int64
	Title           string
	Description     string
	Cover           string
	Visibility      string
	SubscriberCount int64
	CreatedAt       int64
	UpdatedAt       int64
}

type FavoriteVideo struct {
	FavoriteID      int64
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
	AddedAt         int64
}

type FavoriteItem struct {
	FavoriteID       int64
	TargetType       string
	TargetRef        string
	VideoID          int64
	Title            string
	Summary          string
	Cover            string
	Duration         float64
	AuthorAccountID  string
	AuthorUID        int64
	Note             string
	SortWeight       int64
	AddedByAccountID string
	AddedAt          int64
	UpdatedAt        int64
	Available        bool
}

type FolderDetail struct {
	Folder       Folder
	ItemCount    int64
	ViewerRole   string
	Subscribed   bool
	ItemsPreview []FavoriteItem
}

type FolderSubscription struct {
	Folder       Folder
	SubscribedAt int64
}

type Collaborator struct {
	FavoriteID            int64
	CollaboratorAccountID string
	CollaboratorUID       int64
	Role                  string
	AddedByAccountID      string
	CreatedAt             int64
	UpdatedAt             int64
}

type ActivityLog struct {
	LogID          string
	FavoriteID     int64
	ActorAccountID string
	ActorUID       int64
	Action         string
	TargetType     string
	TargetRef      string
	TargetUID      int64
	Detail         string
	CreatedAt      int64
}

type CreateFolderInput struct {
	OwnerAccountID string
	OwnerUID       int64
	Title          string
	Description    string
	Cover          string
	Visibility     string
	Now            int64
}

type UpdateFolderInput struct {
	FavoriteID     int64
	OwnerAccountID string
	Title          *string
	Description    *string
	Cover          *string
	Visibility     *string
	Now            int64
}

type ListQuery struct {
	OwnerAccountID string
	Page           int
	PageSize       int
	SortBy         string
	SortOrder      string
}

type PublicListQuery struct {
	TargetUID       int64
	ViewerAccountID string
	Page            int
	PageSize        int
	SortBy          string
	SortOrder       string
}

type UpsertItemInput struct {
	ActorAccountID string
	ActorUID       int64
	FavoriteID     int64
	TargetType     string
	TargetRef      string
	Title          *string
	Note           *string
	SortWeight     *int64
	Now            int64
}

type ListItemsQuery struct {
	ViewerAccountID string
	FavoriteID      int64
	TargetType      string
	Query           string
	Sort            string
	Page            int
	PageSize        int
}

type ReorderItemInput struct {
	TargetType string
	TargetRef  string
	SortWeight int64
}

type TransferItemRef struct {
	TargetType string
	TargetRef  string
}

type BatchTransferInput struct {
	ActorAccountID   string
	ActorUID         int64
	Mode             string
	SourceFavoriteID int64
	TargetFavoriteID int64
	Items            []TransferItemRef
	Now              int64
}

type BatchTransferSummary struct {
	Mode             string
	SourceFavoriteID int64
	TargetFavoriteID int64
	TransferredCount int
	SkippedCount     int
}

type Repository interface {
	Create(ctx context.Context, in CreateFolderInput) (Folder, error)
	ListByOwner(ctx context.Context, q ListQuery) ([]Folder, int64, error)
	ListPublicByUID(ctx context.Context, q PublicListQuery) ([]Folder, int64, error)
	Update(ctx context.Context, in UpdateFolderInput) (Folder, error)
	Delete(ctx context.Context, ownerAccountID string, favoriteID int64) error
	AddVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) (FavoriteVideo, error)
	RemoveVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) error
	ListVideos(ctx context.Context, viewerAccountID string, favoriteID int64, page, pageSize int) ([]FavoriteVideo, int64, error)

	// Polymorphic items, sorting, search, and atomic cross-folder transfers.
	AddItem(ctx context.Context, in UpsertItemInput) (FavoriteItem, error)
	RemoveItem(ctx context.Context, actorAccountID string, actorUID, favoriteID int64, targetType, targetRef string, now int64) error
	ListItems(ctx context.Context, q ListItemsQuery) ([]FavoriteItem, int64, error)
	ReorderItems(ctx context.Context, actorAccountID string, actorUID, favoriteID int64, items []ReorderItemInput, now int64) (int, error)
	BatchTransfer(ctx context.Context, in BatchTransferInput) (BatchTransferSummary, error)

	// Public playlist access, subscriptions, collaborators, and activity logs.
	GetFolderDetail(ctx context.Context, viewerAccountID string, favoriteID int64) (FolderDetail, error)
	Subscribe(ctx context.Context, subscriberAccountID string, subscriberUID, favoriteID, now int64) (Folder, bool, error)
	Unsubscribe(ctx context.Context, subscriberAccountID string, favoriteID int64) error
	ListSubscriptions(ctx context.Context, subscriberAccountID string, page, pageSize int) ([]FolderSubscription, int64, error)
	ListCollaborators(ctx context.Context, viewerAccountID string, favoriteID int64) ([]Collaborator, error)
	UpsertCollaborator(ctx context.Context, ownerAccountID string, ownerUID, favoriteID, targetUID int64, role string, now int64) (Collaborator, error)
	RemoveCollaborator(ctx context.Context, actorAccountID string, actorUID, favoriteID, targetUID int64, now int64) error
	ListActivityLogs(ctx context.Context, viewerAccountID string, favoriteID int64, page, pageSize int) ([]ActivityLog, int64, error)
}

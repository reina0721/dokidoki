package api

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	KindCollection = "collection"
	KindSeries     = "series"

	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
)

var (
	ErrNotFound     = errors.New("video collection not found")
	ErrForbidden    = errors.New("video collection operation forbidden")
	ErrInvalidInput = errors.New("invalid video collection input")
)

type Episode struct {
	VideoUUID     string
	EpisodeNumber int
	SortOrder     int
	CustomTitle   string
}

type Season struct {
	SeasonNumber int
	Title        string
	Episodes     []Episode
}

type Collection struct {
	CollectionID    string
	OwnerAccountID  string
	OwnerUID        int64
	Kind            string // "collection" | "series"
	Title           string
	Description     string
	Cover           string
	Visibility      string // "public" | "private"
	Seasons         []Season
	SubscriberCount int64
	CreatedAt       int64
	UpdatedAt       int64
}

type CreateInput struct {
	OwnerAccountID string
	OwnerUID       int64
	Kind           string
	Title          string
	Description    string
	Cover          string
	Visibility     string
	Seasons        []Season
	Now            int64
}

type UpdateInput struct {
	CollectionID   string
	ActorAccountID string
	Kind           *string
	Title          *string
	Description    *string
	Cover          *string
	Visibility     *string
	Now            int64
}

type SubscriptionEntry struct {
	Collection   Collection
	SubscribedAt int64
}

type SubscriptionResult struct {
	CollectionID    string
	Subscribed      bool
	SubscriberCount int64
}

type Store interface {
	Create(ctx context.Context, in CreateInput) (Collection, error)
	GetByID(ctx context.Context, collectionID string) (Collection, error)
	Update(ctx context.Context, in UpdateInput) (Collection, error)
	Delete(ctx context.Context, collectionID, actorAccountID string, now int64) error
	ReplaceSeasons(ctx context.Context, collectionID, actorAccountID string, seasons []Season, now int64) (Collection, error)
	Subscribe(ctx context.Context, collectionID, accountID string, now int64) (SubscriptionResult, error)
	Unsubscribe(ctx context.Context, collectionID, accountID string) (SubscriptionResult, error)
	IsSubscribed(ctx context.Context, collectionID, accountID string) (bool, error)
	ListSubscriptions(ctx context.Context, accountID string, page, pageSize int) ([]SubscriptionEntry, int64, error)
	ListByOwnerUID(ctx context.Context, ownerUID int64, includePrivate bool, page, pageSize int) ([]Collection, int64, error)
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error)
	ExportAccountData(ctx context.Context, accountID string) ([]byte, error)
}

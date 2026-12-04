package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type FollowingAuthors interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}

type GroupAuthors interface {
	GroupAuthors(ctx context.Context, owner, group string) ([]string, error)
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

type Handlers struct {
	Following FollowingAuthors
	Groups    GroupAuthors
	Videos    AuthorVideos
	Profiles  ProfileCards
	Guard     Guard
	Responder transport.Responder
}

func (h Handlers) Register(routes transport.Routes) error {
	rt := transport.Route{
		ID:             "GET /api/v1/feed",
		Method:         http.MethodGet,
		Path:           "/api/v1/feed",
		OperationOwner: "feed",
		OperationName:  "GET /api/v1/feed",
		Handle:         h.Guard.RequireSession(h.getFeed),
	}
	return routes.AddRoute(rt)
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) getFeed(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_pagination", errs...)
		return
	}
	groupID := strings.TrimSpace(r.URL.Query().Get("groupId"))
	var (
		authors []string
		err     error
	)
	if groupID != "" {
		if h.Groups == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		authors, err = h.Groups.GroupAuthors(r.Context(), p.AccountID, groupID)
		if err != nil {
			var nf interface{ NotFound() bool }
			if errors.As(err, &nf) && nf.NotFound() {
				h.writeErr(w, r, http.StatusNotFound, "feed.group_not_found")
				return
			}
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
	} else {
		if h.Following == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		authors, err = h.Following.FollowingAuthors(r.Context(), p.AccountID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
	}
	if len(authors) == 0 {
		h.Responder.OK(w, r, []FeedVideoData{}, &transport.Meta{
			Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: 0, HasMore: false},
		})
		return
	}
	if h.Videos == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	items, total, err := h.Videos.PageByAuthors(r.Context(), authors, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	var authorIDs []string
	for _, it := range items {
		if it.AuthorAccountID != "" {
			authorIDs = append(authorIDs, it.AuthorAccountID)
		}
	}
	var profiles map[string]ProfileCard
	if h.Profiles != nil && len(authorIDs) > 0 {
		if cards, pErr := h.Profiles.BatchByAccountIDs(r.Context(), authorIDs); pErr == nil {
			profiles = cards
		}
	}
	out := make([]FeedVideoData, 0, len(items))
	for _, it := range items {
		card := FeedVideoData{
			VideoUUID:    it.VideoUUID,
			VideoID:      it.VideoID,
			Title:        it.Title,
			Cover:        it.Cover,
			Description:  it.Description,
			Duration:     it.Duration,
			WatchedCount: it.WatchedCount,
			UploaderUID:  it.AuthorUID,
			UploadedAt:   formatMillis(it.UploadedAt),
			UpdatedAt:    formatMillis(it.EditedAt),
		}
		if prof, ok := profiles[it.AuthorAccountID]; ok {
			card.UploaderUsername = prof.Username
			card.UploaderNickname = prof.Nickname
			card.UploaderAvatar = prof.Avatar
			if card.UploaderUID == 0 {
				card.UploaderUID = prof.UID
			}
		}
		out = append(out, card)
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

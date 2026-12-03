package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
)

type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
}
type Cookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	DecimalPrefix(string) (int64, bool)
}
type ListWriter interface {
	WriteList(http.ResponseWriter, *http.Request, func() any, any)
}
type Handlers struct {
	Lists   ListWriter
	Service history.Service
	Cookies Cookies
	JSON    JSON
}

func (h Handlers) register(out transport.Routes, method, path string, handler http.HandlerFunc) error {
	id := method + " " + path
	return out.AddRoute(transport.Route{ID: id, Method: method, Path: path, OperationOwner: "history", OperationName: id, Handle: handler})
}
func (h Handlers) Register(out transport.Routes) error {
	if err := h.RegisterMerge(out); err != nil {
		return err
	}
	return h.RegisterFilter(out)
}
func (h Handlers) RegisterMerge(out transport.Routes) error {
	return h.register(out, http.MethodPost, "/history/merge", h.Merge)
}
func (h Handlers) RegisterFilter(out transport.Routes) error {
	return h.register(out, http.MethodGet, "/history/filter", h.Filter)
}
func (h Handlers) Merge(w http.ResponseWriter, r *http.Request) {
	var in entry
	if !h.JSON.Read(w, r, &in) {
		return
	}
	c := h.Cookies.Read(r)
	h.JSON.Write(w, renderMerge(h.Service.Merge(r.Context(), c.UUID, c.Token, history.HistoryEntry(in))))
}

type entry struct {
	UUID     string  `json:"uuid"`
	Category string  `json:"category"`
	ID       string  `json:"id"`
	Anchor   *string `json:"anchor"`
}

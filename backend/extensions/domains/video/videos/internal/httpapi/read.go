package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"net/http"
)

type ReadHandlers struct {
	Service read.Service
	Cookies VideoCookies
	JSON    VideoCodec
}

func (h ReadHandlers) Register(out transport.Routes) error {
	for _, r := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"GET", "/video/home", h.home}, {"GET", "/video/exists", h.exists}, {"GET", "/video", h.detail}, {"GET", "/video/user", h.byAuthor},
		{"GET", "/video/search", h.search}, {"POST", "/video/search/tag", h.tags},
	} {
		if err := videoRoute(out, "video-read", r.method, r.path, r.handle); err != nil {
			return err
		}
	}
	return nil
}
func (h ReadHandlers) home(w http.ResponseWriter, r *http.Request) {
	c := h.Cookies.Read(r)
	writePage(r.Context(), w, h.JSON, h.Service.Home(r.Context(), read.Viewer{UID: parsedID(h.Cookies, c.UID), BootstrapHint: c.BootstrapHint}))
}
func (h ReadHandlers) exists(w http.ResponseWriter, r *http.Request) {
	writeExistence(r.Context(), w, h.JSON, h.Service.Exists(r.Context(), parsedID(h.Cookies, r.URL.Query().Get("videoId"))))
}
func (h ReadHandlers) detail(w http.ResponseWriter, r *http.Request) {
	c := h.Cookies.Read(r)
	writeDetail(r.Context(), w, h.JSON, h.Service.Detail(r.Context(), parsedID(h.Cookies, r.URL.Query().Get("videoId")), c.UUID, c.Token))
}
func (h ReadHandlers) byAuthor(w http.ResponseWriter, r *http.Request) {
	c := h.Cookies.Read(r)
	writePage(r.Context(), w, h.JSON, h.Service.ByAuthor(r.Context(), parsedID(h.Cookies, r.URL.Query().Get("uid")), c.UUID, c.Token))
}

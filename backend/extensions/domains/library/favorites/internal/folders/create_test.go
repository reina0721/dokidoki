package folders

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"strings"
	"testing"
)

type auth bool

func (a auth) ValidSession(context.Context, Subject, string) (bool, error) { return bool(a), nil }

type capture struct {
	doc *api.NewFolder
	err error
}

func (c *capture) Save(_ context.Context, doc api.NewFolder) (*api.Folder, error) {
	c.doc = &doc
	return &api.Folder{}, c.err
}
func (c *capture) Folders(context.Context, int64) ([]api.Folder, error) { return nil, c.err }
func TestCreateFieldValidationAndDefaults(t *testing.T) {
	c := &capture{}
	s := Service{Accounts: auth(true), Store: c}
	for _, fields := range []map[string]any{{"favoritesTitle": "x", "favoritesBio": 17}, {"favoritesTitle": "x", "favoritesCover": false}, {"favoritesTitle": "x", "favoritesVisibility": "1"}} {
		r := s.CreateFolder(t.Context(), 5, "t", fields)
		if r.Outcome != FieldInvalid || r.Folder != nil || c.doc != nil {
			t.Fatal(r, c.doc)
		}
	}
	r := s.CreateFolder(t.Context(), 5, "t", map[string]any{"favoritesTitle": strings.Repeat("🌟", 99) + "x", "favoritesBio": nil})
	if r.Outcome != Created || c.doc.Creator != 5 || c.doc.Visibility != nil || !c.doc.Bio.Present || c.doc.Bio.Value != nil || c.doc.Cover.Present {
		t.Fatal(r)
	}
	c.err = errors.New("write unavailable")
	if r = s.CreateFolder(t.Context(), 5, "t", map[string]any{"favoritesTitle": "ok"}); r.Outcome != StoreFailed || r.Folder != nil {
		t.Fatal(r)
	}
}

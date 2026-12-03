package folders

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"strings"
	"testing"
)

type auth bool

func (a auth) ValidSession(context.Context, Subject, string) (bool, error) { return bool(a), nil }

type capture struct {
	doc bson.M
	err error
}

func (c *capture) CreateFavorites(_ context.Context, doc bson.M) (bson.M, error) {
	c.doc = doc
	return doc, c.err
}
func (c *capture) ListFavorites(context.Context, int64) ([]map[string]any, error) { return nil, c.err }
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
	bio, exists := c.doc["favoritesBio"]
	_, cover := c.doc["favoritesCover"]
	if r.Outcome != Created || c.doc["creator"] != int64(5) || c.doc["favoritesVisibility"] != -1 || !exists || bio != nil || cover {
		t.Fatal(r)
	}
	c.err = errors.New("write unavailable")
	if r = s.CreateFolder(t.Context(), 5, "t", map[string]any{"favoritesTitle": "ok"}); r.Outcome != StoreFailed || r.Folder != nil {
		t.Fatal(r)
	}
}

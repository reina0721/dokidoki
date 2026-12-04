package compat_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func TestPaginationValidationAndRFC9562UUIDv7Contracts(t *testing.T) {
	// 1. Offset pagination strict validation rejects page<=0, pageSize>max, unknown sortBy/sortOrder.
	pg, errs := transport.ParseOffsetPage(url.Values{"page": {"2"}, "pageSize": {"25"}, "sortBy": {"createdAt"}, "sortOrder": {"asc"}}, 20, 100, []string{"createdAt", "watchedCount"}, "createdAt", "desc")
	if len(errs) != 0 || pg.Page != 2 || pg.PageSize != 25 || pg.SortBy != "createdAt" || pg.SortOrder != "asc" {
		t.Fatalf("valid pagination failed: pg=%+v errs=%+v", pg, errs)
	}
	_, errs = transport.ParseOffsetPage(url.Values{"page": {"0"}, "pageSize": {"500"}, "sortBy": {"evil"}, "sortOrder": {"sideways"}}, 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) != 4 {
		t.Fatalf("expected 4 field validation errors, got %d: %+v", len(errs), errs)
	}
	meta := transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: 60, HasMore: pg.Page*pg.PageSize < 60}
	if !meta.HasMore || meta.Page != 2 || meta.PageSize != 25 {
		t.Fatalf("unexpected page meta: %+v", meta)
	}

	// 2. Pure-stdlib RFC 9562 UUIDv7 generates lowercase version-7 variant-2 time-ordered IDs (Decision D4).
	id1, err := entropy.UUIDv7(nil)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := entropy.UUIDv7(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{id1, id2} {
		if len(id) != 36 || id != strings.ToLower(id) || id[14] != '7' {
			t.Fatalf("invalid RFC 9562 UUIDv7: %q", id)
		}
		if id[19] != '8' && id[19] != '9' && id[19] != 'a' && id[19] != 'b' {
			t.Fatalf("invalid RFC 9562 variant nibble in %q", id)
		}
	}
	if id1 == id2 {
		t.Fatalf("duplicate UUIDv7 generated: %q", id1)
	}
}

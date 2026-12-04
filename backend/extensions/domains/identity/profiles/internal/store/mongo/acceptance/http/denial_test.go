package acceptance_test

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestUserProfileDeniedPath(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 30*time.Second)
	server := fixtures.Start(t, "dev", db)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/user/approveUserInfo", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "uuid", Value: "actor"})
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

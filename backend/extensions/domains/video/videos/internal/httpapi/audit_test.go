package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
)

type moderationAudit func(context.Context, audit.Event) error

func (f moderationAudit) Record(ctx context.Context, e audit.Event) error { return f(ctx, e) }

type moderator struct{ authorized bool }

func (m moderator) Protect(_ bool, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request, read.Subject) (func(), bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := int64(42)
		action, ok := prepare(w, r, read.Subject{UID: &id})
		if !ok {
			return
		}
		if !m.authorized {
			reject(w)
			return
		}
		action()
	}
}

type moderationCookies struct{ VideoCookies }

func (moderationCookies) Read(*http.Request) (c struct{ UID, UUID, Token, Email, BootstrapHint string }) {
	c.Token = "proven"
	return
}

type moderationStore struct {
	publication.Store
	indexCalls, transactions int
	changed                  bool
	writeErr, readErr        error
}

func (s *moderationStore) PrepareModeration(context.Context, int64, int64, string, publication.Change) (publication.ReviewPlan, error) {
	s.transactions++
	return publication.ReviewPlan{}, nil
}
func (s *moderationStore) CommitModeration(context.Context, int64, int64, string, publication.Change, publication.ReviewPlan) (bool, error) {
	s.transactions++
	return s.changed, s.writeErr
}
func (s *moderationStore) ReadAuthoritative(context.Context, int64) (publication.IndexSource, bool, error) {
	return publication.IndexSource{}, false, nil
}
func (s *moderationStore) Recheck(context.Context, int64) error { return nil }
func (*moderationStore) Enabled() bool                          { return true }
func (s *moderationStore) Publish(context.Context, publication.Projection) error {
	s.indexCalls++
	return nil
}
func (s *moderationStore) Delete(context.Context, int64) error { s.indexCalls++; return nil }
func (s *moderationStore) PendingVideoList(context.Context) ([]map[string]any, error) {
	return nil, s.readErr
}

func TestModerationAuditAfterRetriesAndCompensation(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		remove, list, changed, reject bool
		err                           error
		want                          audit.Outcome
	}{
		{name: "approve", changed: true, want: audit.Succeeded},
		{name: "already approved", want: audit.Unchanged},
		{name: "remove", remove: true, changed: true, want: audit.Succeeded},
		{name: "upstream failure", err: errors.New("private provider failure"), want: audit.Failed},
		{name: "unknown commit", err: transaction.ErrCommitUnknown, want: audit.Unconfirmed},
		{name: "empty queue", list: true, want: audit.Succeeded},
		{name: "failed queue", list: true, err: errors.New("private query"), want: audit.Failed},
		{name: "rejected session", reject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &moderationStore{changed: tc.changed, writeErr: tc.err, readErr: tc.err}
			info := operation.Info{CorrelationID: operation.NewCorrelationID()}
			var events []audit.Event
			rec := moderationAudit(func(ctx context.Context, e audit.Event) error {
				got, _ := operation.From(ctx)
				if got != info {
					t.Fatal("lost operation at the final decision")
				}
				if !tc.list {
					wantCalls := 1
					if tc.err != nil {
						wantCalls = 2
					}
					if s.indexCalls != wantCalls {
						t.Fatal("audit ran inside the retried or compensating operation")
					}
				}
				events = append(events, e)
				return audit.ErrUnconfirmed
			})
			h := ManagementHandlers{Guard: moderator{!tc.reject}, Cookies: moderationCookies{}, JSON: wiretest.JSON(t), Service: publication.Service{Audit: rec, Writes: s, Index: s, Queue: s}}
			handle := h.review(tc.remove)
			name := "video.approve"
			if tc.remove {
				name = "video.delete"
			}
			if tc.list {
				handle = h.pending()
				name = "video.pending.read"
			}
			r := httptest.NewRequestWithContext(operation.With(t.Context(), info), "POST", "/test", strings.NewReader(`{"videoId":7}`))
			r.Header.Set("Cookie", "uuid=forged; uid=900; token=private")
			w := httptest.NewRecorder()
			handle.ServeHTTP(w, r)
			var data map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || data["Decision"] != nil || w.Code != 200 {
				t.Fatal("audit changed wire response")
			}
			if tc.reject {
				if len(events) != 0 || s.transactions != 0 {
					t.Fatal("unproven actor attributed to action")
				}
				return
			}
			if len(events) != 1 || events[0].Action.String() != name || events[0].Outcome != tc.want || events[0].Actor != audit.UID(42) {
				t.Fatalf("incorrect decision %v", events)
			}
			if tc.list && events[0].Object.String() != "" || !tc.list && events[0].Object != audit.Ref("video", "7") {
				t.Fatal("incorrect target")
			}
			if data["success"] != (!tc.list && tc.err == nil) {
				t.Fatal("wire success changed")
			}
		})
	}
}

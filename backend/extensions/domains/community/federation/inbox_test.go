package federation_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-fed/httpsig"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

const (
	aliceURI    = "https://local.example/api/v1/federation/actors/alice"
	bobURI      = "https://remote.example/users/bob"
	sharedInbox = "https://remote.example/shared-inbox"
)

type keyCacheFactory struct{}

func (keyCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	if spec.MaxEntries <= 0 || spec.MaxBytes <= 0 || spec.DefaultTTL <= 0 || spec.DefaultTTL > time.Minute {
		return nil, errors.New("unbounded key cache")
	}
	return &keyCache{keys: map[string]any{}}, nil
}

type keyCache struct {
	hotcache.Namespace
	keys map[string]any
}

func (c *keyCache) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if val, ok := c.keys[key]; ok {
		return val, nil
	}
	entry, err := load(ctx)
	if err == nil {
		c.keys[key] = entry.Value
	}
	return entry.Value, err
}

type federationCfg struct{}

func (federationCfg) GetRaw(context.Context, string) ([]byte, int64, bool, error) {
	return []byte(`{"enabled":true,"instanceDomain":"local.example","requireHTTPSignature":true}`), 1, true, nil
}

type actorServer struct {
	federation.SafeHTTPClient
	actor, key, owner, final, inbox, pub string
	calls                                int
}

func (s *actorServer) Fetch(_ context.Context, raw string, _ map[string]string, _ int64) (int, string, []byte, error) {
	s.calls++
	body, err := json.Marshal(map[string]any{"id": s.actor, "inbox": s.inbox, "publicKey": map[string]string{"id": s.key, "owner": s.owner, "publicKeyPem": s.pub}})
	return 200, s.final, body, err
}

func (s *actorServer) FetchWithRedirectCheck(ctx context.Context, raw string, headers map[string]string, maxBytes int64, allowTarget func(context.Context, *url.URL) error) (int, string, []byte, error) {
	if allowTarget != nil {
		u, err := url.Parse(raw)
		if err != nil {
			return 0, "", nil, err
		}
		if err := allowTarget(ctx, u); err != nil {
			return 0, "", nil, err
		}
	}
	return s.Fetch(ctx, raw, headers, maxBytes)
}

type rejectPolicy struct{ admission.Policy }

func (rejectPolicy) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}

type inboxErrors struct{ transport.Responder }

func (inboxErrors) Error(w http.ResponseWriter, _ *http.Request, s transport.ErrorSpec) {
	w.WriteHeader(s.Status)
}

type failingStore struct {
	datastore.Store
	fail bool
}

func (s *failingStore) Collection(name string) datastore.Collection {
	c := s.Store.Collection(name)
	if s.fail && name == "federation-followers" {
		return failingFollowers{c}
	}
	return c
}

type failingFollowers struct{ datastore.Collection }

func (failingFollowers) UpdateOne(context.Context, datastore.Filter, datastore.Mutation, bool) (datastore.UpdateResult, error) {
	return datastore.UpdateResult{}, errors.New("injected follower write error")
}
func (failingFollowers) DeleteOne(context.Context, datastore.Filter) (int64, error) {
	return 0, errors.New("injected follower delete error")
}

type acceptanceJobs struct {
	jobs.Enqueuer
	fail     bool
	requests []jobs.Request
}

func (q *acceptanceJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	q.requests = append(q.requests, req)
	if q.fail {
		return "", errors.New("injected enqueue error")
	}
	return "job", nil
}

func TestSignedInboxSecurityAndRecovery(t *testing.T) {
	pub, priv, err := engine.GenerateRSAKeyPairPEM(nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := engine.ParseRSAPrivateKeyPEM(priv)
	if err != nil {
		t.Fatal(err)
	}
	keyID := bobURI + "#main-key"
	srv := actorServer{actor: bobURI, key: keyID, owner: bobURI, final: bobURI, inbox: sharedInbox, pub: pub}
	ds := &failingStore{Store: datastoretest.NewStore(t, "domains.federation", store.Schema())}
	st := &store.FederationStore{Store: ds}
	for _, a := range []string{"alice", "eve"} {
		if _, err := st.UpsertActor(t.Context(), api.UpsertActorInput{Handle: a, AccountID: a, Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	q := &acceptanceJobs{}
	makeHandlers := func() httpapi.Handlers {
		bound, err := federation.BindEngine(federation.EngineInputs{HotCache: keyCacheFactory{}, Store: st, RuntimeCfg: federationCfg{}, SafeHTTP: &srv, Jobs: q})
		if err != nil {
			t.Fatal(err)
		}
		return httpapi.Handlers{Store: st, Engine: bound.Engine, Guard: noopGuard{}, RuntimeCfg: federationCfg{}, Responder: inboxErrors{}}
	}
	h := makeHandlers()
	host := "local.example"
	send := func(t *testing.T, handle, actor, kind, id string, object any, when time.Time, headers []string, want int) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"id": id, "type": kind, "actor": actor, "object": object})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "https://"+host+"/api/v1/federation/actors/"+handle+"/inbox", bytes.NewReader(body))
		if err := federation.SignActivityPubRequest(req, body, keyID, priv, when); err != nil {
			t.Fatal(err)
		}
		if headers != nil {
			req.Header.Del("Signature")
			digest := req.Header.Get("Digest")
			req.Header.Del("Digest")
			signer, _, err := httpsig.NewSigner([]httpsig.Algorithm{httpsig.RSA_SHA256}, httpsig.DigestSha256, headers, httpsig.Signature, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err = signer.SignRequest(key, keyID, req, body); err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Digest", digest)
		}
		mux := http.NewServeMux()
		if err := h.Register(inboxRoutes{mux}); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("%s %s status %d, want %d", kind, id, w.Code, want)
		}
	}
	now := time.Now().UTC()
	for _, tc := range []struct {
		name   string
		change func(*actorServer)
	}{
		{"owner", func(s *actorServer) { s.owner += "-other" }},
		{"key", func(s *actorServer) { s.key += "-other" }},
		{"actor", func(s *actorServer) { s.actor += "-other" }},
		{"redirect", func(s *actorServer) { s.final += "-other" }},
		{"inbox", func(s *actorServer) { s.inbox = "https://attacker.example/inbox" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := srv
			defer func() { srv = old }()
			tc.change(&srv)
			h = makeHandlers()
			send(t, "alice", bobURI, "Follow", tc.name, aliceURI, now, nil, 401)
		})
	}
	h = makeHandlers()
	h.Admission = rejectPolicy{}
	send(t, "alice", bobURI, "Create", "denied", nil, now, nil, 429)
	h.Admission = nil
	host = "other.example"
	send(t, "alice", bobURI, "Create", "wrong-host", nil, now, nil, 401)
	host = "local.example"
	send(t, "missing", bobURI, "Create", "missing", nil, now, nil, 404)
	send(t, "alice", bobURI+"-other", "Create", "forged", nil, now, nil, 401)
	send(t, "alice", bobURI, "Create", "stale", nil, now.Add(-6*time.Minute), nil, 401)
	send(t, "alice", bobURI, "Create", "future", nil, now.Add(6*time.Minute), nil, 401)
	for i := 0; i < 4; i++ {
		full := []string{"(request-target)", "host", "date", "digest"}
		partial := append(full[:i], full[i+1:]...)
		send(t, "alice", bobURI, "Create", fmt.Sprintf("partial-%d", i), nil, now, partial, 401)
	}
	if srv.calls != 0 {
		t.Errorf("made %d key fetches before checking local actor, signature envelope and admission", srv.calls)
	}
	send(t, "alice", bobURI, "Follow", "", aliceURI, now, nil, 422)
	send(t, "alice", bobURI, "Follow", "wrong-target", aliceURI+"-other", now, nil, 422)
	q.requests = nil
	ds.fail = true
	send(t, "alice", bobURI, "Follow", "shared", aliceURI, now, nil, 503)
	ds.fail = false
	q.fail = true
	send(t, "alice", bobURI, "Follow", "shared", aliceURI, now, nil, 503)
	q.fail = false
	send(t, "alice", bobURI, "Follow", "shared", aliceURI, now, nil, 202)
	send(t, "alice", bobURI, "Follow", "shared", aliceURI, now, nil, 202)
	if len(q.requests) != 2 || q.requests[0].DedupeKey != q.requests[1].DedupeKey || !strings.Contains(string(q.requests[1].Payload), sharedInbox) {
		t.Errorf("accept requests=%v", q.requests)
	}
	send(t, "eve", bobURI, "Follow", "shared", engine.ActorURI("local.example", "eve"), now, nil, 202)
	check := func(handle string, want int) {
		t.Helper()
		followers, err := st.ListFollowers(t.Context(), handle, 10)
		if err != nil || len(followers) != want || want > 0 && followers[0].RemoteInboxURL != sharedInbox {
			t.Errorf("%s followers=%+v want %d, err=%v", handle, followers, want, err)
		}
	}
	check("alice", 1)
	check("eve", 1)
	undo := map[string]string{"type": "Like", "actor": bobURI, "object": aliceURI, "id": "shared"}
	send(t, "alice", bobURI, "Undo", "undo-like", undo, now, nil, 422)
	check("alice", 1)
	undo["type"] = "Follow"
	ds.fail = true
	send(t, "alice", bobURI, "Undo", "undo", undo, now, nil, 503)
	ds.fail = false
	send(t, "alice", bobURI, "Undo", "undo", undo, now, nil, 202)
	send(t, "alice", bobURI, "Follow", "shared", aliceURI, now, nil, 202)
	check("alice", 0)
	check("eve", 1)
	if _, err := st.UpsertDomainPolicy(t.Context(), api.DomainPolicy{Domain: "remote.example", Action: api.DomainActionBlock}); err != nil {
		t.Fatal(err)
	}
	send(t, "alice", bobURI, "Create", "blocked", nil, now, nil, 403)
	if srv.calls != 1 {
		t.Errorf("remote key fetched %d times for one key", srv.calls)
	}
}

type inboxRoutes struct{ *http.ServeMux }

func (r inboxRoutes) AddRoute(rt transport.Route) error { r.Handle(rt.ID, rt.Handle); return nil }

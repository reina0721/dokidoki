package filterconsumers_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking"
	blockmongo "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/adapters/mongo"
	accounts "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/adapters/mongo"
	profilemongo "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/adapters/mongo"
	comments "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/adapters/mongo"
	danmaku "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/adapters/mongo"
	videos "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/adapters/mongo"
	systemmongo "github.com/reina0721/dokidoki/backend/extensions/system/mongo"
	mongoapi "github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type meter struct {
	telemetry.Observer
	samples []telemetry.Sample
}

func (m *meter) Record(_ context.Context, sample telemetry.Sample) {
	m.samples = append(m.samples, sample)
}

type units []host.Unit

func (u *units) Add(item host.Unit) error {
	*u = append(*u, item)
	return nil
}

func TestRulesReachThreeNativeReadModels(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	setups := systemmongo.NewSetups()
	docs := mongoapi.Adapters{}
	profileSetups := profilemongo.ExportInputs{Setups: setups, Indexes: docs}
	if err := profilemongo.RegisterPublicAuthorSetup(profileSetups); err != nil {
		t.Fatal(err)
	}
	if err := profilemongo.RegisterVideoSetup(profileSetups); err != nil {
		t.Fatal(err)
	}
	if err := profilemongo.RegisterVideoTagSetup(profilemongo.TagPayloadSetupInputs{Setups: setups, Indexes: docs}); err != nil {
		t.Fatal(err)
	}
	if err := blockmongo.RegisterIncoming(blockmongo.IncomingInputs{Setups: setups, Exports: docs}); err != nil {
		t.Fatal(err)
	}
	var registered units
	cfg := mongoapi.Config{URI: os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), Name: db.Name(), Timeout: 8 * time.Second, MaxPoolSize: 16}
	pool, err := systemmongo.RegisterPool(systemmongo.PoolInputs{Units: &registered, Settings: cfg, Setups: setups})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: registered}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	native := pool.Database
	subjects, err := accounts.BindSubject(native)
	if err != nil {
		t.Fatal(err)
	}
	m := new(meter)
	rules, err := blockmongo.BindRules(native)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := blocking.BindContentPolicy(blocking.VisibilityInputs{Rules: rules, Accounts: subjects, Observer: m})
	if err != nil {
		t.Fatal(err)
	}
	incoming, err := blockmongo.BindIncoming(native)
	if err != nil {
		t.Fatal(err)
	}
	authors, err := profilemongo.BindPublicAuthorSource(native)
	if err != nil {
		t.Fatal(err)
	}
	videoAuthors, err := profilemongo.BindVideoSource(native)
	if err != nil {
		t.Fatal(err)
	}
	tagPayload, err := profilemongo.BindVideoTagPayload(native)
	if err != nil {
		t.Fatal(err)
	}
	home, err := videos.RegisterRead(videos.ReadInputs{Database: native, Documents: docs, Rules: policy, Profiles: videoAuthors, Incoming: incoming, TagPayload: tagPayload, Boundary: pool.Boundary})
	if err != nil {
		t.Fatal(err)
	}
	discussion, err := comments.BindPage(comments.PageInputs{Incoming: incoming, Profiles: authors, Database: native, Documents: docs, Blocking: policy})
	if err != nil {
		t.Fatal(err)
	}
	playback, err := danmaku.BindPage(danmaku.PageInputs{Incoming: incoming, Database: native, Documents: docs, Blocking: policy})
	if err != nil {
		t.Fatal(err)
	}
	insert := func(name string, docs []bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertMany(ctx, docs); err != nil {
			t.Fatal(err)
		}
	}
	insert("user-auths", []bson.M{{"uid": 7, "UUID": "viewer", "token": "session", "userDataBootstrapHint": "hint"}, {"uid": 8, "UUID": "other", "token": "other-session", "userDataBootstrapHint": "hint-8"}, {"uid": 9, "UUID": "ambiguous1", "userDataBootstrapHint": "hint-9"}, {"uid": 9, "UUID": "ambiguous2", "userDataBootstrapHint": "other-hint-9"}})
	rule := func(who, kind, val string) bson.M { return bson.M{"operatorUUID": who, "type": kind, "value": val} }
	insert("blocklists", []bson.M{rule("viewer", "block", "blocked"), rule("viewer", "hide", "hidden"), rule("viewer", "tag", " +7suffix"), rule("viewer", "tag", "unparseable"), rule("viewer", "keyword", "[Ad.*"), rule("viewer", "keyword", "x|y"), rule("viewer", "regex", "^sponsor(?=:)\\W"), rule("viewer", "regex", "^note[0-9]+$"), rule("marked", "block", "viewer"), rule("marked", "block", "viewer"), rule("marked", "block", "other"), rule("reverse-hide", "hide", "viewer"), rule("unrelated", "block", "outsider"), rule("viewer", "unknown", "neutral")})
	for _, check := range []func() (string, error){
		func() (string, error) { r, e := policy.ForSession(ctx, "", ""); return r.Viewer, e },
		func() (string, error) { r, e := policy.ForSession(ctx, "other", "session"); return r.Viewer, e },
		func() (string, error) { r, e := policy.ForHint(ctx, 8, "hint"); return r.Viewer, e },
		func() (string, error) { r, e := policy.ForHint(ctx, 9, "hint-9"); return r.Viewer, e },
		func() (string, error) { r, e := policy.ForHint(ctx, 0, "hint"); return r.Viewer, e },
	} {
		if v, e := check(); v != "" || e != nil {
			t.Fatalf("unverified viewer: %q, %v", v, e)
		}
	}
	seen := map[string]bool{}
	for i, row := range []struct {
		id, author, text string
		tag              int
	}{
		{"block", "blocked", "ok", 0}, {"hide", "hidden", "ok", 0}, {"kw1", "neutral", "bad [AD.* text", 0}, {"kw2", "neutral", "x|Y", 0}, {"regex1", "neutral", "SPONSOR: abc", 0}, {"regex2", "neutral", "Note15", 0}, {"tag", "neutral", "ok", 7}, {"marked", "marked", "ok", 0}, {"reverse-hide", "reverse-hide", "ok", 0}, {"near", "unrelated", "sponsor text x ad12", 0},
	} {
		if !seen[row.author] {
			insert("user-infos", []bson.M{{"UUID": row.author, "username": row.author}})
			seen[row.author] = true
		}
		insert("videos", []bson.M{{"_id": row.id, "uploaderUUID": row.author, "title": row.text, "pendingReview": false, "videoTagList": bson.A{bson.M{"tagId": 99}, bson.M{"tagId": row.tag}}}})
		for _, name := range []string{"video-comments", "danmakus"} {
			insert(name, []bson.M{{"_id": row.id, "videoId": 15, "UUID": row.author, "text": row.text, "commentIndex": i}})
		}
	}
	want := map[string]bool{"near": false, "marked": true, "reverse-hide": false}
	videoRows := func(uid int64, hint string) map[string]bool {
		t.Helper()
		rows, err := home.Home(ctx, uid, hint)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, row := range rows {
			id, ok := row["_id"].(string)
			if !ok {
				t.Fatal(row)
			}
			flag, ok := row["isBlockedByOther"].(bool)
			if !ok {
				t.Fatal(row)
			}
			out[id] = flag
		}
		return out
	}
	if got := videoRows(7, "hint"); !maps.Equal(got, want) {
		t.Fatalf("home %v", got)
	}
	want["tag"] = false
	flags := map[string]bool{}
	add := func(raw json.RawMessage, flag *bool) {
		t.Helper()
		var id string
		if err := json.Unmarshal(raw, &id); err != nil || flag == nil {
			t.Fatalf("id %q flag %v: %v", raw, flag, err)
		}
		flags[id] = *flag
	}
	cs, total, err := discussion.Page(ctx, 15, 1, 50, "viewer", "session")
	if err != nil || total != int64(len(want)) {
		t.Fatalf("filtered count %d: %v", total, err)
	}
	for _, row := range cs {
		add(row.ID, row.Blocked)
	}
	if !maps.Equal(flags, want) {
		t.Fatalf("comments %v", flags)
	}
	clear(flags)
	ds, err := playback.Page(ctx, 15, 7, "hint")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range ds {
		add(row.ID, row.Blocked)
	}
	if !maps.Equal(flags, want) {
		t.Fatalf("danmaku %v", flags)
	}
	if got := videoRows(8, "hint-8"); len(got) != 10 || !got["marked"] || got["hide"] {
		t.Fatal(got)
	}
	long := strings.Repeat("x", 31)
	insert("blocklists", []bson.M{rule("other", "regex", long)})
	insert("videos", []bson.M{{"_id": "historical", "title": long, "uploaderUUID": "neutral", "pendingReview": false}})
	m.samples = nil
	if got := videoRows(8, "hint-8"); len(got) != 10 || len(m.samples) != 1 || m.samples[0].Operation != "stored_regex" || m.samples[0].Outcome != "over" {
		t.Fatal(got, m.samples)
	}
	insert("blocklists", []bson.M{{"operatorUUID": "other", "type": "keyword", "value": nil}})
	if _, err := home.Home(ctx, 8, "hint-8"); err == nil {
		t.Fatal("invalid stored keyword accepted")
	}
}

package projections_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	blockM "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/adapters/mongo"
	feedM "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/adapters/mongo"
	relationM "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/adapters/mongo"
	profileM "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/adapters/mongo"
	videoM "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
)

type observedCommunityCommand struct {
	name    string
	command bson.Raw
}

func checkedMongoRelations(commands []observedCommunityCommand, allowed []string) (map[string]bool, error) {
	reads := map[string]bool{}
	read := func(name string) error {
		if !slices.Contains(allowed, name) {
			return fmt.Errorf("undeclared Mongo read of %q", name)
		}
		reads[name] = true
		return nil
	}
	var walk func(any) error
	walk = func(node any) error {
		switch v := node.(type) {
		case bson.D:
			for _, field := range v {
				switch field.Key {
				case "$lookup", "$graphLookup":
					d, ok := field.Value.(bson.D)
					if !ok {
						return fmt.Errorf("invalid %s join", field.Key)
					}
					name, _ := documentValue(d, "from").(string)
					if err := read(name); err != nil {
						return err
					}
				case "$unionWith":
					if name, ok := field.Value.(string); ok {
						if err := read(name); err != nil {
							return err
						}
					} else {
						d, ok := field.Value.(bson.D)
						if !ok {
							return fmt.Errorf("invalid union source")
						}
						name, _ := documentValue(d, "coll").(string)
						if err := read(name); err != nil {
							return err
						}
					}
				case "$out", "$merge":
					return fmt.Errorf("write stage %s in community read model", field.Key)
				}
				if err := walk(field.Value); err != nil {
					return err
				}
			}
		case bson.A:
			for _, child := range v {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, c := range commands {
		switch c.name {
		case "aggregate", "find", "count", "distinct":
			name, _ := c.command.Lookup(c.name).StringValueOK()
			if err := read(name); err != nil {
				return nil, err
			}
			if c.name == "aggregate" {
				var command struct{ Pipeline bson.A }
				if e := bson.Unmarshal(c.command, &command); e != nil {
					return nil, e
				}
				if err := walk(command.Pipeline); err != nil {
					return nil, err
				}
			}
		case "getMore", "killCursors":
			name, _ := c.command.Lookup("collection").StringValueOK()
			if c.name == "killCursors" {
				name, _ = c.command.Lookup(c.name).StringValueOK()
			}
			if err := read(name); err != nil {
				return nil, err
			}
		case "commitTransaction", "abortTransaction", "endSessions":
		default:
			return nil, fmt.Errorf("unexpected Mongo command %s during community read", c.name)
		}
	}
	return reads, nil
}
func documentValue(d bson.D, key string) any {
	for _, field := range d {
		if field.Key == key {
			return field.Value
		}
	}
	return nil
}
func communityMongoQueries(t *testing.T) {
	var mu sync.Mutex
	var commands []observedCommunityCommand
	reset := func() []observedCommunityCommand {
		mu.Lock()
		defer mu.Unlock()
		previous := commands
		commands = nil
		return previous
	}
	ctx, db := mongotest.MongoDatabaseWithMonitor(t, 0, &event.CommandMonitor{Started: func(_ context.Context, e *event.CommandStartedEvent) {
		mu.Lock()
		defer mu.Unlock()
		commands = append(commands, observedCommunityCommand{e.CommandName, append(bson.Raw(nil), e.Command...)})
	}})
	adapter := mongoadapters.ForDatabase(db)
	profiles, e := profileM.BindCommunitySource(adapter)
	if e != nil || profiles == nil || !registeredCommunityExport(profiles.CommunityProfileSourceV1(), "profile_community_v1") {
		t.Fatal("unregistered profile projection", profiles, e)
	}
	videos, e := videoM.BindFeedSource(adapter)
	if e != nil || videos == nil || !registeredCommunityExport(videos.FeedVideoSourceV1(), "video_feed_public_v1") {
		t.Fatal("unregistered video projection", videos, e)
	}
	names := communityExports{"guard_profiles", "guard_videos"}
	for _, c := range []struct {
		name string
		rows []bson.M
	}{
		{names.profiles, []bson.M{{"UUID": "target", "uid": 2, "username": "projection"}}},
		{names.videos, []bson.M{{"videoId": 23, "uploaderUUID": "target", "title": "projected"}}},
		{"followings", []bson.M{{"followerUuid": "actor", "followingUuid": "target"}}},
		{"blocklists", []bson.M{{"operatorUUID": "actor", "type": "block", "value": "target"}, {"operatorUUID": "actor", "type": "tag", "value": "9"}}},
	} {
		if _, err := db.Collection(c.name).InsertMany(ctx, c.rows); err != nil {
			t.Fatal(err)
		}
	}
	reset()
	check := func(allowed ...string) {
		t.Helper()
		seen, err := checkedMongoRelations(reset(), allowed)
		if err != nil || len(seen) != len(allowed) {
			t.Fatalf("reads %v allowed %v: %v", seen, allowed, err)
		}
	}
	f, e := feedM.Bind(feedM.Inputs{Database: adapter, Profiles: names, Videos: names})
	if e != nil {
		t.Fatal(e)
	}
	p, e := f.Page(ctx, []string{"target"}, 1, 5)
	if e != nil || p.Count != 1 || len(p.Cards) != 1 {
		t.Fatal(p, e)
	}
	check(names.profiles, names.videos)
	r, e := relationM.BindList(relationM.PageInputs{Database: adapter, Profiles: names})
	if e != nil {
		t.Fatal(e)
	}
	n, rows, e := r.Window(ctx, "actor", false, 0, 5)
	if e != nil || n != 1 || len(rows) != 1 {
		t.Fatal(n, rows, e)
	}
	check("followings", names.profiles)
	tags := new(communityTags)
	b, e := blockM.BindList(blockM.ListInputs{Database: adapter, Profiles: names, Tags: tags, Transactions: adapter, Documents: adapter})
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"block", "tag"} {
		page, e := b.Page(ctx, communityWindow{"actor", kind, 1, 5})
		if e != nil || page.Count != 1 || len(page.Items) != 1 {
			t.Fatal(kind, page, e)
		}
		if kind == "block" {
			check("blocklists", names.profiles)
		} else {
			check("blocklists")
		}
	}
	if tags.calls != 1 {
		t.Fatal("tag lookup did not use its owner")
	}
	command, e := bson.Marshal(bson.M{"aggregate": names.videos, "pipeline": bson.A{bson.M{"$facet": bson.M{"cards": bson.A{bson.M{"$lookup": bson.M{"from": "user-infos", "localField": "owner", "foreignField": "UUID", "as": "private"}}}}}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e := checkedMongoRelations([]observedCommunityCommand{{"aggregate", command}}, []string{names.videos, names.profiles}); e == nil || !strings.Contains(e.Error(), "user-infos") {
		t.Fatal("nested raw collection not rejected", e)
	}
	for _, stage := range []string{"$out", "$merge"} {
		raw, err := bson.Marshal(bson.M{"aggregate": names.videos, "pipeline": bson.A{bson.M{"$facet": bson.M{"rows": bson.A{bson.M{stage: names.profiles}}}}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = checkedMongoRelations([]observedCommunityCommand{{"aggregate", raw}}, []string{names.videos, names.profiles}); err == nil || !strings.Contains(err.Error(), "write stage "+stage) {
			t.Fatalf("nested %s into registered source accepted: %v", stage, err)
		}
	}

}

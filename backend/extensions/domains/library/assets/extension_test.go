package assets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type caller struct{ name string }

func (*caller) CheckImage(ctx context.Context) error { return ctx.Err() }
func (c *caller) SignImage(_ context.Context, name string, _ time.Time) (string, error) {
	c.name = name
	return "destination", nil
}

type book struct {
	row    api.Reservation
	issued bool
}

func (b *book) Reserve(_ context.Context, r api.Reservation) error { b.row = r; return nil }
func (b *book) Finish(_ context.Context, id string, ok bool) error {
	b.issued = id == b.row.ID && ok
	return nil
}

func TestImageBindingsNamespaceOwnerAndPurpose(t *testing.T) {
	c, b := new(caller), new(book)
	in := assets.ImageInputs{Adapter: c, Journal: b}
	avatar, err := assets.BindAvatar(in)
	if err != nil {
		t.Fatal(err)
	}
	covers, err := assets.BindCovers(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		purpose, owner string
		call           func() (string, string, error)
	}{
		{"avatar", "17", func() (string, string, error) { return avatar.AvatarUpload(t.Context(), 17) }},
		{"video-cover", "17", func() (string, string, error) { return covers.Video.VideoCover(t.Context(), 17) }},
		{"group-cover", "actor", func() (string, string, error) { return covers.Group.GroupCover(t.Context(), "actor") }},
	} {
		b.issued = false
		dest, name, err := tc.call()
		prefix := tc.purpose + "-" + tc.owner + "-"
		if tc.purpose == "group-cover" {
			prefix = "feed-" + prefix
		}
		if err != nil || dest != "destination" || !strings.HasPrefix(name, prefix) || name != c.name || name != b.row.Name || !b.issued || b.row.Purpose != tc.purpose || b.row.Owner != tc.owner {
			t.Fatal("binding diverged", tc.purpose, err)
		}
	}
}

type noopObjects struct{}

func (noopObjects) DriverName() string { return "noop" }
func (noopObjects) PutObject(context.Context, objectstore.PutInput) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, errors.New("noop")
}
func (noopObjects) GetObject(context.Context, objectstore.GetInput) (objectstore.GetOutput, error) {
	return objectstore.GetOutput{}, errors.New("noop")
}
func (noopObjects) HeadObject(context.Context, string) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, objectstore.ErrNotFound
}
func (noopObjects) DeleteObject(context.Context, string) error { return nil }
func (noopObjects) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (noopObjects) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, errors.New("noop")
}
func (noopObjects) PresignGet(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, errors.New("noop")
}
func (noopObjects) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, errors.New("noop")
}
func (noopObjects) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, errors.New("noop")
}
func (noopObjects) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, errors.New("noop")
}
func (noopObjects) AbortMultipart(context.Context, string, string) error { return nil }

type handlerSink struct{ items []jobs.HandlerSpec }

func (h *handlerSink) AddHandler(s jobs.HandlerSpec) error {
	h.items = append(h.items, s)
	return nil
}

type scheduleSink struct{ items []jobs.ScheduleSpec }

func (s *scheduleSink) AddSchedule(spec jobs.ScheduleSpec) error {
	s.items = append(s.items, spec)
	return nil
}

type schemaSink struct{ items []runtimecfg.SchemaSpec }

func (s *schemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.items = append(s.items, spec)
	return nil
}

type dummyConn struct{ docconn.Connection }

func TestRegisterOrphanGCContributesHandlerScheduleAndSchema(t *testing.T) {
	hs := &handlerSink{}
	ss := &scheduleSink{}
	scs := &schemaSink{}
	if err := assets.RegisterOrphanGC(assets.OrphanGCInputs{
		Database:  dummyConn{},
		Objects:   noopObjects{},
		Sources:   assets.NewSources(),
		Handlers:  hs,
		Schedules: ss,
	}); err != nil {
		t.Fatalf("RegisterOrphanGC: %v", err)
	}
	if err := assets.RegisterOrphanGCSchema(assets.OrphanGCSchemaInputs{Schemas: scs}); err != nil {
		t.Fatalf("RegisterOrphanGCSchema: %v", err)
	}
	if len(hs.items) != 1 || hs.items[0].ID != "assets.orphan-gc" || hs.items[0].Queue != jobs.QueueHeavy {
		t.Fatalf("unexpected handler: %+v", hs.items)
	}
	if len(ss.items) != 1 || ss.items[0].ID != "assets.orphan-gc-schedule" || ss.items[0].CronExpr != "0 3 * * *" {
		t.Fatalf("unexpected schedule: %+v", ss.items)
	}
	if len(scs.items) != 1 || scs.items[0].Namespace != "assets.gc" || len(scs.items[0].Fields) != 5 {
		t.Fatalf("unexpected schema: %+v", scs.items)
	}
}

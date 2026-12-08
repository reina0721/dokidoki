package assets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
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

type dummyStore struct{ datastore.Store }

type dsSchemaSink struct {
	got datastore.SchemaSpec
	err error
}

func (s *dsSchemaSink) AddSchema(spec datastore.SchemaSpec) error {
	s.got = spec
	return s.err
}

func TestRegisterSetupsAndManifestValidation(t *testing.T) {
	sink := &dsSchemaSink{}
	if err := assets.RegisterSetups(assets.SetupInputs{Schemas: sink}); err != nil {
		t.Fatalf("RegisterSetups: %v", err)
	}
	if sink.got.ID != "assets" || len(sink.got.Collections) != 6 {
		t.Fatalf("unexpected schema: %+v", sink.got)
	}
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	for _, u := range manifest.Units {
		if err := u.ValidateBindings(manifest.Format); err != nil {
			t.Fatalf("unit %s ValidateBindings: %v", u.ID, err)
		}
	}
}

func TestRegisterOrphanGCContributesHandlerScheduleAndSchema(t *testing.T) {
	hs := &handlerSink{}
	ss := &scheduleSink{}
	scs := &schemaSink{}
	if err := assets.RegisterOrphanGC(assets.OrphanGCInputs{
		Store:     dummyStore{},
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

type jobEnqueuerStub struct {
	reqs []jobs.Request
}

func (e *jobEnqueuerStub) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	e.reqs = append(e.reqs, req)
	return "job-bind-purpose-1", nil
}
func (*jobEnqueuerStub) CancelByDedupe(context.Context, string) error { return nil }
func (*jobEnqueuerStub) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

func TestBindPurposeProvidesSignerAndProcessingEnqueuer(t *testing.T) {
	c, b, eq := new(caller), new(book), new(jobEnqueuerStub)
	out, err := assets.BindPurpose(assets.PurposeInputs{
		ImageAdapter: c,
		Journal:      b,
		Enqueuer:     eq,
	})
	if err != nil {
		t.Fatalf("BindPurpose: %v", err)
	}
	if out.Purpose == nil || out.Processing == nil {
		t.Fatalf("expected non-nil Purpose and Processing outputs, got %+v", out)
	}
	grant, err := out.Purpose.SignDirectUpload(t.Context(), "u-7", "illustration-image", "image/png", 4096)
	if err != nil || !strings.HasPrefix(grant.AssetKey, "illustration-image-u-7-") {
		t.Fatalf("SignDirectUpload failed: grant=%+v err=%v", grant, err)
	}
	jobID, err := out.Processing.EnqueueImageProcess(t.Context(), api.ImageProcessEnqueueInput{
		AssetKey: grant.AssetKey,
		Owner:    "u-7",
		Purpose:  "illustration-image",
	})
	if err != nil || jobID != "job-bind-purpose-1" || len(eq.reqs) != 1 {
		t.Fatalf("EnqueueImageProcess failed: jobID=%q reqs=%+v err=%v", jobID, eq.reqs, err)
	}
}

func TestNarrowCrossLeafPortStructuralCompatibility(t *testing.T) {
	type localVariant = struct {
		Preset string
		Format string
		Width  int
		Height int
		Key    string
		Bytes  int64
	}
	type localBaseMetadata = struct {
		AssetKey  string
		Owner     string
		Purpose   string
		Width     int
		Height    int
		BlurHash  string
		Status    string
		Variants  []localVariant
		UpdatedAt int64
	}
	type localEXIF = struct {
		Make         string
		Model        string
		LensModel    string
		FocalLength  string
		Aperture     string
		ExposureTime string
		ISO          int
		TakenAt      int64
		Orientation  int
		ColorSpace   string
		HasGPS       bool
		GPSScrubbed  bool
	}
	type localExtendedMetadata = struct {
		AssetKey       string
		Owner          string
		Purpose        string
		Width          int
		Height         int
		BlurHash       string
		Status         string
		Variants       []localVariant
		UpdatedAt      int64
		EXIF           *localEXIF
		DominantColors []string
		EXIFScrubbed   bool
		ScrubbedKey    string
	}
	type localEnqueueInput = struct {
		AssetKey          string
		Owner             string
		Purpose           string
		ExtractEXIF       bool
		StripGPS          bool
		ExtractPalette    bool
		PaletteMaxColors  int
		ScrubOriginalEXIF bool
		WatermarkEnabled  bool
		WatermarkText     string
		WatermarkOpacity  float64
	}

	type mediaedgeMetadataReader interface {
		GetMetadata(ctx context.Context, assetKey string) (localBaseMetadata, bool, error)
	}
	type momentsMetadataReader interface {
		BatchMetadata(ctx context.Context, assetKeys []string) (map[string]localBaseMetadata, error)
	}
	type extendedMetadataReader interface {
		GetExtendedMetadata(ctx context.Context, assetKey string) (localExtendedMetadata, bool, error)
		BatchExtendedMetadata(ctx context.Context, assetKeys []string) (map[string]localExtendedMetadata, error)
	}
	type processingEnqueuerConsumer interface {
		EnqueueImageProcess(ctx context.Context, in localEnqueueInput) (string, error)
	}

	storeOut, err := assets.BindStore(assets.StoreInputs{Store: dummyStore{}})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}
	var _ mediaedgeMetadataReader = storeOut.Metadata
	var _ momentsMetadataReader = storeOut.Metadata
	var _ extendedMetadataReader = storeOut.Metadata

	purposeOut, err := assets.BindPurpose(assets.PurposeInputs{Journal: new(book)})
	if err != nil {
		t.Fatalf("BindPurpose: %v", err)
	}
	var _ processingEnqueuerConsumer = purposeOut.Processing
}

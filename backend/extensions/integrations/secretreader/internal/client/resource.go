package client

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

const Namespace = "integrations.secretreader"

type DynamicSettings struct {
	Region           string            `json:"region"`
	AccessID         string            `json:"access_id"`
	AccessKey        string            `json:"access_key"`
	ResourceBindings map[string]string `json:"resource_bindings,omitempty"`
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "region",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "secretreader",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.secretreader.region",
			},
			{
				Key:            "access_id",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "secretreader",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.secretreader.access_id",
			},
			{
				Key:            "access_key",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "secretreader",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.secretreader.access_key",
			},
			{
				Key:            "resource_bindings",
				Type:           runtimecfg.TypeJSON,
				Default:        map[string]string{},
				Group:          "secretreader",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.secretreader.resource_bindings",
			},
		},
	}
}

type readerState struct {
	region    string
	keyID     string
	keySecret string
	resources map[string]string
	adapter   Client
}

func buildReaderState(baseResources map[string]string, d DynamicSettings, transport *http.Client) *readerState {
	region := strings.TrimSpace(d.Region)
	keyID := strings.TrimSpace(d.AccessID)
	keySecret := d.AccessKey
	res := baseResources
	if d.ResourceBindings != nil {
		res = maps.Clone(d.ResourceBindings)
	}
	return &readerState{
		region:    region,
		keyID:     keyID,
		keySecret: keySecret,
		resources: res,
		adapter:   New(region, keyID, keySecret, transport),
	}
}

func NewReader(region, id, secret string, resources map[string]string, transport *http.Client, gate dependency.Gate) secrets.Reader {
	return NewReaderWithRuntimeCfg(region, id, secret, resources, transport, gate, nil)
}

func NewReaderWithRuntimeCfg(region, id, secret string, resources map[string]string, transport *http.Client, gate dependency.Gate, cfgReader runtimecfg.Reader) secrets.Reader {
	baseRes := maps.Clone(resources)
	if baseRes == nil {
		baseRes = map[string]string{}
	}
	baseDyn := DynamicSettings{
		Region:    region,
		AccessID:  id,
		AccessKey: secret,
	}
	r := &reader{
		baseResources: baseRes,
		baseDyn:       baseDyn,
		transport:     transport,
		gate:          gate,
		cfgReader:     cfgReader,
	}
	r.state.Store(buildReaderState(baseRes, baseDyn, transport))
	if cfgReader != nil {
		_, r.liveSnap = cfgReader.(runtimecfg.SnapshotProvider)
		r.snap = runtimecfg.NewSnapshot(cfgReader, Namespace, baseDyn)
		if r.liveSnap {
			r.state.Store(buildReaderState(baseRes, r.snap.Get(), transport))
			r.snap.Watch(func(_, next DynamicSettings) {
				r.state.Store(buildReaderState(baseRes, next, transport))
			})
		}
	}
	return r
}

type reader struct {
	baseResources map[string]string
	baseDyn       DynamicSettings
	transport     *http.Client
	gate          dependency.Gate
	cfgReader     runtimecfg.Reader
	snap          runtimecfg.Snapshot[DynamicSettings]
	liveSnap      bool
	state         atomic.Pointer[readerState]
}

func (c *reader) activeState(ctx context.Context) *readerState {
	if c.cfgReader != nil && !c.liveSnap {
		if ctx == nil {
			ctx = context.Background()
		}
		if loaded, _, err := runtimecfg.Load(ctx, c.cfgReader, Namespace, c.baseDyn); err == nil {
			next := buildReaderState(c.baseResources, loaded, c.transport)
			c.state.Store(next)
			return next
		}
	}
	return c.state.Load()
}

func (c *reader) Configured() bool {
	return c.activeState(context.Background()).adapter.Configured()
}

// Inventory returns sorted logical secret binding metadata without exposing any plaintext values.
func (c *reader) Inventory(ctx context.Context) (configured bool, driver string, region string, items []secrets.ResourceInfo) {
	st := c.activeState(ctx)
	configured = st.adapter.Configured()
	driver = "kms_secretreader"
	region = st.region
	names := slices.Sorted(maps.Keys(st.resources))
	items = make([]secrets.ResourceInfo, 0, len(names))
	for _, name := range names {
		items = append(items, secrets.ResourceInfo{
			Resource: name,
			Bound:    strings.TrimSpace(st.resources[name]) != "",
			Driver:   driver,
			Region:   region,
		})
	}
	return configured, driver, region, items
}

func (c *reader) getString(ctx context.Context, st *readerState, name string) (value string, present bool, err error) {
	if !st.adapter.Configured() {
		return "", false, errors.New("secret reader is not configured")
	}
	work, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		return "", false, err
	}
	defer func() { finish(err != nil && ctx.Err() == nil) }()
	return st.adapter.GetString(work, name)
}

// ReadResource resolves a declared logical resource inside this adapter.
func (c *reader) ReadResource(ctx context.Context, resource secrets.Resource) (secrets.Text, error) {
	st := c.activeState(ctx)
	physical := st.resources[string(resource)]
	if physical == "" {
		return secrets.Text{State: secrets.Unbound}, nil
	}
	value, present, err := c.getString(ctx, st, physical)
	if err != nil {
		return secrets.Text{}, err
	}
	if !present {
		return secrets.Text{State: secrets.Absent}, nil
	}
	return secrets.Text{State: secrets.Present, Value: value}, nil
}

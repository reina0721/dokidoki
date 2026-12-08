package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/heatmap"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
)

type StoreInputs struct {
	Store      datastore.Store
	Clock      clock.Source
	References persistence.AssetReferences
	Index      persistence.SearchWriter
	Intents    PublicationIntents
	Tags       persistence.TagTerms
	HotCache   hotcache.Factory
}

type StoreOutputs struct {
	Store    api.Store
	Resolver api.Resolver
	Cards    api.Cards
	Access   api.VideoAccessReader
	Studio   api.StudioPort
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s := &persistence.VideoStore{
		Store:      in.Store,
		Clock:      in.Clock,
		References: in.References,
		Index:      in.Index,
		Intents:    in.Intents,
		Tags:       in.Tags,
		JumpPolicy: identifier.NewJumpTable(),
	}
	if err := s.InitCache(in.HotCache); err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{Store: s, Resolver: s, Cards: s, Access: s, Studio: s}, nil
}

type HeatmapStoreInputs struct {
	Store    datastore.Store
	HotCache hotcache.Factory
	Clock    clock.Source
	Units    spi.UnitSink
}

func BindHeatmap(in HeatmapStoreInputs) (out api.HeatmapService, err error) {
	var cacheNS hotcache.Namespace
	if in.HotCache != nil {
		cacheNS, err = in.HotCache.Namespace(hotcache.Spec{
			Name:       heatmap.CacheNamespaceName,
			MaxEntries: heatmap.DefaultCacheMaxItems,
			DefaultTTL: heatmap.DefaultCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	buf := heatmap.New(persistence.HeatmapStore{Store: in.Store}, in.Clock, cacheNS, heatmap.Settings{})
	if in.Units != nil {
		if err := in.Units.Add(buf.Unit("domains.videos.heatmap-store")); err != nil {
			return nil, err
		}
	}
	return buf, nil
}

type HeatmapInputs struct {
	Store        api.Store
	Buffer       api.HeatmapService
	Following    httpapi.Following
	Entitlements entitlement.Evaluator
	Guard        httpapi.Guard
	Responder    transport.Responder
	Admission    admission.Policy
	Clock        clock.Source
	Routes       transport.Routes
}

func RegisterHeatmap(in HeatmapInputs) error {
	return httpapi.HeatmapHandlers{
		Store:        in.Store,
		Buffer:       in.Buffer,
		Following:    in.Following,
		Entitlements: in.Entitlements,
		Guard:        in.Guard,
		Responder:    in.Responder,
		Admission:    in.Admission,
		Clock:        in.Clock,
	}.Register(in.Routes)
}

package webpolicy

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/codec"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/responder"
)

type ListSettings = codec.ListSettings

func LoadListSettings(ctx context.Context, s config.Section) (ListSettings, error) {
	return codec.LoadLists(ctx, s)
}

type ListWriter interface {
	RunBounded(http.ResponseWriter, *http.Request, transport.Responder, func())
}

type JSONInputs struct {
	Settings   ListSettings
	RuntimeCfg runtimecfg.Reader
}

type JSONOutputs struct {
	Responder transport.Responder
	Lists     ListWriter
}

func BindJSON() (result JSONOutputs, err error) {
	return BindBoundedJSON(ListSettings{Active: 8, Waiting: 128})
}

func BindBoundedJSON(cfg ListSettings) (result JSONOutputs, err error) {
	return BindDynamicJSON(JSONInputs{Settings: cfg})
}

func BindDynamicJSON(in JSONInputs) (result JSONOutputs, err error) {
	var resp transport.Responder
	if in.RuntimeCfg != nil {
		getUpload := quota.BindUploadPolicy(in.RuntimeCfg)
		resp = responder.NewWithDynamicMaxBytes(func() int64 {
			return getUpload().DefaultJSONMaxBytes
		})
	} else {
		resp = responder.New()
	}
	return JSONOutputs{
		Responder: resp,
		Lists:     codec.NewLists(in.Settings),
	}, nil
}

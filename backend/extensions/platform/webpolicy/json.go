package webpolicy

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/codec"
	"net/http"
)

type ListSettings = codec.ListSettings

func LoadListSettings(ctx context.Context, s config.Section) (ListSettings, error) {
	return codec.LoadLists(ctx, s)
}

type ListWriter interface {
	WriteList(http.ResponseWriter, *http.Request, func() any, any)
}

func RegisterJSON() (api.JSON, error) { return api.JSON{}, nil }

type JSONOutputs struct {
	JSON      api.JSON
	Lists     ListWriter
	Responses api.ResponseObservation
}

func BindJSON() (result JSONOutputs, err error) {
	return BindBoundedJSON(ListSettings{Active: 8, Waiting: 128})
}
func BindBoundedJSON(cfg ListSettings) (result JSONOutputs, err error) {
	j, responses := api.NewObservedJSON()
	return JSONOutputs{
		JSON:      j,
		Lists:     codec.NewLists(j, cfg),
		Responses: responses,
	}, nil
}

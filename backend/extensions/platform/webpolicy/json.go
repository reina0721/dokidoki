package webpolicy

import "github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"

func RegisterJSON() (api.JSON, error) { return api.JSON{}, nil }

type JSONOutputs struct {
	JSON      api.JSON
	Responses api.ResponseObservation
}

func BindJSON() (result JSONOutputs, err error) {
	j, responses := api.NewObservedJSON()
	return JSONOutputs{
		JSON:      j,
		Responses: responses,
	}, nil
}

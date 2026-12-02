package webpolicy

import "github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"

func RegisterJSON() (api.JSON, error) { return api.JSON{}, nil }

func BindJSON() (api.JSON, api.ResponseObservation, error) {
	j, responses := api.NewObservedJSON()
	return j, responses, nil
}

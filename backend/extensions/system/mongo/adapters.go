package mongo

import "github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"

func RegisterAdapters() (api.Adapters, error) { return api.Adapters{}, nil }

type AdapterOutputs struct {
	Adapters   api.Adapters
	StableKeys api.StableKeys
}

// BindAdapters publishes additional narrow capabilities from the same stateless
// adapter. RegisterAdapters retains the original single-output embedding API.
func BindAdapters() (result AdapterOutputs, err error) {
	a, err := RegisterAdapters()
	return AdapterOutputs{Adapters: a, StableKeys: a.StableKeys}, err
}

package mongo

import "github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"

func RegisterAdapters() (api.Adapters, error) { return api.Adapters{}, nil }

// BindAdapters publishes additional narrow capabilities from the same stateless
// adapter. RegisterAdapters retains the original single-output embedding API.
func BindAdapters() (api.Adapters, api.Sequences, api.StableKeys, error) {
	a, err := RegisterAdapters()
	return a, a.Sequences, a.StableKeys, err
}

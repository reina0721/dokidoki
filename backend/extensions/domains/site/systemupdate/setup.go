package systemupdate

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/store"
)

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetups(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.systemupdate.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.systemupdate.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

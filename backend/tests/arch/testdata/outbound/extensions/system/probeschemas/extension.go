package probeschemas

import (
	"context"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Schemas map[string]bool

func NewSchemas() *Schemas                                   { return &Schemas{} }
func (*Schemas) Namespace(spec runtimecfg.SchemaSpec) string { return spec.Namespace }
func (s *Schemas) AddSchema(spec runtimecfg.SchemaSpec) error {
	if (*s)[spec.Namespace] || len(spec.Fields) == 0 {
		return fmt.Errorf("duplicate or empty schema %q", spec.Namespace)
	}
	(*s)[spec.Namespace] = true
	return nil
}

type Inputs struct {
	Units   spi.UnitSink
	Schemas *Schemas
}

func Register(in Inputs) error {
	return in.Units.Add(host.Unit{ID: "system.probeschemas.collect", Init: func(context.Context, host.ResourceScope, host.TaskScope) error {
		schemas := *in.Schemas
		if len(schemas) != 2 || !schemas["integrations.imageupload"] || !schemas["integrations.videoupload"] {
			return fmt.Errorf("unexpected upload schemas %v", schemas)
		}
		return nil
	}})
}

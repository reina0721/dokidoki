package interactive

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type captureSchemas struct{ items []datastore.SchemaSpec }

func (c *captureSchemas) AddSchema(s datastore.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

func TestInteractiveExtensionBindings(t *testing.T) {
	schemas := &captureSchemas{}
	if err := RegisterSetup(SetupInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].ID != "interactive-video" {
		t.Fatalf("RegisterSetup unexpected: %+v err=%v", schemas.items, err)
	}
	st, err := BindStore(StoreInputs{})
	if err != nil || st == nil {
		t.Fatalf("BindStore failed: %v", err)
	}
}

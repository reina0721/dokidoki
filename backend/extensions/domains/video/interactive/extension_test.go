package interactive

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type captureSetup struct{ items []dbconn.Preparation }

func (c *captureSetup) AddSetup(p dbconn.Preparation) error { c.items = append(c.items, p); return nil }

func TestInteractiveExtensionBindings(t *testing.T) {
	setup := &captureSetup{}
	if err := RegisterSetup(SetupInputs{Setups: setup}); err != nil || len(setup.items) != 1 || setup.items[0].ID != "interactive-video" {
		t.Fatalf("RegisterSetup unexpected: %+v err=%v", setup.items, err)
	}
	st, err := BindStore(StoreInputs{})
	if err != nil || st == nil {
		t.Fatalf("BindStore failed: %v", err)
	}
}

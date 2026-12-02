package http_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
	"testing"
)

func TestDTOZeroValuesAndActiveFields(t *testing.T) {
	v := validationtest.Validator()
	d := httpapi.Input{VideoID: new(1.0), Time: new(0.0), Text: "x", FontSize: "small", Mode: "ltr", Rainbow: new(false)}
	if !v.ValidDTO(d) {
		t.Fatal("zero time and explicit false rainbow must be accepted")
	}
	d.Rainbow = nil
	if v.ValidDTO(d) {
		t.Fatal("missing rainbow accepted")
	}
}

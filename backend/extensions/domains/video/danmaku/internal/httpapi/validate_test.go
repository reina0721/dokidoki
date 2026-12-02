package httpapi

import (
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
	"testing"
)

func TestDanmakuValidationPreservesColorPrefixAndNonZeroVideoID(t *testing.T) {
	v := validationtest.Validator()
	d := Input{VideoID: new(1.0), Time: new(0.0), Text: "x", Color: "aBc9", FontSize: "medium", Mode: "rtl", Rainbow: new(false)}
	if !ValidDanmaku(v, d) {
		t.Fatal(d)
	}
	d.Color = "#abc"
	if ValidDanmaku(v, d) {
		t.Fatal("accepted explicit hash")
	}
	d.Color = "abc"
	d.VideoID = new(0.0)
	if ValidDanmaku(v, d) {
		t.Fatal("accepted zero video")
	}
}

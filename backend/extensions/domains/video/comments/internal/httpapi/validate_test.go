package httpapi

import (
	"github.com/reina0721/dokidoki/backend/tests/support/validationtest"
	"strings"
	"testing"
)

func TestCommentBoundaryCountsUTF16CodeUnits(t *testing.T) {
	v := validationtest.Validator()
	id := 9.0
	in := Input{VideoID: &id, Text: strings.Repeat("🌸", 9999) + "x"}
	if !ValidComment(v, in) {
		t.Fatal("rejected 19999 units")
	}
	in.Text += "x"
	if ValidComment(v, in) {
		t.Fatal("accepted 20000 units")
	}
	in.Text = "x"
	in.VideoID = nil
	if ValidComment(v, in) {
		t.Fatal("accepted missing video")
	}
}

package message

import (
	"strings"
	"testing"
)

func TestMessageHeadersAndBody(t *testing.T) {
	for _, in := range [][4]string{{"x@example.test\r\nBcc: one", "", "s", "x"}, {"a@example.test", "bad address", "s", "x"}, {"a@example.test", "b@example.test", strings.Repeat("猫", 1001), "x"}, {"a@example.test", "b@example.test", "subject", ""}} {
		if _, err := Render(in[0], in[1], in[2], in[3]); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}

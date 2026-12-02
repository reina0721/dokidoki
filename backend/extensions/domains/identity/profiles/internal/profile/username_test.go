package profile

import (
	"context"
	"strings"
	"testing"
)

type checkedName struct {
	name, exclude string
	calls         int
}

func (n *checkedName) NameAvailable(_ context.Context, name, exclude string) (bool, error) {
	n.name, n.exclude = name, exclude
	n.calls++
	return false, nil
}
func TestUsernameNormalizesBeforeQueryAndCountsUTF16(t *testing.T) {
	n := new(checkedName)
	service := Service{Names: n}
	reply := service.Username(t.Context(), "\uFEFFe\u0301-X\u00a0", "self")
	if !reply.Success || *reply.IsAvailableUsername || n.name != "é-X" || n.exclude != "self" || n.calls != 1 {
		t.Fatal(reply, n)
	}
	for _, value := range []string{"-user", "a__b", "user_", "x🍎"} {
		out := service.Username(t.Context(), value, "")
		if out.Success || !*out.IsAvailableUsername || n.calls != 1 {
			t.Fatal(value, out, n)
		}
	}
	tooLong := service.Username(t.Context(), strings.Repeat("🍎", 101), "")
	if profileLength("A🍎") != 3 || tooLong.Success || *tooLong.IsAvailableUsername || n.calls != 1 {
		t.Fatal(tooLong, n)
	}
}

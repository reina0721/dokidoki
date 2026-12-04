package naming

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"testing"
	"time"
)

func TestIdentifiersUseSixteenRandomBytesAndUTCMilliseconds(t *testing.T) {
	now := time.Date(2026, 6, 7, 8, 9, 10, 123500000, time.FixedZone("fixture", 7200))
	for _, tc := range []struct{ prefix, want string }{{Avatar(-8), "avatar--8"}, {VideoCover(0), "video-cover-0"}, {GroupCover("example-uuid"), "feed-group-cover-example-uuid"}} {
		first, err := Name(tc.prefix, now, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		second, err := Name(tc.prefix, now, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(fmt.Sprintf("^%s-[a-f0-9]{32}-%d$", tc.want, now.UTC().UnixMilli()))
		if first == second || !re.MatchString(first) || !re.MatchString(second) {
			t.Fatalf("prefix %s, got %q and %q", tc.prefix, first, second)
		}
	}
}

package issue

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

type reservationInstant struct{ moment time.Time }

func (c reservationInstant) Now() time.Time { return c.moment }

func TestConcurrentIssuersKeepNamesDistinctAtOneMillisecond(t *testing.T) {
	const clients, requests = 8, 8
	now := time.UnixMilli(1700000000123)
	var wg sync.WaitGroup
	names := make(chan string, clients*requests)
	for range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := Images{Clock: reservationInstant{now}, Adapter: &imagePlan{}, Journal: &observer{}}
			for range requests {
				_, name, err := s.AvatarUpload(t.Context(), 9)
				if err != nil {
					t.Error(err)
					return
				}
				names <- name
			}
		}()
	}
	wg.Wait()
	close(names)
	seen := map[string]bool{}
	for id := range names {
		r, ok := strings.CutPrefix(id, "avatar-9-")
		r, end := strings.CutSuffix(r, "-1700000000123")
		nonce, err := hex.DecodeString(r)
		if !ok || !end || err != nil || len(nonce) != 16 || seen[id] {
			t.Fatal("incomplete or repeated identity", id)
		}
		seen[id] = true
	}
	if len(seen) != clients*requests {
		t.Fatal("missing issued grants")
	}
}

func TestReservationUsesOneInstantAndCompleteNonce(t *testing.T) {
	clock := reservationInstant{time.Date(2025, 11, 2, 1, 55, 18, 237000000, time.FixedZone("local", -4*3600))}
	raw := make([]byte, 63)
	for i := range raw {
		raw[i] = byte(i)
	}
	plan, journal := new(imagePlan), new(observer)
	s := Images{Clock: clock, Random: bytes.NewReader(raw), Adapter: plan, Journal: journal}
	for i, tc := range []struct {
		prefix string
		send   func(context.Context) (string, string, error)
	}{
		{"avatar--7", func(ctx context.Context) (string, string, error) { return s.AvatarUpload(ctx, -7) }},
		{"video-cover-0", func(ctx context.Context) (string, string, error) { return s.VideoCover(ctx, 0) }},
		{"feed-group-cover-viewer", func(ctx context.Context) (string, string, error) { return s.GroupCover(ctx, "viewer") }},
	} {
		dest, id, err := tc.send(t.Context())
		want := fmt.Sprintf("%s-%s-%d", tc.prefix, hex.EncodeToString(raw[16*i:16*(i+1)]), clock.moment.UnixMilli())
		if err != nil || dest != "destination" || id != want || plan.name != want || journal.start.ID != want || !journal.start.Expires.Equal(clock.moment.Add(660*time.Second)) {
			t.Fatal("unexpected reserved ticket", id, journal.start, err)
		}
	}
	last := journal.start.ID
	if dest, id, e := s.VideoCover(t.Context(), 1); e == nil || dest != "" || id != "" || plan.calls != 3 || journal.start.ID != last {
		t.Fatal("incomplete entropy reached signer or journal", e)
	}
}

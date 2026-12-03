package publicdetail

import "testing"

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }
func TestSourceFencingAndCohortAreRequiredBeforeSharing(t *testing.T) {
	for _, cfg := range []section{{}, {"VIDEO_DETAIL_MODE": "direct", "VIDEO_DETAIL_WRITER_EPOCH": "one"}, {"VIDEO_DETAIL_MODE": "l1"}, {"VIDEO_DETAIL_MODE": "flight", "VIDEO_DETAIL_PERCENT": "0", "VIDEO_DETAIL_WRITER_EPOCH": "one"}} {
		chosen, err := Load(t.Context(), cfg)
		if err != nil || chosen.Selected(41) {
			t.Fatal(chosen, err)
		}
	}
	for _, cfg := range []section{{"VIDEO_DETAIL_MODE": "bad"}, {"VIDEO_DETAIL_MODE": "shadow", "VIDEO_DETAIL_WRITER_EPOCH": "one", "VIDEO_DETAIL_PERCENT": "101"}, {"VIDEO_DETAIL_MODE": "l1", "VIDEO_DETAIL_WRITER_EPOCH": "https://host/private"}} {
		if _, err := Load(t.Context(), cfg); err == nil {
			t.Fatal("invalid settings accepted")
		}
	}
	c, err := Load(t.Context(), section{"VIDEO_DETAIL_MODE": "l1", "VIDEO_DETAIL_WRITER_EPOCH": "one", "VIDEO_DETAIL_PERCENT": "20"})
	if err != nil {
		t.Fatal(err)
	}
	samples := 0
	for id := int64(1); id <= 10000; id++ {
		if c.Selected(id) {
			samples++
		}
	}
	if samples < 1800 || samples > 2200 || c.Selected(0) || c.Selected(-1) || c.Selected(1<<53) {
		t.Fatal("invalid rollout bucket", samples)
	}
}

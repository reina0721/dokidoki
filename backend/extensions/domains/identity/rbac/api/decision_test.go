package api

import "testing"

func TestUIDZeroAndAbsentRemainDistinct(t *testing.T) {
	uid := int64(0)
	s := Subject{UID: &uid}
	if *s.UID != 0 || s.UUID != "" || (Subject{}).UID != nil {
		t.Fatal("ambiguous subject")
	}
}

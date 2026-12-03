package api

import (
	"testing"
	"time"
)

func TestReservationRequiresFactsAndKeepsUnknownSizeAndExpiryOptional(t *testing.T) {
	now := time.Unix(1000, 0)
	stream := Reservation{ID: "local-generation", Owner: "u1", Purpose: "video-stream", Created: now}
	if !stream.Valid() {
		t.Fatal("uncorrelated stream was rejected")
	}
	for _, change := range []func(*Reservation){
		func(r *Reservation) { r.ID = "" }, func(r *Reservation) { r.Owner = "" }, func(r *Reservation) { r.Purpose = "" },
		func(r *Reservation) { r.Created = time.Time{} }, func(r *Reservation) { r.Expires = now }, func(r *Reservation) { n := int64(-1); r.DeclaredBytes = &n },
	} {
		bad := stream
		change(&bad)
		if bad.Valid() {
			t.Fatal("invalid reservation accepted")
		}
	}
	n := int64(0)
	stream.DeclaredBytes = &n
	stream.Expires = now.Add(time.Second)
	if !stream.Valid() {
		t.Fatal("zero declared length or future expiry lost")
	}
}

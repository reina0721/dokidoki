package compat_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func verifyMailRegistration(t *testing.T, client *http.Client, base string, sink *state.MailCapture) {
	t.Helper()
	var replies [2]struct {
		Success bool `json:"success"`
		Cooling bool `json:"isCoolingDown"`
	}
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() {
			payload := strings.NewReader(`{"email":"parallel@example.test","exclusiveBusinessName":"registration"}`)
			resp, err := client.Post(base+"/user/sendGeneralEmailVerificationCode", "application/json", payload)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if err := json.NewDecoder(resp.Body).Decode(&replies[i]); err != nil || resp.StatusCode != http.StatusOK {
				t.Errorf("send code returned %d: %v", resp.StatusCode, err)
			}
		})
	}
	wg.Wait()
	if replies[0].Success == replies[1].Success || replies[0].Cooling == replies[1].Cooling || sink.Count.Load() != 1 {
		t.Fatalf("parallel requests returned %+v, deliveries=%d", replies, sink.Count.Load())
	}
}

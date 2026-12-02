package http

import (
	"encoding/json"
	"testing"
)

func TestAccountReplyOmitsAbsentValuesAndRetainsFalseProof(t *testing.T) {
	f := false
	out, err := json.Marshal(Reply{Success: true, Message: "ok", TokenOK: &f})
	if err != nil || string(out) != `{"success":true,"message":"ok","userTokenOk":false}` {
		t.Fatal(string(out), err)
	}
}

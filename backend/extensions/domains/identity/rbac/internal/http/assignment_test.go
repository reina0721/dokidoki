package endpoint

import (
	"encoding/json"
	"testing"
)

func TestDeleteShowsFalseAssignment(t *testing.T) {
	b, err := json.Marshal(Response{IsAssigned: new(false)})
	if err != nil || string(b) != `{"success":false,"message":"","isAssigned":false}` {
		t.Fatal(string(b), err)
	}
}

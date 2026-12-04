package httpapi

import (
	"encoding/json"
	"testing"
)

func TestHistoricalTagIDForms(t *testing.T) {
	for _, tt := range []struct {
		raw, want string
		bad       bool
	}{
		{`null`, "", false}, {`""`, "000000000000000000000000", false}, {`"ABcd0123456789abcd012345"`, "abcd0123456789abcd012345", false}, {`{"$oid":"abcdef0123456789abcdef01"}`, "abcdef0123456789abcdef01", false}, {`{"$oid":""}`, "", true}, {`{"$oid":null}`, "", true}, {`123456789012`, "313233343536373839303132", false}, {`"1234567890"`, "", true}, {`[]`, "", true}, {`"abcdef0123456789abcdef0g"`, "", true}, {`"\u0061bcdef0123456789abcdef01"`, "", true},
	} {
		var got objectID
		err := json.Unmarshal([]byte(tt.raw), &got)
		if (err != nil) != tt.bad || err == nil && string(got) != tt.want {
			t.Errorf("%s: %q, %v", tt.raw, got, err)
		}
	}
}

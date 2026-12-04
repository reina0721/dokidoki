package httpapi

import (
	"encoding/json"
	"testing"
)

func TestHistoricalTagIDForms(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		valid     bool
	}{
		{`null`, "", true}, {`""`, "000000000000000000000000", true}, {`"ABcd0123456789abcd012345"`, "abcd0123456789abcd012345", true},
		{`{"$oid":"abcdef0123456789abcdef01"}`, "abcdef0123456789abcdef01", true}, {`{"$oid":""}`, "", false}, {`{"$oid":null}`, "", false},
		{`123456789012`, "313233343536373839303132", true}, {`"1234567890"`, "", false}, {`[]`, "", false},
		{`"abcdef0123456789abcdef0g"`, "", false}, {`"\u0061bcdef0123456789abcdef01"`, "", false},
	} {
		var got objectID
		err := json.Unmarshal([]byte(tc.raw), &got)
		if (err == nil) != tc.valid || tc.valid && string(got) != tc.want {
			t.Errorf("input %s: got %q %v, want %q valid=%v", tc.raw, got, err, tc.want, tc.valid)
		}
	}
}

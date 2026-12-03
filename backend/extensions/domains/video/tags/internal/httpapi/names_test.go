package httpapi

import (
	"encoding/json"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestHistoricalTagIDForms(t *testing.T) {
	for _, input := range []string{`null`, `""`, `"ABcd0123456789abcd012345"`, `{"$oid":"abcdef0123456789abcdef01"}`, `{"$oid":""}`, `{"$oid":null}`, `123456789012`, `"1234567890"`, `[]`, `"abcdef0123456789abcdef0g"`, `"\u0061bcdef0123456789abcdef01"`} {
		var old bson.ObjectID
		var got objectID
		wantErr := json.Unmarshal([]byte(input), &old)
		err := json.Unmarshal([]byte(input), &got)
		want := old.Hex()
		if input == "null" {
			want = ""
		}
		if (err == nil) != (wantErr == nil) || err == nil && string(got) != want {
			t.Errorf("input %s: got %q %v, historical %q %v", input, got, err, want, wantErr)
		}
	}
}

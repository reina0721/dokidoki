package persistence

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Every dynamic value obtainable from the read capability must be driver-free.
func assertNeutralRead(t *testing.T, value any) {
	t.Helper()
	switch v := value.(type) {
	case map[string]any:
		for _, child := range v {
			assertNeutralRead(t, child)
		}
	case []any:
		for _, child := range v {
			assertNeutralRead(t, child)
		}
	case nil, bool, int, int32, int64, float64, string, []byte, time.Time, json.RawMessage:
	default:
		t.Fatalf("unexpected public read type %T", value)
	}
}

func TestStoredReadValuesPreserveJSONAndPrecision(t *testing.T) {
	id := bson.NewObjectID()
	decimal, err := bson.ParseDecimal128("12345678901234567890.012300")
	if err != nil {
		t.Fatal(err)
	}
	source := map[string]any{
		"_id": id, "nested": bson.A{bson.M{"zero": bson.NilObjectID, "null": nil, "integer": int64(9007199254740993)}},
		"emptyObject": bson.M{}, "nilObject": bson.M(nil), "emptyArray": bson.A{}, "nilArray": bson.A(nil),
		"negativeDate": bson.DateTime(-877), "trailingZeroDate": bson.DateTime(120), "decimal": decimal,
		"binary": bson.Binary{Subtype: 128, Data: []byte{1, 2}}, "regex": bson.Regex{Pattern: "<old>", Options: "i"},
		"pointer": bson.DBPointer{DB: "legacy", Pointer: id}, "timestamp": bson.Timestamp{T: 8, I: 3},
		"scope": bson.CodeWithScope{Code: "code", Scope: bson.D{{Key: "second", Value: id}, {Key: "first", Value: 2}}},
		"min":   bson.MinKey{}, "max": bson.MaxKey{}, "undefined": bson.Undefined{}, "typedNull": bson.Null{},
		"javascript": bson.JavaScript("<code>"), "symbol": bson.Symbol("sym"),
	}
	wire, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	result := readDocument(source, false)
	assertNeutralRead(t, result)
	got, err := json.Marshal(result)
	if err != nil || !bytes.Equal(got, wire) {
		t.Fatalf("stored document JSON changed: %s, want %s (%v)", got, wire, err)
	}
	if _, exists := result["id"]; exists {
		t.Fatal("unexpected virtual id in ordinary read")
	}
	if _, err := json.Marshal(readValue(bson.D{{Key: "v", Value: math.NaN()}}, false)); err == nil {
		t.Fatal("an unencodable historical document became a successful JSON response")
	}
}

func TestTagReadVirtualIDsRequireStoredObjectID(t *testing.T) {
	real := bson.NewObjectID()
	result := readDocument(map[string]any{"_id": real, "nested": bson.A{
		bson.M{"_id": bson.NilObjectID, "id": nil}, bson.M{"_id": real, "id": int32(0)},
		bson.M{"_id": real, "id": false}, bson.M{"_id": real, "id": ""}, bson.M{"_id": real.Hex()}, bson.M{},
	}}, true)
	assertNeutralRead(t, result)
	if result["id"] != real.Hex() {
		t.Fatal(result)
	}
	children := result["nested"].([]any)
	for i, want := range []any{bson.NilObjectID.Hex(), int32(0), false, ""} {
		if got := children[i].(map[string]any)["id"]; got != want {
			t.Fatalf("child %d id = %#v, want %#v", i, got, want)
		}
	}
	for _, child := range children[4:] {
		if _, exists := child.(map[string]any)["id"]; exists {
			t.Fatalf("unexpected virtual id: %#v", child)
		}
	}
}

type privateMarshalCause struct{}

func (privateMarshalCause) Error() string { panic("formatted private stored value") }

type cannotMarshal struct{}

func (cannotMarshal) MarshalJSON() ([]byte, error) { return nil, privateMarshalCause{} }

func TestInvalidReadJSONPreservesEncodingFailureWithoutFormattingStoredCause(t *testing.T) {
	value := readValue(bson.D{{Key: "private-field", Value: cannotMarshal{}}}, false)
	if _, err := json.Marshal(value); err == nil || !strings.Contains(err.Error(), "invalid stored video JSON") || strings.Contains(err.Error(), "private") {
		t.Fatal("unexpected encoding projection for invalid historical field")
	}
}

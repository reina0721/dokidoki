package persistence

import (
	"encoding/json"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func readDocument(doc map[string]any, virtualIDs bool) map[string]any {
	if id, ok := doc["_id"].(bson.ObjectID); virtualIDs && ok && doc["id"] == nil {
		doc["id"] = id.Hex()
	}
	for key, value := range doc {
		doc[key] = readValue(value, virtualIDs)
	}
	return doc
}

func readValue(value any, virtualIDs bool) any {
	switch v := value.(type) {
	case bson.M:
		return readDocument(v, virtualIDs)
	case bson.A:
		for i, child := range v {
			v[i] = readValue(child, virtualIDs)
		}
		return []any(v)
	case bson.ObjectID:
		return v.Hex()
	case bson.DateTime:
		return v.Time().UTC()
	case bson.Decimal128:
		return v.String()
	case bson.Symbol:
		return string(v)
	case bson.JavaScript:
		return string(v)
	case bson.D, bson.Binary, bson.Regex, bson.DBPointer, bson.CodeWithScope,
		bson.Timestamp, bson.Null, bson.Undefined, bson.MinKey, bson.MaxKey:
		// Historical BSON values have distinct JSON shapes, including ordered
		// documents and legacy binary subtypes. Preserve their original encoding.
		data, err := json.Marshal(v)
		if err != nil {
			return invalidReadJSON{}
		}
		return json.RawMessage(data)
	default:
		return value
	}
}

// Keep JSON encoding errors at the response boundary as with the stored value.
type invalidReadJSON struct{}

func (invalidReadJSON) MarshalJSON() ([]byte, error) {
	return nil, errors.New("invalid stored video JSON")
}

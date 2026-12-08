package driver

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var timeType = reflect.TypeFor[time.Time]()

// DocToBSON encodes a canonical datastore.Document into a deterministic bson.D.
func DocToBSON(doc datastore.Document) (bson.D, error) {
	if doc == nil {
		return bson.D{}, nil
	}
	keys := slices.Sorted(maps.Keys(doc))
	out := make(bson.D, 0, len(keys))
	for _, k := range keys {
		val, err := GoValToBSON(doc[k])
		if err != nil {
			return nil, err
		}
		out = append(out, bson.E{Key: k, Value: val})
	}
	return out, nil
}

// GoValToBSON converts any Go value accepted by datastore filters, mutations, or
// documents into a BSON-compatible representation while honoring `store:` struct tags.
func GoValToBSON(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case bool, string, float64, int64:
		return x, nil
	case int:
		return int64(x), nil
	case int8:
		return int64(x), nil
	case int16:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case uint:
		if uint64(x) <= math.MaxInt64 {
			return int64(x), nil
		}
		return float64(x), nil
	case uint8:
		return int64(x), nil
	case uint16:
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint64:
		if x <= math.MaxInt64 {
			return int64(x), nil
		}
		return float64(x), nil
	case float32:
		return float64(x), nil
	case time.Time:
		return x.UTC(), nil
	case *time.Time:
		if x == nil {
			return nil, nil
		}
		return x.UTC(), nil
	case []byte:
		if x == nil {
			return nil, nil
		}
		return bson.Binary{Subtype: 0, Data: append([]byte(nil), x...)}, nil
	case datastore.Document:
		return DocToBSON(x)
	case map[string]any:
		if x == nil {
			return nil, nil
		}
		return DocToBSON(datastore.Document(x))
	case []any:
		if x == nil {
			return nil, nil
		}
		out := make(bson.A, len(x))
		for i, elem := range x {
			bv, err := GoValToBSON(elem)
			if err != nil {
				return nil, err
			}
			out[i] = bv
		}
		return out, nil
	case bson.D, bson.M, bson.A, bson.Binary, bson.DateTime, bson.ObjectID, bson.Regex:
		return x, nil
	}

	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil, nil
		}
		rv = rv.Elem()
	}
	if rv.Type() == timeType {
		return rv.Interface().(time.Time).UTC(), nil
	}

	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.String:
		return rv.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := rv.Uint()
		if u <= math.MaxInt64 {
			return int64(u), nil
		}
		return float64(u), nil
	case reflect.Float32, reflect.Float64:
		return rv.Float(), nil
	case reflect.Slice:
		if rv.IsNil() {
			return nil, nil
		}
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			cp := make([]byte, rv.Len())
			copy(cp, rv.Bytes())
			return bson.Binary{Subtype: 0, Data: cp}, nil
		}
		out := make(bson.A, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			bv, err := GoValToBSON(rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			out[i] = bv
		}
		return out, nil
	case reflect.Array:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			cp := make([]byte, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				cp[i] = byte(rv.Index(i).Uint())
			}
			return bson.Binary{Subtype: 0, Data: cp}, nil
		}
		out := make(bson.A, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			bv, err := GoValToBSON(rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			out[i] = bv
		}
		return out, nil
	case reflect.Map, reflect.Struct:
		doc, err := datastore.EncodeDoc(rv.Interface())
		if err != nil {
			return nil, err
		}
		return DocToBSON(doc)
	default:
		return nil, fmt.Errorf("%w: unsupported BSON value type %T", datastore.ErrInvalidQuery, v)
	}
}

// BSONToDoc converts a bson.D document into a canonical datastore.Document containing
// only standard Go types so zero BSON types escape the driver boundary.
func BSONToDoc(d bson.D) datastore.Document {
	out := make(datastore.Document, len(d))
	for _, elem := range d {
		out[elem.Key] = bsonValToGo(elem.Value)
	}
	return out
}

func bsonValToGo(v any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case bson.D:
		out := make(map[string]any, len(x))
		for _, elem := range x {
			out[elem.Key] = bsonValToGo(elem.Value)
		}
		return out
	case bson.M:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = bsonValToGo(val)
		}
		return out
	case bson.A:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = bsonValToGo(val)
		}
		return out
	case bson.ObjectID:
		return x.Hex()
	case bson.DateTime:
		return x.Time().UTC()
	case bson.Binary:
		return append([]byte(nil), x.Data...)
	case bson.Decimal128:
		s := x.String()
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
		return s
	case bson.Timestamp:
		return time.Unix(int64(x.T), 0).UTC()
	case bson.Regex:
		return x.Pattern
	case bson.Symbol:
		return string(x)
	case bson.JavaScript:
		return string(x)
	case bson.CodeWithScope:
		return string(x.Code)
	case bson.Null, bson.Undefined, bson.MinKey, bson.MaxKey:
		return nil
	case bson.Raw:
		var doc bson.D
		if err := bson.Unmarshal(x, &doc); err == nil {
			return map[string]any(BSONToDoc(doc))
		}
		return append([]byte(nil), x...)
	case bson.RawValue:
		var decoded any
		if err := x.Unmarshal(&decoded); err == nil {
			return bsonValToGo(decoded)
		}
		return nil
	case int32:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	case float32:
		return float64(x)
	case float64:
		return x
	case bool:
		return x
	case string:
		return x
	case time.Time:
		return x.UTC()
	case []byte:
		return append([]byte(nil), x...)
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = bsonValToGo(val)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = bsonValToGo(val)
		}
		return out
	case datastore.Document:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = bsonValToGo(val)
		}
		return out
	default:
		return x
	}
}

func encodeDocForInsert(v any) (bson.D, error) {
	doc, err := datastore.EncodeDoc(v)
	if err != nil {
		return nil, err
	}
	datastore.EnsureDocID(doc, "_id")
	return DocToBSON(doc)
}

func encodeDocForReplace(v any) (bson.D, error) {
	doc, err := datastore.EncodeDoc(v)
	if err != nil {
		return nil, err
	}
	return DocToBSON(doc)
}

func mapMongoErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return datastore.ErrNotFound
	}
	if mongo.IsDuplicateKeyError(err) {
		return fmt.Errorf("%w: %w", datastore.ErrDuplicateKey, err)
	}
	if mongo.IsNetworkError(err) {
		return fmt.Errorf("%w: %w", datastore.ErrUnavailable, err)
	}
	return err
}

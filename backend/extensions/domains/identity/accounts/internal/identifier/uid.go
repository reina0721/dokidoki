package identifier

import (
	"math"
	"reflect"
)

const MaxUID int64 = 1<<53 - 1

// UID checks the positive integral account numbers representable in JSON.
func UID(field reflect.Value) bool {
	if field.Kind() != reflect.Float32 && field.Kind() != reflect.Float64 {
		return false
	}
	id := field.Float()
	return id > 0 && id <= float64(MaxUID) && math.Trunc(id) == id
}

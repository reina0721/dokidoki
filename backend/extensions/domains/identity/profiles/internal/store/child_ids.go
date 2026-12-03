package store

import "go.mongodb.org/mongo-driver/v2/bson"

func storedPatch(patch map[string]any, create bool) (map[string]any, error) {
	stored := map[string]any{}
	for k, v := range patch {
		list, ok := v.([]map[string]any)
		if !ok {
			stored[k] = v
			continue
		}
		children := make([]map[string]any, 0, len(list))
		for _, child := range list {
			copy := map[string]any{}
			for k, v := range child {
				copy[k] = v
			}
			if text, ok := copy["_id"].(string); ok {
				value, err := bson.ObjectIDFromHex(text)
				if err != nil {
					return nil, err
				}
				copy["_id"] = value
			} else if _, ok := copy["_id"]; create && !ok {
				copy["_id"] = bson.NewObjectID()
			}
			children = append(children, copy)
		}
		stored[k] = children
	}
	return stored, nil
}

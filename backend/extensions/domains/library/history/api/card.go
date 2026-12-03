package api

import "encoding/json"

// Card is the fixed history search projection. Individual stored fields can be
// absent or explicitly null; legacy numeric and identifier encodings are retained.
type Card = struct {
	ObjectID    json.RawMessage `json:"_id,omitempty"`
	Anchor      json.RawMessage `json:"anchor,omitempty"`
	Category    json.RawMessage `json:"category,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
	Duration    json.RawMessage `json:"duration,omitempty"`
	ID          json.RawMessage `json:"id,omitempty"`
	Image       json.RawMessage `json:"image,omitempty"`
	LastUpdated json.RawMessage `json:"lastUpdateDateTime,omitempty"`
	Title       json.RawMessage `json:"title,omitempty"`
	UID         json.RawMessage `json:"uid,omitempty"`
	UploadDate  json.RawMessage `json:"uploadDate,omitempty"`
	Uploader    json.RawMessage `json:"uploader,omitempty"`
	UploaderID  json.RawMessage `json:"uploaderId,omitempty"`
	VideoID     json.RawMessage `json:"videoId,omitempty"`
	Watched     json.RawMessage `json:"watchedCount,omitempty"`
}

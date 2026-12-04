package api

import "encoding/json"

// Card is the fixed history search projection. Individual stored fields can be
// absent or explicitly null; legacy numeric and identifier encodings are retained.
type Card = struct {
	RecordID    json.RawMessage
	Anchor      json.RawMessage
	Category    json.RawMessage
	Description json.RawMessage
	Duration    json.RawMessage
	ID          json.RawMessage
	Image       json.RawMessage
	LastUpdated json.RawMessage
	Title       json.RawMessage
	UID         json.RawMessage
	UploadDate  json.RawMessage
	Uploader    json.RawMessage
	UploaderID  json.RawMessage
	VideoID     json.RawMessage
	Watched     json.RawMessage
}

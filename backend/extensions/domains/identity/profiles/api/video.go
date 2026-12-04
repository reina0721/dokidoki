package api

// VideoSource names the registered public profile projections consumed by video reads.
type VideoSource interface {
	VideoDetailSourceV1() string
	VideoAuthorSourceV1() string
}

// VideoTagPayload serves the historical tag-search uploader response.
type VideoTagPayload interface{ VideoTagPayloadSourceV1() string }

package httpapi

type Reply struct {
	Success           bool              `json:"success"`
	Message           string            `json:"message"`
	VideoComment      map[string]any    `json:"videoComment,omitempty"`
	VideoCommentList  *[]map[string]any `json:"videoCommentList,omitempty"`
	VideoCommentCount *int64            `json:"videoCommentCount,omitempty"`
}

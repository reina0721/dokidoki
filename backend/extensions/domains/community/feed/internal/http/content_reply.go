package httpapi

type FeedReply struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	IsLonely any    `json:"isLonely,omitempty"`
	Result   any    `json:"result,omitempty"`
}
type FeedContent struct {
	Count   int64            `json:"count"`
	Content []map[string]any `json:"content"`
}

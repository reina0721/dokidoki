package http

type BlockListReply struct {
	Success        bool              `json:"success"`
	Message        string            `json:"message"`
	BlocklistCount *int64            `json:"blocklistCount,omitempty"`
	Result         *[]map[string]any `json:"result,omitempty"`
}

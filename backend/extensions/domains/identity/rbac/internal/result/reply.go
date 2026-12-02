package result

type Reply struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	Result     any    `json:"result,omitempty"`
	Count      *int64 `json:"count,omitempty"`
	IsAssigned *bool  `json:"isAssigned,omitempty"`
}

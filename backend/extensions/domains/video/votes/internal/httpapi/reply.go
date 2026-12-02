package httpapi

type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Up      *int64 `json:"videoUpvoteCount,omitempty"`
	Down    *int64 `json:"videoDownvoteCount,omitempty"`
}

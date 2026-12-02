package result

import "github.com/reina0721/dokidoki/backend/contracts/infra/audit"

type Reply struct {
	Disposition audit.Outcome `json:"-"`
	Success     bool          `json:"success"`
	Message     string        `json:"message"`
	Result      any           `json:"result,omitempty"`
	Count       *int64        `json:"count,omitempty"`
	IsAssigned  *bool         `json:"isAssigned,omitempty"`
}

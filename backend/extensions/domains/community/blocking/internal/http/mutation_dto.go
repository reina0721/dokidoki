package http

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type BlockWriteResult struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	UnsafeRegex *bool  `json:"unsafeRegex,omitempty"`
}
type BlockWriteInput = rules.BlockWriteInput

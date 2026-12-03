package list

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type BlockListQuery struct {
	Type           rules.BlockKind
	Page, PageSize int64
}

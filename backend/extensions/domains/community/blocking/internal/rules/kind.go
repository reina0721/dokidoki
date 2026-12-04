package rules

import "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"

type BlockKind = api.BlockKind

const (
	BlockUser    BlockKind = "block"
	BlockHide    BlockKind = "hide"
	BlockTag     BlockKind = "tag"
	BlockKeyword BlockKind = "keyword"
	BlockRegex   BlockKind = "regex"
)

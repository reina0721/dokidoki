package rules

type BlockKind string

const (
	BlockUser    BlockKind = "block"
	BlockHide    BlockKind = "hide"
	BlockTag     BlockKind = "tag"
	BlockKeyword BlockKind = "keyword"
	BlockRegex   BlockKind = "regex"
)

package api

type BlockKind string
type BlockMutation struct {
	Kind            BlockKind
	Remove          bool
	TargetUID       float64
	Value           string
	MaxBeforeInsert int64
}

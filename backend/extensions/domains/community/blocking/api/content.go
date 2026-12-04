package api

import "context"

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}
type ContentPolicy interface {
	CompileContentText(RuleSet) (func(author, text *string) (visible bool, err error), error)
	ForHint(context.Context, int64, string) (RuleSet, error)
	ForSession(context.Context, string, string) (RuleSet, error)
}

// Relations describes the current viewer's effective relationship with a target.
type Relations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// Package contentfilter defines vendor-neutral contracts for tiered sensitive
// word and variant matching across UGC write paths.
package contentfilter

import "context"

// Action specifies the moderation policy applied when a rule matches.
type Action string

const (
	ActionAllow          Action = "allow"
	ActionMask           Action = "mask"
	ActionPostThenReview Action = "post_then_review"
	ActionSilentQueue    Action = "silent_queue"
	ActionReject         Action = "reject"
)

// Severity orders actions from least to most restrictive.
func (a Action) Severity() int {
	switch a {
	case ActionMask:
		return 1
	case ActionPostThenReview:
		return 2
	case ActionSilentQueue:
		return 3
	case ActionReject:
		return 4
	default:
		return 0
	}
}

// Rule describes one sensitive term or phrase with its configured action tier.
type Rule struct {
	ID          string `json:"id"`
	Word        string `json:"word"`
	Action      Action `json:"action"`
	Category    string `json:"category,omitempty"`
	Replacement string `json:"replacement,omitempty"`
}

// Decision captures the aggregate outcome of scanning text against all active rules.
type Decision struct {
	Action       Action   `json:"action"`
	Sanitized    string   `json:"sanitized"`
	MatchedWords []string `json:"matchedWords,omitempty"`
	Categories   []string `json:"categories,omitempty"`
}

// Checker evaluates UGC text against the current compiled rule snapshot ("contentfilter.checker@1").
type Checker interface {
	Check(ctx context.Context, text string) Decision
}

// Reloader hot-swaps the compiled rule snapshot atomically ("contentfilter.reloader@1").
type Reloader interface {
	Reload(rules []Rule)
}

// Check is a nil-safe helper returning ActionAllow with unchanged text when c is nil.
func Check(ctx context.Context, c Checker, text string) Decision {
	if c == nil || text == "" {
		return Decision{Action: ActionAllow, Sanitized: text}
	}
	return c.Check(ctx, text)
}

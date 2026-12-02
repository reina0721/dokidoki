package pattern

import (
	"github.com/dlclark/regexp2/v2/syntax"
	"strings"
)

type Classifier struct{}

func (Classifier) Classify(pattern string) (valid, safe bool) {
	if _, err := syntax.Parse(pattern, syntax.ParseOptions{RegexOptions: syntax.ECMAScript}); err != nil {
		return false, false
	}
	if !strings.ContainsAny(pattern, "()?+*{") {
		return true, true
	}
	return repetitions(pattern)
}

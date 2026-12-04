package visibility

import (
	"errors"
	"github.com/dlclark/regexp2/v2"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"strings"
	"time"
)

// CompileContentText prepares the case-insensitive keyword and expression groups
// once per personalized listing. Authors without a value remain distinguishable.
func (Policy) CompileContentText(r api.RuleSet) (func(*string, *string) (bool, error), error) {
	authors := make(map[string]bool, len(r.Authors))
	blockUnkeyed := false
	var patterns []*regexp2.Regexp
	compile := func(s string) error {
		p, e := regexp2.Compile(s, regexp2.IgnoreCase)
		if e != nil {
			return e
		}
		p.MatchTimeout = 100 * time.Millisecond
		patterns = append(patterns, p)
		return nil
	}
	if r.Viewer != "" {
		for _, who := range r.Authors {
			if who == nil {
				blockUnkeyed = true
			} else {
				authors[*who] = true
			}
		}
		if len(r.Keywords) > 0 {
			if e := compile(strings.Join(r.Keywords, "|")); e != nil {
				return nil, e
			}
		}
		for _, s := range r.Expressions {
			if s == nil {
				return nil, errors.New("missing block expression")
			}
			if e := compile(*s); e != nil {
				return nil, e
			}
		}
	}
	return func(author, text *string) (bool, error) {
		if (author == nil && blockUnkeyed) || (author != nil && authors[*author]) {
			return false, nil
		}
		if text != nil {
			for _, p := range patterns {
				hit, e := p.MatchString(*text)
				if e != nil {
					return false, e
				}
				if hit {
					return false, nil
				}
			}
		}
		return true, nil
	}, nil
}

package visibility

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type contentBlockRules struct {
	authors  bson.A
	tags     []float64
	keywords []string
	regexes  bson.A
}

// Stored tag values may have a signed decimal integer prefix; invalid numbers
// retain their BSON NaN semantics instead of being confused with tag ID zero.
var tagPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func (r *contentBlockRules) add(kind rules.BlockKind, value *string) error {
	var raw any
	if value != nil {
		raw = *value
	}
	switch kind {
	case rules.BlockUser, rules.BlockHide:
		r.authors = append(r.authors, raw)
	case rules.BlockKeyword:
		if value == nil {
			return errors.New("block keyword is missing a text value")
		}
		r.keywords = append(r.keywords, regexp.QuoteMeta(*value))
	case rules.BlockRegex:
		r.regexes = append(r.regexes, raw)
	case rules.BlockTag:
		tag := float64(-1)
		if value != nil {
			n, err := strconv.ParseFloat(tagPrefix.FindString(strings.TrimSpace(*value)), 64)
			if err != nil {
				n = math.NaN()
			}
			tag = n
		}
		r.tags = append(r.tags, tag)
	}
	return nil
}

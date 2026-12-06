package engine

import (
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

const maxHeteronymCombos = 8

// BuildPinyin derives space-separated full pinyin, joined full pinyin, and
// pinyin initials for Han characters in title and tags (including bounded
// heteronym expansions such as 音乐 -> yinyue/yinle).
func BuildPinyin(title string, tags []string) string {
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	args.Heteronym = true

	seen := map[string]bool{}
	var tokens []string
	add := func(tok string) {
		tok = strings.ToLower(strings.TrimSpace(tok))
		if tok == "" || seen[tok] {
			return
		}
		seen[tok] = true
		tokens = append(tokens, tok)
	}

	collect := func(input string) {
		var hanRun []rune
		flush := func() {
			if len(hanRun) == 0 {
				return
			}
			matrix := pinyin.Pinyin(string(hanRun), args)
			if len(matrix) > 0 {
				joined := []string{""}
				initials := []string{""}
				for _, alts := range matrix {
					uniq := uniqueNonEmpty(alts)
					if len(uniq) == 0 {
						continue
					}
					for _, syl := range uniq {
						add(syl)
					}
					joined = expandCombos(joined, uniq, false)
					initials = expandCombos(initials, uniq, true)
				}
				for _, j := range joined {
					if j != "" {
						add(j)
					}
				}
				for _, ini := range initials {
					if len(ini) > 1 {
						add(ini)
					}
				}
			}
			hanRun = hanRun[:0]
		}
		for _, r := range input {
			if unicode.Is(unicode.Han, r) {
				hanRun = append(hanRun, r)
			} else {
				flush()
			}
		}
		flush()
	}

	collect(title)
	for _, tag := range tags {
		collect(tag)
	}

	return strings.Join(tokens, " ")
}

func uniqueNonEmpty(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func expandCombos(prefixes, syllables []string, initialOnly bool) []string {
	out := make([]string, 0, min(len(prefixes)*len(syllables), maxHeteronymCombos))
	seen := make(map[string]bool, maxHeteronymCombos)
	for _, p := range prefixes {
		for _, syl := range syllables {
			part := syl
			if initialOnly {
				part = syl[:1]
			}
			next := p + part
			if seen[next] {
				continue
			}
			seen[next] = true
			out = append(out, next)
			if len(out) >= maxHeteronymCombos {
				return out
			}
		}
	}
	return out
}

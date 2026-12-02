package rules

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf16"
)

type BlockWriteInput struct {
	BlockUID *float64 `json:"blockUid"`
	HideUID  *float64 `json:"hideUid"`
	TagID    *float64 `json:"tagId"`
	Keyword  string   `json:"blockKeyword"`
	Regex    string   `json:"blockRegex"`
}

func blockWhitespace(c rune) bool {
	return c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r' ||
		c == '\ufeff' || c == '\u2028' || c == '\u2029' || unicode.Is(unicode.Zs, c)
}

func FitsBlockText(value string) bool {
	if len(value) > 120 {
		return false
	}
	units := 0
	for _, r := range value {
		units += utf16.RuneLen(r)
		if units > 30 {
			return false
		}
	}
	return true
}

func ValidBlockText(value string, keyword bool) bool {
	if !FitsBlockText(value) || strings.TrimFunc(value, blockWhitespace) == "" {
		return false
	}
	for _, c := range value {
		if keyword && !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
			c >= 0x4e00 && c <= 0x9fa5 || blockWhitespace(c) || strings.ContainsRune(".,!?@#$%&*()_+-=/[]{}|;:'\"`~<>", c)) {
			return false
		}
	}
	return true
}

func blockNumber(v *float64, fallback float64) float64 {
	if v == nil {
		return fallback
	}
	return *v
}

func Target(patterns Pattern, m *BlockMutation, in BlockWriteInput) (valid, safe bool) {
	switch m.Kind {
	case BlockUser:
		m.TargetUID = blockNumber(in.BlockUID, -1)
		return m.TargetUID != 0, true
	case BlockHide:
		m.TargetUID = blockNumber(in.HideUID, -1)
		return m.TargetUID != 0, true
	case BlockTag:
		var fallback float64
		if m.Remove {
			fallback = -1
		}
		n := blockNumber(in.TagID, fallback)
		value, err := json.Marshal(n)
		m.Value = string(value)
		return err == nil && n != 0, true
	case BlockKeyword:
		m.Value = in.Keyword
		if !ValidBlockText(m.Value, true) {
			return false, true
		}
		if m.Remove {
			return true, true
		}
		valid, safe := patterns.Classify(m.Value)
		return true, valid && safe
	case BlockRegex:
		m.Value = in.Regex
		if !ValidBlockText(m.Value, false) {
			return false, true
		}
		valid, safe := patterns.Classify(m.Value)
		return valid, m.Remove || safe
	}
	return false, true
}

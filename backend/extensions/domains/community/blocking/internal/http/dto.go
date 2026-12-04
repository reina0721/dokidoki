package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

type CreateBlockRequest struct {
	Kind      string `json:"kind"`
	Value     string `json:"value,omitempty"`
	TargetUID int64  `json:"targetUid,omitempty"`
	TagID     int64  `json:"tagId,omitempty"`
}

type BlockRuleData struct {
	RuleID         string `json:"ruleId"`
	Kind           string `json:"kind"`
	Value          string `json:"value,omitempty"`
	TargetUID      int64  `json:"targetUid,omitempty"`
	TargetUsername string `json:"targetUsername,omitempty"`
	TargetNickname string `json:"targetNickname,omitempty"`
	TargetAvatar   string `json:"targetAvatar,omitempty"`
	TagID          int64  `json:"tagId,omitempty"`
	TagName        string `json:"tagName,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toRuleData(r api.Rule) BlockRuleData {
	d := BlockRuleData{
		RuleID:         r.RuleID,
		Kind:           r.Kind,
		TargetUID:      r.TargetUID,
		TargetUsername: r.TargetUsername,
		TargetNickname: r.TargetNickname,
		TargetAvatar:   r.TargetAvatar,
		TagID:          r.TagID,
		TagName:        r.TagName,
		CreatedAt:      formatMillis(r.CreatedAt),
	}
	if r.Kind == api.KindKeyword || r.Kind == api.KindRegex {
		d.Value = r.Value
	}
	return d
}

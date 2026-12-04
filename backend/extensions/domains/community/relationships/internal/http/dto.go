package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

type StatsData struct {
	UID            int64 `json:"uid"`
	FollowingCount int64 `json:"followingCount"`
	FollowersCount int64 `json:"followersCount"`
	IsFollowing    bool  `json:"isFollowing"`
	IsFollowedBy   bool  `json:"isFollowedBy"`
}

type FollowStateData struct {
	UID       int64 `json:"uid"`
	Following bool  `json:"following"`
}

type RelationUserData struct {
	UID        int64  `json:"uid"`
	Username   string `json:"username,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
	Avatar     string `json:"avatar,omitempty"`
	Signature  string `json:"signature,omitempty"`
	FollowedAt string `json:"followedAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toUserData(u api.RelationUser) RelationUserData {
	return RelationUserData{
		UID:        u.UID,
		Username:   u.Username,
		Nickname:   u.Nickname,
		Avatar:     u.Avatar,
		Signature:  u.Signature,
		FollowedAt: formatMillis(u.FollowedAt),
	}
}

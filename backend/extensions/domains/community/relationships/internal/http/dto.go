package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

type followBody struct {
	RelationType string `json:"relationType"`
}

type switchRelationTypeBody struct {
	RelationType string `json:"relationType"`
}

type setAliasBody struct {
	Alias string `json:"alias"`
}

type StatsData struct {
	UID            int64  `json:"uid"`
	FollowingCount int64  `json:"followingCount"`
	FollowersCount int64  `json:"followersCount"`
	IsFollowing    bool   `json:"isFollowing"`
	IsFollowedBy   bool   `json:"isFollowedBy"`
	RelationType   string `json:"relationType,omitempty"`
	IsMutual       bool   `json:"isMutual"`
}

type FollowStateData struct {
	UID          int64  `json:"uid"`
	Following    bool   `json:"following"`
	RelationType string `json:"relationType,omitempty"`
}

type RelationUserData struct {
	UID          int64  `json:"uid"`
	Username     string `json:"username,omitempty"`
	Nickname     string `json:"nickname,omitempty"`
	Avatar       string `json:"avatar,omitempty"`
	Signature    string `json:"signature,omitempty"`
	FollowedAt   string `json:"followedAt,omitempty"`
	RelationType string `json:"relationType,omitempty"`
	Alias        string `json:"alias,omitempty"`
	IsMutual     bool   `json:"isMutual,omitempty"`
}

type AliasEntryData struct {
	UID       int64  `json:"uid"`
	Username  string `json:"username,omitempty"`
	Nickname  string `json:"nickname,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
	Signature string `json:"signature,omitempty"`
	Alias     string `json:"alias"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type MutualFollowsData struct {
	TargetUID  int64              `json:"targetUid"`
	TotalCount int64              `json:"totalCount"`
	Items      []RelationUserData `json:"items"`
}

type RecommendedPersonData struct {
	UID             int64              `json:"uid"`
	Username        string             `json:"username,omitempty"`
	Nickname        string             `json:"nickname,omitempty"`
	Avatar          string             `json:"avatar,omitempty"`
	Signature       string             `json:"signature,omitempty"`
	Score           float64            `json:"score"`
	CoFollowCount   int                `json:"coFollowCount"`
	MutualCount     int                `json:"mutualCount"`
	SampleFollowers []RelationUserData `json:"sampleFollowers,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toUserData(u api.RelationUser) RelationUserData {
	return RelationUserData{
		UID:          u.UID,
		Username:     u.Username,
		Nickname:     u.Nickname,
		Avatar:       u.Avatar,
		Signature:    u.Signature,
		FollowedAt:   formatMillis(u.FollowedAt),
		RelationType: u.RelationType,
		Alias:        u.Alias,
		IsMutual:     u.IsMutual,
	}
}

func toAliasData(a api.AliasEntry) AliasEntryData {
	return AliasEntryData{
		UID:       a.TargetUID,
		Username:  a.Username,
		Nickname:  a.Nickname,
		Avatar:    a.Avatar,
		Signature: a.Signature,
		Alias:     a.Alias,
		UpdatedAt: formatMillis(a.UpdatedAt),
	}
}

func toRecommendedData(p api.RecommendedPerson) RecommendedPersonData {
	var samples []RelationUserData
	if len(p.SampleFollowers) > 0 {
		samples = make([]RelationUserData, 0, len(p.SampleFollowers))
		for _, s := range p.SampleFollowers {
			samples = append(samples, toUserData(s))
		}
	}
	return RecommendedPersonData{
		UID:             p.UID,
		Username:        p.Username,
		Nickname:        p.Nickname,
		Avatar:          p.Avatar,
		Signature:       p.Signature,
		Score:           p.Score,
		CoFollowCount:   p.CoFollowCount,
		MutualCount:     p.MutualCount,
		SampleFollowers: samples,
	}
}

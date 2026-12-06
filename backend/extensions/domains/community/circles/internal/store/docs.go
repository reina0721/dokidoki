package store

import (
	"maps"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

type quizQuestionDoc struct {
	Prompt       string   `bson:"prompt"`
	Options      []string `bson:"options"`
	CorrectIndex int      `bson:"correctIndex"`
}

type rankTierDoc struct {
	Level  int    `bson:"level"`
	Title  string `bson:"title"`
	MinExp int64  `bson:"minExp"`
}

type circleDoc struct {
	CircleID          string            `bson:"circleId"`
	Slug              string            `bson:"slug"`
	Name              string            `bson:"name"`
	Description       string            `bson:"description"`
	Category          string            `bson:"category"`
	Icon              string            `bson:"icon,omitempty"`
	Banner            string            `bson:"banner,omitempty"`
	Rules             string            `bson:"rules,omitempty"`
	JoinMode          string            `bson:"joinMode"`
	QuizQuestions     []quizQuestionDoc `bson:"quizQuestions,omitempty"`
	QuizPassScore     int               `bson:"quizPassScore,omitempty"`
	ApplicationPrompt string            `bson:"applicationPrompt,omitempty"`
	RankLadder        []rankTierDoc     `bson:"rankLadder,omitempty"`
	Status            string            `bson:"status"`
	RejectReason      string            `bson:"rejectReason,omitempty"`
	OwnerAccountID    string            `bson:"ownerAccountId"`
	OwnerUID          int64             `bson:"ownerUid"`
	MemberCount       int64             `bson:"memberCount"`
	PostCount         int64             `bson:"postCount"`
	CreatedAt         int64             `bson:"createdAt"`
	UpdatedAt         int64             `bson:"updatedAt"`
}

type memberDoc struct {
	CircleID       string `bson:"circleId"`
	AccountID      string `bson:"accountId"`
	UID            int64  `bson:"uid"`
	Role           string `bson:"role"`
	Exp            int64  `bson:"exp"`
	RankLevel      int    `bson:"rankLevel"`
	RankTitle      string `bson:"rankTitle"`
	StreakDays     int    `bson:"streakDays"`
	TotalCheckins  int64  `bson:"totalCheckins"`
	LastCheckinDay string `bson:"lastCheckinDay,omitempty"`
	JoinedAt       int64  `bson:"joinedAt"`
	UpdatedAt      int64  `bson:"updatedAt"`
}

type joinRequestDoc struct {
	RequestID         string `bson:"requestId"`
	CircleID          string `bson:"circleId"`
	AccountID         string `bson:"accountId"`
	UID               int64  `bson:"uid"`
	Message           string `bson:"message"`
	Status            string `bson:"status"`
	ReviewNote        string `bson:"reviewNote,omitempty"`
	ReviewerAccountID string `bson:"reviewerAccountId,omitempty"`
	CreatedAt         int64  `bson:"createdAt"`
	ReviewedAt        int64  `bson:"reviewedAt,omitempty"`
}

type inviteDoc struct {
	InviteID         string `bson:"inviteId"`
	CircleID         string `bson:"circleId"`
	Code             string `bson:"code"`
	CreatorAccountID string `bson:"creatorAccountId"`
	CreatorUID       int64  `bson:"creatorUid"`
	Note             string `bson:"note,omitempty"`
	MaxUses          int    `bson:"maxUses"`
	UsedCount        int    `bson:"usedCount"`
	ExpiresAt        int64  `bson:"expiresAt,omitempty"`
	Revoked          bool   `bson:"revoked"`
	CreatedAt        int64  `bson:"createdAt"`
}

type templateFieldDoc struct {
	Key      string   `bson:"key"`
	Label    string   `bson:"label"`
	Type     string   `bson:"type"`
	Required bool     `bson:"required"`
	Options  []string `bson:"options,omitempty"`
	Pattern  string   `bson:"pattern,omitempty"`
}

type flairDoc struct {
	FlairID        string             `bson:"flairId"`
	CircleID       string             `bson:"circleId"`
	Name           string             `bson:"name"`
	Description    string             `bson:"description,omitempty"`
	Color          string             `bson:"color,omitempty"`
	SortOrder      int                `bson:"sortOrder"`
	TemplateFields []templateFieldDoc `bson:"templateFields,omitempty"`
	CreatedAt      int64              `bson:"createdAt"`
	UpdatedAt      int64              `bson:"updatedAt"`
}

type ipRegionDoc struct {
	CountryCode string `bson:"countryCode,omitempty"`
	RegionName  string `bson:"regionName,omitempty"`
}

type circlePostDoc struct {
	PostID          string            `bson:"postId"`
	CircleID        string            `bson:"circleId"`
	FlairID         string            `bson:"flairId,omitempty"`
	AuthorAccountID string            `bson:"authorAccountId"`
	AuthorUID       int64             `bson:"authorUid"`
	Title           string            `bson:"title"`
	Body            string            `bson:"body"`
	TemplateValues  map[string]string `bson:"templateValues,omitempty"`
	MediaKeys       []string          `bson:"mediaKeys,omitempty"`
	Status          string            `bson:"status"`
	Pinned          bool              `bson:"pinned"`
	Essence         bool              `bson:"essence"`
	EssenceCategory string            `bson:"essenceCategory,omitempty"`
	Locked          bool              `bson:"locked"`
	Flagged         bool              `bson:"flagged"`
	ReplyCount      int64             `bson:"replyCount"`
	LikeCount       int64             `bson:"likeCount"`
	ViewCount       int64             `bson:"viewCount"`
	HotScore        float64           `bson:"hotScore"`
	IPRegion        *ipRegionDoc      `bson:"ipRegion,omitempty"`
	LastRepliedAt   int64             `bson:"lastRepliedAt"`
	CreatedAt       int64             `bson:"createdAt"`
	UpdatedAt       int64             `bson:"updatedAt"`
}

type removedPostDoc struct {
	PostID       string        `bson:"postId"`
	CircleID     string        `bson:"circleId"`
	Snapshot     circlePostDoc `bson:"snapshot"`
	RemovedBy    string        `bson:"removedBy"`
	RemoveReason string        `bson:"removeReason,omitempty"`
	RemovedAt    int64         `bson:"removedAt"`
	MediaKeys    []string      `bson:"mediaKeys,omitempty"`
}

type circleBanDoc struct {
	BanID          string `bson:"banId"`
	CircleID       string `bson:"circleId"`
	AccountID      string `bson:"accountId"`
	UID            int64  `bson:"uid"`
	Kind           string `bson:"kind"`
	Reason         string `bson:"reason,omitempty"`
	ActorAccountID string `bson:"actorAccountId"`
	ActorUID       int64  `bson:"actorUid"`
	ExpiresAt      int64  `bson:"expiresAt,omitempty"`
	CreatedAt      int64  `bson:"createdAt"`
}

type modLogDoc struct {
	LogID          string `bson:"logId"`
	CircleID       string `bson:"circleId"`
	ActorAccountID string `bson:"actorAccountId"`
	ActorUID       int64  `bson:"actorUid"`
	Action         string `bson:"action"`
	TargetType     string `bson:"targetType"`
	TargetID       string `bson:"targetId"`
	TargetUID      int64  `bson:"targetUid,omitempty"`
	Reason         string `bson:"reason,omitempty"`
	Detail         string `bson:"detail,omitempty"`
	CreatedAt      int64  `bson:"createdAt"`
}

type checkinDoc struct {
	CircleID   string `bson:"circleId"`
	AccountID  string `bson:"accountId"`
	UID        int64  `bson:"uid"`
	DayKey     string `bson:"dayKey"`
	ExpAwarded int64  `bson:"expAwarded"`
	StreakDays int    `bson:"streakDays"`
	CreatedAt  int64  `bson:"createdAt"`
}

func toQuizQuestionDocs(in []api.QuizQuestion) []quizQuestionDoc {
	if len(in) == 0 {
		return nil
	}
	out := make([]quizQuestionDoc, len(in))
	for i, q := range in {
		out[i] = quizQuestionDoc{
			Prompt:       q.Prompt,
			Options:      slices.Clone(q.Options),
			CorrectIndex: q.CorrectIndex,
		}
	}
	return out
}

func fromQuizQuestionDocs(in []quizQuestionDoc) []api.QuizQuestion {
	if len(in) == 0 {
		return []api.QuizQuestion{}
	}
	out := make([]api.QuizQuestion, len(in))
	for i, q := range in {
		out[i] = api.QuizQuestion{
			Prompt:       q.Prompt,
			Options:      slices.Clone(q.Options),
			CorrectIndex: q.CorrectIndex,
		}
	}
	return out
}

func toRankTierDocs(in []api.RankTier) []rankTierDoc {
	if len(in) == 0 {
		return nil
	}
	out := make([]rankTierDoc, len(in))
	for i, t := range in {
		out[i] = rankTierDoc{Level: t.Level, Title: t.Title, MinExp: t.MinExp}
	}
	return out
}

func fromRankTierDocs(in []rankTierDoc) []api.RankTier {
	if len(in) == 0 {
		return nil
	}
	out := make([]api.RankTier, len(in))
	for i, t := range in {
		out[i] = api.RankTier{Level: t.Level, Title: t.Title, MinExp: t.MinExp}
	}
	return out
}

func toCircleDoc(c api.Circle) circleDoc {
	return circleDoc{
		CircleID:          c.CircleID,
		Slug:              c.Slug,
		Name:              c.Name,
		Description:       c.Description,
		Category:          c.Category,
		Icon:              c.Icon,
		Banner:            c.Banner,
		Rules:             c.Rules,
		JoinMode:          c.JoinMode,
		QuizQuestions:     toQuizQuestionDocs(c.QuizQuestions),
		QuizPassScore:     c.QuizPassScore,
		ApplicationPrompt: c.ApplicationPrompt,
		RankLadder:        toRankTierDocs(c.RankLadder),
		Status:            c.Status,
		RejectReason:      c.RejectReason,
		OwnerAccountID:    c.OwnerAccountID,
		OwnerUID:          c.OwnerUID,
		MemberCount:       c.MemberCount,
		PostCount:         c.PostCount,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
	}
}

func fromCircleDoc(d circleDoc) api.Circle {
	return api.Circle{
		CircleID:          d.CircleID,
		Slug:              d.Slug,
		Name:              d.Name,
		Description:       d.Description,
		Category:          d.Category,
		Icon:              d.Icon,
		Banner:            d.Banner,
		Rules:             d.Rules,
		JoinMode:          d.JoinMode,
		QuizQuestions:     fromQuizQuestionDocs(d.QuizQuestions),
		QuizPassScore:     d.QuizPassScore,
		ApplicationPrompt: d.ApplicationPrompt,
		RankLadder:        fromRankTierDocs(d.RankLadder),
		Status:            d.Status,
		RejectReason:      d.RejectReason,
		OwnerAccountID:    d.OwnerAccountID,
		OwnerUID:          d.OwnerUID,
		MemberCount:       d.MemberCount,
		PostCount:         d.PostCount,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
	}
}

func toMemberDoc(m api.Member) memberDoc {
	return memberDoc{
		CircleID:       m.CircleID,
		AccountID:      m.AccountID,
		UID:            m.UID,
		Role:           m.Role,
		Exp:            m.Exp,
		RankLevel:      m.RankLevel,
		RankTitle:      m.RankTitle,
		StreakDays:     m.StreakDays,
		TotalCheckins:  m.TotalCheckins,
		LastCheckinDay: m.LastCheckinDay,
		JoinedAt:       m.JoinedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}

func fromMemberDoc(d memberDoc) api.Member {
	return api.Member{
		CircleID:       d.CircleID,
		AccountID:      d.AccountID,
		UID:            d.UID,
		Role:           d.Role,
		Exp:            d.Exp,
		RankLevel:      d.RankLevel,
		RankTitle:      d.RankTitle,
		StreakDays:     d.StreakDays,
		TotalCheckins:  d.TotalCheckins,
		LastCheckinDay: d.LastCheckinDay,
		JoinedAt:       d.JoinedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

func fromJoinRequestDoc(d joinRequestDoc) api.JoinRequest {
	return api.JoinRequest{
		RequestID:         d.RequestID,
		CircleID:          d.CircleID,
		AccountID:         d.AccountID,
		UID:               d.UID,
		Message:           d.Message,
		Status:            d.Status,
		ReviewNote:        d.ReviewNote,
		ReviewerAccountID: d.ReviewerAccountID,
		CreatedAt:         d.CreatedAt,
		ReviewedAt:        d.ReviewedAt,
	}
}

func fromInviteDoc(d inviteDoc) api.Invite {
	return api.Invite{
		InviteID:         d.InviteID,
		CircleID:         d.CircleID,
		Code:             d.Code,
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		Note:             d.Note,
		MaxUses:          d.MaxUses,
		UsedCount:        d.UsedCount,
		ExpiresAt:        d.ExpiresAt,
		Revoked:          d.Revoked,
		CreatedAt:        d.CreatedAt,
	}
}

func toTemplateFieldDocs(in []api.TemplateField) []templateFieldDoc {
	if len(in) == 0 {
		return nil
	}
	out := make([]templateFieldDoc, len(in))
	for i, f := range in {
		out[i] = templateFieldDoc{
			Key:      f.Key,
			Label:    f.Label,
			Type:     f.Type,
			Required: f.Required,
			Options:  slices.Clone(f.Options),
			Pattern:  f.Pattern,
		}
	}
	return out
}

func fromTemplateFieldDocs(in []templateFieldDoc) []api.TemplateField {
	if len(in) == 0 {
		return []api.TemplateField{}
	}
	out := make([]api.TemplateField, len(in))
	for i, f := range in {
		out[i] = api.TemplateField{
			Key:      f.Key,
			Label:    f.Label,
			Type:     f.Type,
			Required: f.Required,
			Options:  slices.Clone(f.Options),
			Pattern:  f.Pattern,
		}
	}
	return out
}

func fromFlairDoc(d flairDoc) api.Flair {
	return api.Flair{
		FlairID:        d.FlairID,
		CircleID:       d.CircleID,
		Name:           d.Name,
		Description:    d.Description,
		Color:          d.Color,
		SortOrder:      d.SortOrder,
		TemplateFields: fromTemplateFieldDocs(d.TemplateFields),
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

func toPostDoc(p api.CirclePost) circlePostDoc {
	var ip *ipRegionDoc
	if p.IPRegion != nil {
		ip = &ipRegionDoc{
			CountryCode: p.IPRegion.CountryCode,
			RegionName:  p.IPRegion.RegionName,
		}
	}
	return circlePostDoc{
		PostID:          p.PostID,
		CircleID:        p.CircleID,
		FlairID:         p.FlairID,
		AuthorAccountID: p.AuthorAccountID,
		AuthorUID:       p.AuthorUID,
		Title:           p.Title,
		Body:            p.Body,
		TemplateValues:  maps.Clone(p.TemplateValues),
		MediaKeys:       slices.Clone(p.MediaKeys),
		Status:          p.Status,
		Pinned:          p.Pinned,
		Essence:         p.Essence,
		EssenceCategory: p.EssenceCategory,
		Locked:          p.Locked,
		Flagged:         p.Flagged,
		ReplyCount:      p.ReplyCount,
		LikeCount:       p.LikeCount,
		ViewCount:       p.ViewCount,
		HotScore:        p.HotScore,
		IPRegion:        ip,
		LastRepliedAt:   p.LastRepliedAt,
		CreatedAt:       p.CreatedAt,
		UpdatedAt:       p.UpdatedAt,
	}
}

func fromPostDoc(d circlePostDoc) api.CirclePost {
	var ip *api.IPRegion
	if d.IPRegion != nil {
		ip = &api.IPRegion{
			CountryCode: d.IPRegion.CountryCode,
			RegionName:  d.IPRegion.RegionName,
		}
	}
	vals := maps.Clone(d.TemplateValues)
	if vals == nil {
		vals = map[string]string{}
	}
	media := slices.Clone(d.MediaKeys)
	if media == nil {
		media = []string{}
	}
	return api.CirclePost{
		PostID:          d.PostID,
		CircleID:        d.CircleID,
		FlairID:         d.FlairID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Title:           d.Title,
		Body:            d.Body,
		TemplateValues:  vals,
		MediaKeys:       media,
		Status:          d.Status,
		Pinned:          d.Pinned,
		Essence:         d.Essence,
		EssenceCategory: d.EssenceCategory,
		Locked:          d.Locked,
		Flagged:         d.Flagged,
		ReplyCount:      d.ReplyCount,
		LikeCount:       d.LikeCount,
		ViewCount:       d.ViewCount,
		HotScore:        d.HotScore,
		IPRegion:        ip,
		LastRepliedAt:   d.LastRepliedAt,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func fromBanDoc(d circleBanDoc) api.CircleBan {
	return api.CircleBan{
		BanID:          d.BanID,
		CircleID:       d.CircleID,
		AccountID:      d.AccountID,
		UID:            d.UID,
		Kind:           d.Kind,
		Reason:         d.Reason,
		ActorAccountID: d.ActorAccountID,
		ActorUID:       d.ActorUID,
		ExpiresAt:      d.ExpiresAt,
		CreatedAt:      d.CreatedAt,
	}
}

func fromModLogDoc(d modLogDoc) api.ModLog {
	return api.ModLog{
		LogID:          d.LogID,
		CircleID:       d.CircleID,
		ActorAccountID: d.ActorAccountID,
		ActorUID:       d.ActorUID,
		Action:         d.Action,
		TargetType:     d.TargetType,
		TargetID:       d.TargetID,
		TargetUID:      d.TargetUID,
		Reason:         d.Reason,
		Detail:         d.Detail,
		CreatedAt:      d.CreatedAt,
	}
}

func fromCheckinDoc(d checkinDoc) api.CheckinRecord {
	return api.CheckinRecord{
		CircleID:   d.CircleID,
		AccountID:  d.AccountID,
		UID:        d.UID,
		DayKey:     d.DayKey,
		ExpAwarded: d.ExpAwarded,
		StreakDays: d.StreakDays,
		CreatedAt:  d.CreatedAt,
	}
}

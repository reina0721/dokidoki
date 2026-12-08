package store

import (
	"maps"
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

type quizQuestionDoc struct {
	Prompt       string   `store:"prompt"`
	Options      []string `store:"options"`
	CorrectIndex int      `store:"correctIndex"`
}

type rankTierDoc struct {
	Level  int    `store:"level"`
	Title  string `store:"title"`
	MinExp int64  `store:"minExp"`
}

type circleDoc struct {
	CircleID          string            `store:"circleId"`
	Slug              string            `store:"slug"`
	Name              string            `store:"name"`
	Description       string            `store:"description"`
	Category          string            `store:"category"`
	Icon              string            `store:"icon,omitempty"`
	Banner            string            `store:"banner,omitempty"`
	Rules             string            `store:"rules,omitempty"`
	JoinMode          string            `store:"joinMode"`
	QuizQuestions     []quizQuestionDoc `store:"quizQuestions,omitempty"`
	QuizPassScore     int               `store:"quizPassScore,omitempty"`
	ApplicationPrompt string            `store:"applicationPrompt,omitempty"`
	RankLadder        []rankTierDoc     `store:"rankLadder,omitempty"`
	Status            string            `store:"status"`
	RejectReason      string            `store:"rejectReason,omitempty"`
	OwnerAccountID    string            `store:"ownerAccountId"`
	OwnerUID          int64             `store:"ownerUid"`
	MemberCount       int64             `store:"memberCount"`
	PostCount         int64             `store:"postCount"`
	CreatedAt         int64             `store:"createdAt"`
	UpdatedAt         int64             `store:"updatedAt"`
}

type memberDoc struct {
	CircleID       string `store:"circleId"`
	AccountID      string `store:"accountId"`
	UID            int64  `store:"uid"`
	Role           string `store:"role"`
	Exp            int64  `store:"exp"`
	RankLevel      int    `store:"rankLevel"`
	RankTitle      string `store:"rankTitle"`
	StreakDays     int    `store:"streakDays"`
	TotalCheckins  int64  `store:"totalCheckins"`
	LastCheckinDay string `store:"lastCheckinDay,omitempty"`
	JoinedAt       int64  `store:"joinedAt"`
	UpdatedAt      int64  `store:"updatedAt"`
}

type joinRequestDoc struct {
	RequestID         string `store:"requestId"`
	CircleID          string `store:"circleId"`
	AccountID         string `store:"accountId"`
	UID               int64  `store:"uid"`
	Message           string `store:"message"`
	Status            string `store:"status"`
	ReviewNote        string `store:"reviewNote,omitempty"`
	ReviewerAccountID string `store:"reviewerAccountId,omitempty"`
	CreatedAt         int64  `store:"createdAt"`
	ReviewedAt        int64  `store:"reviewedAt,omitempty"`
}

type inviteDoc struct {
	InviteID         string `store:"inviteId"`
	CircleID         string `store:"circleId"`
	Code             string `store:"code"`
	CreatorAccountID string `store:"creatorAccountId"`
	CreatorUID       int64  `store:"creatorUid"`
	Note             string `store:"note,omitempty"`
	MaxUses          int    `store:"maxUses"`
	UsedCount        int    `store:"usedCount"`
	ExpiresAt        int64  `store:"expiresAt,omitempty"`
	Revoked          bool   `store:"revoked"`
	CreatedAt        int64  `store:"createdAt"`
}

type templateFieldDoc struct {
	Key      string   `store:"key"`
	Label    string   `store:"label"`
	Type     string   `store:"type"`
	Required bool     `store:"required"`
	Options  []string `store:"options,omitempty"`
	Pattern  string   `store:"pattern,omitempty"`
}

type flairDoc struct {
	FlairID        string             `store:"flairId"`
	CircleID       string             `store:"circleId"`
	Name           string             `store:"name"`
	Description    string             `store:"description,omitempty"`
	Color          string             `store:"color,omitempty"`
	SortOrder      int                `store:"sortOrder"`
	TemplateFields []templateFieldDoc `store:"templateFields,omitempty"`
	CreatedAt      int64              `store:"createdAt"`
	UpdatedAt      int64              `store:"updatedAt"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
}

type circlePostDoc struct {
	PostID          string            `store:"postId"`
	CircleID        string            `store:"circleId"`
	FlairID         string            `store:"flairId,omitempty"`
	AuthorAccountID string            `store:"authorAccountId"`
	AuthorUID       int64             `store:"authorUid"`
	Title           string            `store:"title"`
	Body            string            `store:"body"`
	TemplateValues  map[string]string `store:"templateValues,omitempty"`
	MediaKeys       []string          `store:"mediaKeys,omitempty"`
	TagIDs          []int64           `store:"tagIds,omitempty"`
	Status          string            `store:"status"`
	Pinned          bool              `store:"pinned"`
	Essence         bool              `store:"essence"`
	EssenceCategory string            `store:"essenceCategory,omitempty"`
	Locked          bool              `store:"locked"`
	Flagged         bool              `store:"flagged"`
	ReplyCount      int64             `store:"replyCount"`
	LikeCount       int64             `store:"likeCount"`
	ViewCount       int64             `store:"viewCount"`
	HotScore        float64           `store:"hotScore"`
	IPRegion        *ipRegionDoc      `store:"ipRegion,omitempty"`
	LastRepliedAt   int64             `store:"lastRepliedAt"`
	CreatedAt       int64             `store:"createdAt"`
	UpdatedAt       int64             `store:"updatedAt"`
}

type removedPostDoc struct {
	PostID       string        `store:"postId"`
	CircleID     string        `store:"circleId"`
	Snapshot     circlePostDoc `store:"snapshot"`
	RemovedBy    string        `store:"removedBy"`
	RemoveReason string        `store:"removeReason,omitempty"`
	RemovedAt    int64         `store:"removedAt"`
	MediaKeys    []string      `store:"mediaKeys,omitempty"`
}

type circleBanDoc struct {
	BanID          string `store:"banId"`
	CircleID       string `store:"circleId"`
	AccountID      string `store:"accountId"`
	UID            int64  `store:"uid"`
	Kind           string `store:"kind"`
	Reason         string `store:"reason,omitempty"`
	ActorAccountID string `store:"actorAccountId"`
	ActorUID       int64  `store:"actorUid"`
	ExpiresAt      int64  `store:"expiresAt,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
}

type modLogDoc struct {
	LogID          string `store:"logId"`
	CircleID       string `store:"circleId"`
	ActorAccountID string `store:"actorAccountId"`
	ActorUID       int64  `store:"actorUid"`
	Action         string `store:"action"`
	TargetType     string `store:"targetType"`
	TargetID       string `store:"targetId"`
	TargetUID      int64  `store:"targetUid,omitempty"`
	Reason         string `store:"reason,omitempty"`
	Detail         string `store:"detail,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
}

type checkinDoc struct {
	CircleID   string `store:"circleId"`
	AccountID  string `store:"accountId"`
	UID        int64  `store:"uid"`
	DayKey     string `store:"dayKey"`
	ExpAwarded int64  `store:"expAwarded"`
	StreakDays int    `store:"streakDays"`
	CreatedAt  int64  `store:"createdAt"`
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
		TagIDs:          slices.Clone(p.TagIDs),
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
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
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
		TagIDs:          tagIDs,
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

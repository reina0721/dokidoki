// Package httpapi implements the HTTP transport handlers and wire DTOs for domains.circles.
package httpapi

import (
	"maps"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

type AuthorCardDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type IPRegionDTO struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
}

type QuizQuestionDTO struct {
	Prompt       string   `json:"prompt"`
	Options      []string `json:"options"`
	CorrectIndex *int     `json:"correctIndex,omitempty"`
}

type RankTierDTO struct {
	Level  int    `json:"level"`
	Title  string `json:"title"`
	MinExp int64  `json:"minExp"`
}

type TemplateFieldDTO struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
}

type MediaUploadSessionRequest struct {
	Purpose     string `json:"purpose"`
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes"`
}

type MediaUploadGrantDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	Purpose   string            `json:"purpose"`
}

type CreateCircleRequest struct {
	Slug              string            `json:"slug"`
	Name              string            `json:"name"`
	Description       string            `json:"description"`
	Category          string            `json:"category"`
	Icon              string            `json:"icon"`
	Banner            string            `json:"banner"`
	Rules             string            `json:"rules"`
	JoinMode          string            `json:"joinMode"`
	QuizQuestions     []QuizQuestionDTO `json:"quizQuestions"`
	QuizPassScore     int               `json:"quizPassScore"`
	ApplicationPrompt string            `json:"applicationPrompt"`
}

type UpdateCircleRequest struct {
	Name              *string           `json:"name"`
	Description       *string           `json:"description"`
	Category          *string           `json:"category"`
	Icon              *string           `json:"icon"`
	Banner            *string           `json:"banner"`
	Rules             *string           `json:"rules"`
	JoinMode          *string           `json:"joinMode"`
	QuizQuestions     []QuizQuestionDTO `json:"quizQuestions"`
	QuizQuestionsSet  bool              `json:"-"`
	QuizPassScore     *int              `json:"quizPassScore"`
	ApplicationPrompt *string           `json:"applicationPrompt"`
}

type CircleSummaryDTO struct {
	CircleID     string `json:"circleId"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Category     string `json:"category"`
	Icon         string `json:"icon,omitempty"`
	Banner       string `json:"banner,omitempty"`
	JoinMode     string `json:"joinMode"`
	Status       string `json:"status"`
	RejectReason string `json:"rejectReason,omitempty"`
	OwnerUID     int64  `json:"ownerUid"`
	MemberCount  int64  `json:"memberCount"`
	PostCount    int64  `json:"postCount"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type MemberDTO struct {
	CircleID       string         `json:"circleId"`
	UID            int64          `json:"uid"`
	User           *AuthorCardDTO `json:"user,omitempty"`
	Role           string         `json:"role"`
	Exp            int64          `json:"exp"`
	RankLevel      int            `json:"rankLevel"`
	RankTitle      string         `json:"rankTitle"`
	StreakDays     int            `json:"streakDays"`
	TotalCheckins  int64          `json:"totalCheckins"`
	LastCheckinDay string         `json:"lastCheckinDay,omitempty"`
	JoinedAt       string         `json:"joinedAt"`
}

type CircleDetailDTO struct {
	CircleSummaryDTO
	Rules             string            `json:"rules,omitempty"`
	QuizQuestions     []QuizQuestionDTO `json:"quizQuestions,omitempty"`
	QuizPassScore     int               `json:"quizPassScore,omitempty"`
	ApplicationPrompt string            `json:"applicationPrompt,omitempty"`
	RejectReason      string            `json:"rejectReason,omitempty"`
	RankLadder        []RankTierDTO     `json:"rankLadder"`
	ViewerMembership  *MemberDTO        `json:"viewerMembership,omitempty"`
}

type MyCircleDTO struct {
	Circle     CircleSummaryDTO `json:"circle"`
	Membership MemberDTO        `json:"membership"`
}

type JoinCircleRequest struct {
	Answers    []int  `json:"answers"`
	Message    string `json:"message"`
	InviteCode string `json:"inviteCode"`
}

type JoinRequestDTO struct {
	RequestID  string         `json:"requestId"`
	CircleID   string         `json:"circleId"`
	UID        int64          `json:"uid"`
	User       *AuthorCardDTO `json:"user,omitempty"`
	Message    string         `json:"message"`
	Status     string         `json:"status"`
	ReviewNote string         `json:"reviewNote,omitempty"`
	CreatedAt  string         `json:"createdAt"`
	ReviewedAt string         `json:"reviewedAt,omitempty"`
}

type JoinCircleResultDTO struct {
	Joined      bool            `json:"joined"`
	Status      string          `json:"status"`
	Membership  *MemberDTO      `json:"membership,omitempty"`
	JoinRequest *JoinRequestDTO `json:"joinRequest,omitempty"`
}

type ReviewNoteRequest struct {
	Note   string `json:"note"`
	Reason string `json:"reason"`
}

type CreateInviteRequest struct {
	Note           string `json:"note"`
	MaxUses        int    `json:"maxUses"`
	ExpiresInHours int    `json:"expiresInHours"`
}

type InviteDTO struct {
	InviteID   string `json:"inviteId"`
	CircleID   string `json:"circleId"`
	Code       string `json:"code"`
	CreatorUID int64  `json:"creatorUid"`
	Note       string `json:"note,omitempty"`
	MaxUses    int    `json:"maxUses"`
	UsedCount  int    `json:"usedCount"`
	ExpiresAt  string `json:"expiresAt,omitempty"`
	Revoked    bool   `json:"revoked"`
	CreatedAt  string `json:"createdAt"`
}

type UpdateRoleRequest struct {
	Role   string `json:"role"`
	Reason string `json:"reason"`
}

type CreateFlairRequest struct {
	Name           string             `json:"name"`
	Description    string             `json:"description"`
	Color          string             `json:"color"`
	SortOrder      int                `json:"sortOrder"`
	TemplateFields []TemplateFieldDTO `json:"templateFields"`
}

type UpdateFlairRequest struct {
	Name           *string            `json:"name"`
	Description    *string            `json:"description"`
	Color          *string            `json:"color"`
	SortOrder      *int               `json:"sortOrder"`
	TemplateFields []TemplateFieldDTO `json:"templateFields"`
}

type FlairDTO struct {
	FlairID        string             `json:"flairId"`
	CircleID       string             `json:"circleId"`
	Name           string             `json:"name"`
	Description    string             `json:"description,omitempty"`
	Color          string             `json:"color,omitempty"`
	SortOrder      int                `json:"sortOrder"`
	TemplateFields []TemplateFieldDTO `json:"templateFields"`
	CreatedAt      string             `json:"createdAt"`
	UpdatedAt      string             `json:"updatedAt"`
}

type CreatePostRequest struct {
	FlairID        string            `json:"flairId"`
	CircleOnly     bool              `json:"circleOnly,omitempty"`
	Title          string            `json:"title"`
	Body           string            `json:"body"`
	TemplateValues map[string]string `json:"templateValues"`
	MediaKeys      []string          `json:"mediaKeys"`
	TagIDs         []int64           `json:"tagIds,omitempty"`
}

type UpdatePostRequest struct {
	FlairID        *string           `json:"flairId"`
	Title          *string           `json:"title"`
	Body           *string           `json:"body"`
	TemplateValues map[string]string `json:"templateValues"`
	MediaKeys      []string          `json:"mediaKeys"`
	TagIDs         []int64           `json:"tagIds"`
}

type BumpPostRequest struct {
	ReplyDelta *int64 `json:"replyDelta"`
}

type PostModActionRequest struct {
	Reason   string `json:"reason"`
	Category string `json:"category"`
}

type PostDTO struct {
	PostID          string            `json:"postId"`
	ArticleNo       int64             `json:"articleNo,omitempty"`
	ShortCode       string            `json:"shortCode,omitempty"`
	CircleID        string            `json:"circleId"`
	FlairID         string            `json:"flairId,omitempty"`
	CircleOnly      bool              `json:"circleOnly,omitempty"`
	AuthorUID       int64             `json:"authorUid"`
	Author          *AuthorCardDTO    `json:"author,omitempty"`
	Title           string            `json:"title"`
	Body            string            `json:"body"`
	TemplateValues  map[string]string `json:"templateValues"`
	MediaKeys       []string          `json:"mediaKeys"`
	TagIDs          []int64           `json:"tagIds"`
	Status          string            `json:"status"`
	Pinned          bool              `json:"pinned"`
	Essence         bool              `json:"essence"`
	EssenceCategory string            `json:"essenceCategory,omitempty"`
	Locked          bool              `json:"locked"`
	Flagged         bool              `json:"flagged,omitempty"`
	ReplyCount      int64             `json:"replyCount"`
	LikeCount       int64             `json:"likeCount"`
	ViewCount       int64             `json:"viewCount"`
	HotScore        float64           `json:"hotScore"`
	IPRegion        *IPRegionDTO      `json:"ipRegion,omitempty"`
	LastRepliedAt   string            `json:"lastRepliedAt"`
	CreatedAt       string            `json:"createdAt"`
	UpdatedAt       string            `json:"updatedAt"`
}

type CreateBanRequest struct {
	TargetUID     int64  `json:"targetUid"`
	Kind          string `json:"kind"`
	Reason        string `json:"reason"`
	DurationHours int    `json:"durationHours"`
}

type BanDTO struct {
	BanID     string         `json:"banId"`
	CircleID  string         `json:"circleId"`
	TargetUID int64          `json:"targetUid"`
	Target    *AuthorCardDTO `json:"target,omitempty"`
	Kind      string         `json:"kind"`
	Reason    string         `json:"reason,omitempty"`
	ActorUID  int64          `json:"actorUid"`
	ExpiresAt string         `json:"expiresAt,omitempty"`
	CreatedAt string         `json:"createdAt"`
}

type ModLogDTO struct {
	LogID      string         `json:"logId"`
	CircleID   string         `json:"circleId"`
	ActorUID   int64          `json:"actorUid"`
	Actor      *AuthorCardDTO `json:"actor,omitempty"`
	Action     string         `json:"action"`
	TargetType string         `json:"targetType"`
	TargetID   string         `json:"targetId"`
	TargetUID  int64          `json:"targetUid,omitempty"`
	Reason     string         `json:"reason,omitempty"`
	Detail     string         `json:"detail,omitempty"`
	CreatedAt  string         `json:"createdAt"`
}

type CheckinResultDTO struct {
	CircleID         string `json:"circleId"`
	DayKey           string `json:"dayKey"`
	AlreadyCheckedIn bool   `json:"alreadyCheckedIn"`
	ExpAwarded       int64  `json:"expAwarded"`
	TotalExp         int64  `json:"totalExp"`
	StreakDays       int    `json:"streakDays"`
	TotalCheckins    int64  `json:"totalCheckins"`
	RankLevel        int    `json:"rankLevel"`
	RankTitle        string `json:"rankTitle"`
	Promoted         bool   `json:"promoted"`
	CheckedInAt      string `json:"checkedInAt"`
}

type RankLadderDTO struct {
	CircleID   string        `json:"circleId"`
	Customized bool          `json:"customized"`
	Ranks      []RankTierDTO `json:"ranks"`
}

type UpdateRankLadderRequest struct {
	Ranks []RankTierDTO `json:"ranks"`
}

type EssenceLibraryDTO struct {
	Items      []PostDTO  `json:"items"`
	Categories []string   `json:"categories"`
	Flairs     []FlairDTO `json:"flairs"`
}

type AdminRejectRequest struct {
	Reason string `json:"reason"`
}

type AdminUpdateCircleRequest struct {
	Status       *string `json:"status,omitempty"`
	RejectReason *string `json:"rejectReason,omitempty"`
	OwnerUID     *int64  `json:"ownerUid,omitempty"`
	Reason       string  `json:"reason,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toAuthorCard(card ProfileCard, ok bool) *AuthorCardDTO {
	if !ok {
		return nil
	}
	return &AuthorCardDTO{
		UID:      card.UID,
		Username: card.Username,
		Nickname: card.Nickname,
		Avatar:   card.Avatar,
	}
}

func toRankTierDTOs(in []api.RankTier) []RankTierDTO {
	out := make([]RankTierDTO, len(in))
	for i, t := range in {
		out[i] = RankTierDTO{Level: t.Level, Title: t.Title, MinExp: t.MinExp}
	}
	return out
}

func fromRankTierDTOs(in []RankTierDTO) []api.RankTier {
	out := make([]api.RankTier, len(in))
	for i, t := range in {
		out[i] = api.RankTier{Level: t.Level, Title: t.Title, MinExp: t.MinExp}
	}
	return out
}

func toTemplateFieldDTOs(in []api.TemplateField) []TemplateFieldDTO {
	out := make([]TemplateFieldDTO, len(in))
	for i, f := range in {
		out[i] = TemplateFieldDTO{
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

func fromTemplateFieldDTOs(in []TemplateFieldDTO) []api.TemplateField {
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

func toCircleSummary(c api.Circle) CircleSummaryDTO {
	return CircleSummaryDTO{
		CircleID:     c.CircleID,
		Slug:         c.Slug,
		Name:         c.Name,
		Description:  c.Description,
		Category:     c.Category,
		Icon:         c.Icon,
		Banner:       c.Banner,
		JoinMode:     c.JoinMode,
		Status:       c.Status,
		RejectReason: c.RejectReason,
		OwnerUID:     c.OwnerUID,
		MemberCount:  c.MemberCount,
		PostCount:    c.PostCount,
		CreatedAt:    formatMillis(c.CreatedAt),
		UpdatedAt:    formatMillis(c.UpdatedAt),
	}
}

func toCircleDetail(c api.Circle, effectiveLadder []api.RankTier, viewerMem *api.Member, includeQuizAnswers bool) CircleDetailDTO {
	var quiz []QuizQuestionDTO
	if len(c.QuizQuestions) > 0 {
		quiz = make([]QuizQuestionDTO, len(c.QuizQuestions))
		for i, q := range c.QuizQuestions {
			dto := QuizQuestionDTO{
				Prompt:  q.Prompt,
				Options: slices.Clone(q.Options),
			}
			if includeQuizAnswers {
				idx := q.CorrectIndex
				dto.CorrectIndex = &idx
			}
			quiz[i] = dto
		}
	}
	var memDTO *MemberDTO
	if viewerMem != nil {
		m := toMemberDTO(*viewerMem, nil)
		memDTO = &m
	}
	return CircleDetailDTO{
		CircleSummaryDTO:  toCircleSummary(c),
		Rules:             c.Rules,
		QuizQuestions:     quiz,
		QuizPassScore:     c.QuizPassScore,
		ApplicationPrompt: c.ApplicationPrompt,
		RejectReason:      c.RejectReason,
		RankLadder:        toRankTierDTOs(effectiveLadder),
		ViewerMembership:  memDTO,
	}
}

func toMemberDTO(m api.Member, user *AuthorCardDTO) MemberDTO {
	return MemberDTO{
		CircleID:       m.CircleID,
		UID:            m.UID,
		User:           user,
		Role:           m.Role,
		Exp:            m.Exp,
		RankLevel:      m.RankLevel,
		RankTitle:      m.RankTitle,
		StreakDays:     m.StreakDays,
		TotalCheckins:  m.TotalCheckins,
		LastCheckinDay: m.LastCheckinDay,
		JoinedAt:       formatMillis(m.JoinedAt),
	}
}

func toJoinRequestDTO(r api.JoinRequest, user *AuthorCardDTO) JoinRequestDTO {
	return JoinRequestDTO{
		RequestID:  r.RequestID,
		CircleID:   r.CircleID,
		UID:        r.UID,
		User:       user,
		Message:    r.Message,
		Status:     r.Status,
		ReviewNote: r.ReviewNote,
		CreatedAt:  formatMillis(r.CreatedAt),
		ReviewedAt: formatMillis(r.ReviewedAt),
	}
}

func toInviteDTO(inv api.Invite) InviteDTO {
	return InviteDTO{
		InviteID:   inv.InviteID,
		CircleID:   inv.CircleID,
		Code:       inv.Code,
		CreatorUID: inv.CreatorUID,
		Note:       inv.Note,
		MaxUses:    inv.MaxUses,
		UsedCount:  inv.UsedCount,
		ExpiresAt:  formatMillis(inv.ExpiresAt),
		Revoked:    inv.Revoked,
		CreatedAt:  formatMillis(inv.CreatedAt),
	}
}

func toFlairDTO(f api.Flair) FlairDTO {
	return FlairDTO{
		FlairID:        f.FlairID,
		CircleID:       f.CircleID,
		Name:           f.Name,
		Description:    f.Description,
		Color:          f.Color,
		SortOrder:      f.SortOrder,
		TemplateFields: toTemplateFieldDTOs(f.TemplateFields),
		CreatedAt:      formatMillis(f.CreatedAt),
		UpdatedAt:      formatMillis(f.UpdatedAt),
	}
}

func toPostDTO(p api.CirclePost, author *AuthorCardDTO) PostDTO {
	vals := maps.Clone(p.TemplateValues)
	if vals == nil {
		vals = map[string]string{}
	}
	media := slices.Clone(p.MediaKeys)
	if media == nil {
		media = []string{}
	}
	tagIDs := slices.Clone(p.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	var ip *IPRegionDTO
	if p.IPRegion != nil {
		ip = &IPRegionDTO{
			CountryCode: p.IPRegion.CountryCode,
			RegionName:  p.IPRegion.RegionName,
		}
	}
	return PostDTO{
		PostID:          p.PostID,
		CircleID:        p.CircleID,
		FlairID:         p.FlairID,
		AuthorUID:       p.AuthorUID,
		Author:          author,
		Title:           p.Title,
		Body:            p.Body,
		TemplateValues:  vals,
		MediaKeys:       media,
		TagIDs:          tagIDs,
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
		LastRepliedAt:   formatMillis(p.LastRepliedAt),
		CreatedAt:       formatMillis(p.CreatedAt),
		UpdatedAt:       formatMillis(p.UpdatedAt),
	}
}

func toBanDTO(b api.CircleBan, target *AuthorCardDTO) BanDTO {
	return BanDTO{
		BanID:     b.BanID,
		CircleID:  b.CircleID,
		TargetUID: b.UID,
		Target:    target,
		Kind:      b.Kind,
		Reason:    b.Reason,
		ActorUID:  b.ActorUID,
		ExpiresAt: formatMillis(b.ExpiresAt),
		CreatedAt: formatMillis(b.CreatedAt),
	}
}

func toModLogDTO(l api.ModLog, actor *AuthorCardDTO) ModLogDTO {
	return ModLogDTO{
		LogID:      l.LogID,
		CircleID:   l.CircleID,
		ActorUID:   l.ActorUID,
		Actor:      actor,
		Action:     l.Action,
		TargetType: l.TargetType,
		TargetID:   l.TargetID,
		TargetUID:  l.TargetUID,
		Reason:     l.Reason,
		Detail:     l.Detail,
		CreatedAt:  formatMillis(l.CreatedAt),
	}
}

func toCheckinResultDTO(o api.CheckinOutcome) CheckinResultDTO {
	return CheckinResultDTO{
		CircleID:         o.CircleID,
		DayKey:           o.DayKey,
		AlreadyCheckedIn: o.AlreadyCheckedIn,
		ExpAwarded:       o.ExpAwarded,
		TotalExp:         o.TotalExp,
		StreakDays:       o.StreakDays,
		TotalCheckins:    o.TotalCheckins,
		RankLevel:        o.RankLevel,
		RankTitle:        o.RankTitle,
		Promoted:         o.Promoted,
		CheckedInAt:      formatMillis(o.CheckedInAt),
	}
}

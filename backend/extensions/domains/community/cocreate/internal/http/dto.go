package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

// --- Shared Upload & Author DTOs ---

type imageUploadSessionRequest struct {
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes,omitempty"`
}

type uploadSessionDTO struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt int64             `json:"expiresAt"`
}

type authorSummaryDTO struct {
	UID      int64  `json:"uid"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

// --- 1. Polls DTOs ---

type createPollOptionRequest struct {
	OptionID string `json:"optionId,omitempty"`
	Text     string `json:"text"`
	ImageKey string `json:"imageKey,omitempty"`
}

type createPollRequest struct {
	Title                 string                    `json:"title"`
	Description           string                    `json:"description,omitempty"`
	SelectionMode         string                    `json:"selectionMode,omitempty"`
	MinChoices            int                       `json:"minChoices,omitempty"`
	MaxChoices            int                       `json:"maxChoices,omitempty"`
	Options               []createPollOptionRequest `json:"options"`
	Anonymous             bool                      `json:"anonymous,omitempty"`
	HideResultsBeforeVote bool                      `json:"hideResultsBeforeVote,omitempty"`
	ClosesAt              int64                     `json:"closesAt,omitempty"`
}

type castPollVoteRequest struct {
	OptionIDs []string `json:"optionIds"`
}

type pollOptionDTO struct {
	OptionID  string `json:"optionId"`
	Text      string `json:"text"`
	ImageKey  string `json:"imageKey,omitempty"`
	VoteCount int64  `json:"voteCount"`
}

type pollDTO struct {
	PollID                string          `json:"pollId"`
	CreatorUID            int64           `json:"creatorUid"`
	Title                 string          `json:"title"`
	Description           string          `json:"description,omitempty"`
	SelectionMode         string          `json:"selectionMode"`
	MinChoices            int             `json:"minChoices"`
	MaxChoices            int             `json:"maxChoices"`
	Options               []pollOptionDTO `json:"options"`
	Anonymous             bool            `json:"anonymous"`
	HideResultsBeforeVote bool            `json:"hideResultsBeforeVote"`
	ResultsVisible        bool            `json:"resultsVisible"`
	ClosesAt              int64           `json:"closesAt,omitempty"`
	TotalVoters           int64           `json:"totalVoters"`
	TotalVotes            int64           `json:"totalVotes"`
	Status                string          `json:"status"`
	MyChoices             []string        `json:"myChoices,omitempty"`
	CreatedAt             int64           `json:"createdAt"`
	UpdatedAt             int64           `json:"updatedAt"`
	ClosedAt              int64           `json:"closedAt,omitempty"`
}

type pollVoterDTO struct {
	UID       int64    `json:"uid"`
	Nickname  string   `json:"nickname,omitempty"`
	Avatar    string   `json:"avatar,omitempty"`
	OptionIDs []string `json:"optionIds"`
	VotedAt   int64    `json:"votedAt"`
}

// --- 2. Debates DTOs ---

type createDebateRequest struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	RedLabel    string `json:"redLabel"`
	BlueLabel   string `json:"blueLabel"`
	ClosesAt    int64  `json:"closesAt,omitempty"`
}

type settleDebateRequest struct {
	WinnerStance string `json:"winnerStance,omitempty"`
}

type pickDebateStanceRequest struct {
	Stance string `json:"stance"`
}

type createDebateCommentRequest struct {
	Stance string `json:"stance,omitempty"`
	Body   string `json:"body"`
}

type createDebateDanmakuRequest struct {
	Stance string `json:"stance,omitempty"`
	Text   string `json:"text"`
	Color  string `json:"color,omitempty"`
}

type debateDTO struct {
	DebateID         string  `json:"debateId"`
	CreatorUID       int64   `json:"creatorUid"`
	Title            string  `json:"title"`
	Description      string  `json:"description,omitempty"`
	RedLabel         string  `json:"redLabel"`
	BlueLabel        string  `json:"blueLabel"`
	RedCount         int64   `json:"redCount"`
	BlueCount        int64   `json:"blueCount"`
	RedRatio         float64 `json:"redRatio"`
	BlueRatio        float64 `json:"blueRatio"`
	Status           string  `json:"status"`
	WinnerStance     string  `json:"winnerStance,omitempty"`
	ClosesAt         int64   `json:"closesAt,omitempty"`
	MyStance         string  `json:"myStance,omitempty"`
	StanceSwitchedAt int64   `json:"stanceSwitchedAt,omitempty"`
	CreatedAt        int64   `json:"createdAt"`
	UpdatedAt        int64   `json:"updatedAt"`
	SettledAt        int64   `json:"settledAt,omitempty"`
}

type pickDebateStanceDTO struct {
	Debate         debateDTO `json:"debate"`
	Stance         string    `json:"stance"`
	Switched       bool      `json:"switched"`
	PreviousStance string    `json:"previousStance,omitempty"`
	SwitchedAt     int64     `json:"switchedAt"`
}

type debateCommentDTO struct {
	CommentID string           `json:"commentId"`
	DebateID  string           `json:"debateId"`
	Author    authorSummaryDTO `json:"author"`
	Stance    string           `json:"stance"`
	Body      string           `json:"body"`
	CreatedAt int64            `json:"createdAt"`
}

type debateDanmakuDTO struct {
	DanmakuID string `json:"danmakuId"`
	DebateID  string `json:"debateId"`
	UID       int64  `json:"uid"`
	Stance    string `json:"stance"`
	Text      string `json:"text"`
	Color     string `json:"color,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// --- 3. Forms & Event Registration DTOs ---

type formQuestionDTO struct {
	QuestionID string   `json:"questionId"`
	Type       string   `json:"type"`
	Label      string   `json:"label"`
	Required   bool     `json:"required"`
	Options    []string `json:"options,omitempty"`
	Min        *float64 `json:"min,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	MaxLength  int      `json:"maxLength,omitempty"`
}

type createFormRequest struct {
	Kind        string            `json:"kind,omitempty"`
	Title       string            `json:"title"`
	Description string            `json:"description,omitempty"`
	Questions   []formQuestionDTO `json:"questions"`
	MaxQuota    int64             `json:"maxQuota,omitempty"`
	OnePerUser  bool              `json:"onePerUser,omitempty"`
	OpensAt     int64             `json:"opensAt,omitempty"`
	ClosesAt    int64             `json:"closesAt,omitempty"`
}

type patchFormRequest struct {
	Title       *string            `json:"title,omitempty"`
	Description *string            `json:"description,omitempty"`
	Questions   *[]formQuestionDTO `json:"questions,omitempty"`
	MaxQuota    *int64             `json:"maxQuota,omitempty"`
	OpensAt     *int64             `json:"opensAt,omitempty"`
	ClosesAt    *int64             `json:"closesAt,omitempty"`
}

type submitFormRequest struct {
	Answers map[string]any `json:"answers"`
}

type formSubmissionDTO struct {
	SubmissionID string         `json:"submissionId"`
	FormID       string         `json:"formId"`
	UID          int64          `json:"uid"`
	Nickname     string         `json:"nickname,omitempty"`
	Status       string         `json:"status"`
	Answers      map[string]any `json:"answers"`
	CreatedAt    int64          `json:"createdAt"`
	UpdatedAt    int64          `json:"updatedAt"`
	CanceledAt   int64          `json:"canceledAt,omitempty"`
}

type formDTO struct {
	FormID          string             `json:"formId"`
	OwnerUID        int64              `json:"ownerUid"`
	Kind            string             `json:"kind"`
	Title           string             `json:"title"`
	Description     string             `json:"description,omitempty"`
	Questions       []formQuestionDTO  `json:"questions"`
	MaxQuota        int64              `json:"maxQuota"`
	RegisteredCount int64              `json:"registeredCount"`
	RemainingQuota  *int64             `json:"remainingQuota,omitempty"`
	SubmissionCount int64              `json:"submissionCount"`
	OnePerUser      bool               `json:"onePerUser"`
	OpensAt         int64              `json:"opensAt,omitempty"`
	ClosesAt        int64              `json:"closesAt,omitempty"`
	Status          string             `json:"status"`
	MySubmission    *formSubmissionDTO `json:"mySubmission,omitempty"`
	CreatedAt       int64              `json:"createdAt"`
	UpdatedAt       int64              `json:"updatedAt"`
	ClosedAt        int64              `json:"closedAt,omitempty"`
}

type formSubmitResponseDTO struct {
	Form       formDTO           `json:"form"`
	Submission formSubmissionDTO `json:"submission"`
}

type formExportDTO struct {
	ExportID          string `json:"exportId"`
	FormID            string `json:"formId"`
	Status            string `json:"status"`
	JobID             string `json:"jobId,omitempty"`
	RowCount          int64  `json:"rowCount"`
	SizeBytes         int64  `json:"sizeBytes"`
	ContentType       string `json:"contentType,omitempty"`
	ErrorReason       string `json:"errorReason,omitempty"`
	DownloadURL       string `json:"downloadUrl,omitempty"`
	DownloadExpiresAt string `json:"downloadExpiresAt,omitempty"`
	CreatedAt         int64  `json:"createdAt"`
	UpdatedAt         int64  `json:"updatedAt"`
	CompletedAt       int64  `json:"completedAt,omitempty"`
}

// --- 4. Remix Graph DTOs ---

type createRemixRequest struct {
	WorkKind   string `json:"workKind"`
	WorkID     string `json:"workId"`
	ParentKind string `json:"parentKind"`
	ParentID   string `json:"parentId"`
	RemixType  string `json:"remixType"`
	RelayTopic string `json:"relayTopic,omitempty"`
	Note       string `json:"note,omitempty"`
}

type workCardDTO struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	AuthorUID  int64  `json:"authorUid,omitempty"`
	AuthorName string `json:"authorName,omitempty"`
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
}

type remixNodeDTO struct {
	WorkKind   string       `json:"workKind"`
	WorkID     string       `json:"workId"`
	RootKind   string       `json:"rootKind"`
	RootID     string       `json:"rootId"`
	ParentKind string       `json:"parentKind,omitempty"`
	ParentID   string       `json:"parentId,omitempty"`
	Ancestors  []string     `json:"ancestors"`
	Depth      int          `json:"depth"`
	RemixType  string       `json:"remixType"`
	RelayTopic string       `json:"relayTopic,omitempty"`
	Note       string       `json:"note,omitempty"`
	AuthorUID  int64        `json:"authorUid,omitempty"`
	ChildCount int64        `json:"childCount"`
	WorkCard   *workCardDTO `json:"workCard,omitempty"`
	CreatedAt  int64        `json:"createdAt"`
	UpdatedAt  int64        `json:"updatedAt"`
}

type remixLineageDTO struct {
	Ancestors []remixNodeDTO `json:"ancestors"`
	Node      remixNodeDTO   `json:"node"`
	Children  []remixNodeDTO `json:"children"`
	HasMore   bool           `json:"hasMore"`
}

type remixTreeDTO struct {
	Root          remixNodeDTO   `json:"root"`
	Nodes         []remixNodeDTO `json:"nodes"`
	Truncated     bool           `json:"truncated"`
	TotalReturned int            `json:"totalReturned"`
}

// --- Converters ---

func toPollDTO(p api.Poll, myVote *api.PollVote, viewerAccountID string, now int64) pollDTO {
	expired := p.ClosesAt > 0 && now >= p.ClosesAt
	isClosed := p.Status == api.PollStatusClosed || expired
	isCreator := viewerAccountID != "" && viewerAccountID == p.CreatorAccountID
	hasVoted := myVote != nil
	resultsVisible := !p.HideResultsBeforeVote || hasVoted || isClosed || isCreator

	opts := make([]pollOptionDTO, len(p.Options))
	for i, o := range p.Options {
		vc := o.VoteCount
		if !resultsVisible {
			vc = 0
		}
		opts[i] = pollOptionDTO{
			OptionID:  o.OptionID,
			Text:      o.Text,
			ImageKey:  o.ImageKey,
			VoteCount: vc,
		}
	}
	totalVoters := p.TotalVoters
	totalVotes := p.TotalVotes
	if !resultsVisible {
		totalVoters = 0
		totalVotes = 0
	}
	var myChoices []string
	if myVote != nil {
		myChoices = append([]string{}, myVote.OptionIDs...)
	}
	status := p.Status
	if status == api.PollStatusOpen && expired {
		status = api.PollStatusClosed
	}
	return pollDTO{
		PollID:                p.PollID,
		CreatorUID:            p.CreatorUID,
		Title:                 p.Title,
		Description:           p.Description,
		SelectionMode:         p.SelectionMode,
		MinChoices:            p.MinChoices,
		MaxChoices:            p.MaxChoices,
		Options:               opts,
		Anonymous:             p.Anonymous,
		HideResultsBeforeVote: p.HideResultsBeforeVote,
		ResultsVisible:        resultsVisible,
		ClosesAt:              p.ClosesAt,
		TotalVoters:           totalVoters,
		TotalVotes:            totalVotes,
		Status:                status,
		MyChoices:             myChoices,
		CreatedAt:             p.CreatedAt,
		UpdatedAt:             p.UpdatedAt,
		ClosedAt:              p.ClosedAt,
	}
}

func toDebateDTO(d api.Debate, myStance *api.DebateStance, now int64) debateDTO {
	total := d.RedCount + d.BlueCount
	var redRatio, blueRatio float64
	if total > 0 {
		redRatio = float64(d.RedCount) / float64(total)
		blueRatio = float64(d.BlueCount) / float64(total)
	}
	status := d.Status
	if status == api.DebateStatusOpen && d.ClosesAt > 0 && now >= d.ClosesAt {
		status = api.DebateStatusClosed
	}
	out := debateDTO{
		DebateID:     d.DebateID,
		CreatorUID:   d.CreatorUID,
		Title:        d.Title,
		Description:  d.Description,
		RedLabel:     d.RedLabel,
		BlueLabel:    d.BlueLabel,
		RedCount:     d.RedCount,
		BlueCount:    d.BlueCount,
		RedRatio:     redRatio,
		BlueRatio:    blueRatio,
		Status:       status,
		WinnerStance: d.WinnerStance,
		ClosesAt:     d.ClosesAt,
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
		SettledAt:    d.SettledAt,
	}
	if myStance != nil {
		out.MyStance = myStance.Stance
		out.StanceSwitchedAt = myStance.SwitchedAt
	}
	return out
}

func toFormQuestionDTOs(qs []api.FormQuestion) []formQuestionDTO {
	out := make([]formQuestionDTO, len(qs))
	for i, q := range qs {
		out[i] = formQuestionDTO{
			QuestionID: q.QuestionID,
			Type:       q.Type,
			Label:      q.Label,
			Required:   q.Required,
			Options:    append([]string{}, q.Options...),
			Min:        q.Min,
			Max:        q.Max,
			MaxLength:  q.MaxLength,
		}
	}
	return out
}

func fromFormQuestionDTOs(qs []formQuestionDTO) []api.FormQuestion {
	out := make([]api.FormQuestion, len(qs))
	for i, q := range qs {
		out[i] = api.FormQuestion{
			QuestionID: q.QuestionID,
			Type:       q.Type,
			Label:      q.Label,
			Required:   q.Required,
			Options:    append([]string{}, q.Options...),
			Min:        q.Min,
			Max:        q.Max,
			MaxLength:  q.MaxLength,
		}
	}
	return out
}

func toFormSubmissionDTO(s api.FormSubmission, nickname string) formSubmissionDTO {
	return formSubmissionDTO{
		SubmissionID: s.SubmissionID,
		FormID:       s.FormID,
		UID:          s.UID,
		Nickname:     nickname,
		Status:       s.Status,
		Answers:      s.Answers,
		CreatedAt:    s.CreatedAt,
		UpdatedAt:    s.UpdatedAt,
		CanceledAt:   s.CanceledAt,
	}
}

func toFormDTO(f api.Form, mySub *api.FormSubmission, now int64) formDTO {
	var remaining *int64
	if f.MaxQuota > 0 {
		rem := f.MaxQuota - f.RegisteredCount
		if rem < 0 {
			rem = 0
		}
		remaining = &rem
	}
	status := f.Status
	if status == api.FormStatusOpen && f.ClosesAt > 0 && now >= f.ClosesAt {
		status = api.FormStatusClosed
	}
	var mySubDTO *formSubmissionDTO
	if mySub != nil {
		dto := toFormSubmissionDTO(*mySub, "")
		mySubDTO = &dto
	}
	return formDTO{
		FormID:          f.FormID,
		OwnerUID:        f.OwnerUID,
		Kind:            f.Kind,
		Title:           f.Title,
		Description:     f.Description,
		Questions:       toFormQuestionDTOs(f.Questions),
		MaxQuota:        f.MaxQuota,
		RegisteredCount: f.RegisteredCount,
		RemainingQuota:  remaining,
		SubmissionCount: f.SubmissionCount,
		OnePerUser:      f.OnePerUser,
		OpensAt:         f.OpensAt,
		ClosesAt:        f.ClosesAt,
		Status:          status,
		MySubmission:    mySubDTO,
		CreatedAt:       f.CreatedAt,
		UpdatedAt:       f.UpdatedAt,
		ClosedAt:        f.ClosedAt,
	}
}

func toFormExportDTO(rec api.FormExport, downloadURL, expiresAt string) formExportDTO {
	return formExportDTO{
		ExportID:          rec.ExportID,
		FormID:            rec.FormID,
		Status:            rec.Status,
		JobID:             rec.JobID,
		RowCount:          rec.RowCount,
		SizeBytes:         rec.SizeBytes,
		ContentType:       rec.ContentType,
		ErrorReason:       rec.ErrorReason,
		DownloadURL:       downloadURL,
		DownloadExpiresAt: expiresAt,
		CreatedAt:         rec.CreatedAt,
		UpdatedAt:         rec.UpdatedAt,
		CompletedAt:       rec.CompletedAt,
	}
}

func toWorkCardDTO(c content.EmbedCard) *workCardDTO {
	return &workCardDTO{
		Kind:       c.Kind,
		ID:         c.ID,
		Title:      c.Title,
		Summary:    c.Summary,
		CoverURL:   c.CoverURL,
		AuthorUID:  c.AuthorUID,
		AuthorName: c.AuthorName,
		Available:  c.Available,
		Reason:     c.Reason,
	}
}

func toRemixNodeDTO(n api.RemixNode, cards map[string]content.EmbedCard) remixNodeDTO {
	anc := n.Ancestors
	if anc == nil {
		anc = []string{}
	}
	var card *workCardDTO
	if cards != nil {
		if c, ok := cards[n.WorkKind+":"+n.WorkID]; ok {
			card = toWorkCardDTO(c)
		}
	}
	return remixNodeDTO{
		WorkKind:   n.WorkKind,
		WorkID:     n.WorkID,
		RootKind:   n.RootKind,
		RootID:     n.RootID,
		ParentKind: n.ParentKind,
		ParentID:   n.ParentID,
		Ancestors:  anc,
		Depth:      n.Depth,
		RemixType:  n.RemixType,
		RelayTopic: n.RelayTopic,
		Note:       n.Note,
		AuthorUID:  n.AuthorUID,
		ChildCount: n.ChildCount,
		WorkCard:   card,
		CreatedAt:  n.CreatedAt,
		UpdatedAt:  n.UpdatedAt,
	}
}

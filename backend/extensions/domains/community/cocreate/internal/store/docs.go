package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

// --- Polls ---

type pollOptionDoc struct {
	OptionID  string `store:"optionId"`
	Text      string `store:"text"`
	ImageKey  string `store:"imageKey,omitempty"`
	VoteCount int64  `store:"voteCount"`
}

type pollDoc struct {
	PollID                string          `store:"pollId"`
	CreatorAccountID      string          `store:"creatorAccountId"`
	CreatorUID            int64           `store:"creatorUid"`
	Title                 string          `store:"title"`
	Description           string          `store:"description,omitempty"`
	SelectionMode         string          `store:"selectionMode"`
	MinChoices            int             `store:"minChoices"`
	MaxChoices            int             `store:"maxChoices"`
	Options               []pollOptionDoc `store:"options"`
	Anonymous             bool            `store:"anonymous"`
	HideResultsBeforeVote bool            `store:"hideResultsBeforeVote"`
	ClosesAt              int64           `store:"closesAt,omitempty"`
	TotalVoters           int64           `store:"totalVoters"`
	TotalVotes            int64           `store:"totalVotes"`
	Status                string          `store:"status"`
	CreatedAt             int64           `store:"createdAt"`
	UpdatedAt             int64           `store:"updatedAt"`
	ClosedAt              int64           `store:"closedAt,omitempty"`
}

func toPollDoc(p api.Poll) pollDoc {
	opts := make([]pollOptionDoc, len(p.Options))
	for i, o := range p.Options {
		opts[i] = pollOptionDoc{
			OptionID:  o.OptionID,
			Text:      o.Text,
			ImageKey:  o.ImageKey,
			VoteCount: o.VoteCount,
		}
	}
	return pollDoc{
		PollID:                p.PollID,
		CreatorAccountID:      p.CreatorAccountID,
		CreatorUID:            p.CreatorUID,
		Title:                 p.Title,
		Description:           p.Description,
		SelectionMode:         p.SelectionMode,
		MinChoices:            p.MinChoices,
		MaxChoices:            p.MaxChoices,
		Options:               opts,
		Anonymous:             p.Anonymous,
		HideResultsBeforeVote: p.HideResultsBeforeVote,
		ClosesAt:              p.ClosesAt,
		TotalVoters:           p.TotalVoters,
		TotalVotes:            p.TotalVotes,
		Status:                p.Status,
		CreatedAt:             p.CreatedAt,
		UpdatedAt:             p.UpdatedAt,
		ClosedAt:              p.ClosedAt,
	}
}

func fromPollDoc(d pollDoc) api.Poll {
	opts := make([]api.PollOption, len(d.Options))
	for i, o := range d.Options {
		opts[i] = api.PollOption{
			OptionID:  o.OptionID,
			Text:      o.Text,
			ImageKey:  o.ImageKey,
			VoteCount: o.VoteCount,
		}
	}
	return api.Poll{
		PollID:                d.PollID,
		CreatorAccountID:      d.CreatorAccountID,
		CreatorUID:            d.CreatorUID,
		Title:                 d.Title,
		Description:           d.Description,
		SelectionMode:         d.SelectionMode,
		MinChoices:            d.MinChoices,
		MaxChoices:            d.MaxChoices,
		Options:               opts,
		Anonymous:             d.Anonymous,
		HideResultsBeforeVote: d.HideResultsBeforeVote,
		ClosesAt:              d.ClosesAt,
		TotalVoters:           d.TotalVoters,
		TotalVotes:            d.TotalVotes,
		Status:                d.Status,
		CreatedAt:             d.CreatedAt,
		UpdatedAt:             d.UpdatedAt,
		ClosedAt:              d.ClosedAt,
	}
}

type pollVoteDoc struct {
	PollID    string   `store:"pollId"`
	AccountID string   `store:"accountId"`
	UID       int64    `store:"uid"`
	OptionIDs []string `store:"optionIds"`
	CreatedAt int64    `store:"createdAt"`
}

func toPollVoteDoc(v api.PollVote) pollVoteDoc {
	return pollVoteDoc{
		PollID:    v.PollID,
		AccountID: v.AccountID,
		UID:       v.UID,
		OptionIDs: append([]string{}, v.OptionIDs...),
		CreatedAt: v.CreatedAt,
	}
}

func fromPollVoteDoc(d pollVoteDoc) api.PollVote {
	return api.PollVote{
		PollID:    d.PollID,
		AccountID: d.AccountID,
		UID:       d.UID,
		OptionIDs: append([]string{}, d.OptionIDs...),
		CreatedAt: d.CreatedAt,
	}
}

// --- Debates ---

type debateDoc struct {
	DebateID         string `store:"debateId"`
	CreatorAccountID string `store:"creatorAccountId"`
	CreatorUID       int64  `store:"creatorUid"`
	Title            string `store:"title"`
	Description      string `store:"description,omitempty"`
	RedLabel         string `store:"redLabel"`
	BlueLabel        string `store:"blueLabel"`
	RedCount         int64  `store:"redCount"`
	BlueCount        int64  `store:"blueCount"`
	Status           string `store:"status"`
	WinnerStance     string `store:"winnerStance,omitempty"`
	ClosesAt         int64  `store:"closesAt,omitempty"`
	CreatedAt        int64  `store:"createdAt"`
	UpdatedAt        int64  `store:"updatedAt"`
	SettledAt        int64  `store:"settledAt,omitempty"`
}

func toDebateDoc(d api.Debate) debateDoc {
	return debateDoc{
		DebateID:         d.DebateID,
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		Title:            d.Title,
		Description:      d.Description,
		RedLabel:         d.RedLabel,
		BlueLabel:        d.BlueLabel,
		RedCount:         d.RedCount,
		BlueCount:        d.BlueCount,
		Status:           d.Status,
		WinnerStance:     d.WinnerStance,
		ClosesAt:         d.ClosesAt,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
		SettledAt:        d.SettledAt,
	}
}

func fromDebateDoc(d debateDoc) api.Debate {
	return api.Debate{
		DebateID:         d.DebateID,
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		Title:            d.Title,
		Description:      d.Description,
		RedLabel:         d.RedLabel,
		BlueLabel:        d.BlueLabel,
		RedCount:         d.RedCount,
		BlueCount:        d.BlueCount,
		Status:           d.Status,
		WinnerStance:     d.WinnerStance,
		ClosesAt:         d.ClosesAt,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
		SettledAt:        d.SettledAt,
	}
}

type debateStanceDoc struct {
	DebateID   string `store:"debateId"`
	AccountID  string `store:"accountId"`
	UID        int64  `store:"uid"`
	Stance     string `store:"stance"`
	SwitchedAt int64  `store:"switchedAt"`
	CreatedAt  int64  `store:"createdAt"`
	UpdatedAt  int64  `store:"updatedAt"`
}

func fromDebateStanceDoc(d debateStanceDoc) api.DebateStance {
	return api.DebateStance{
		DebateID:   d.DebateID,
		AccountID:  d.AccountID,
		UID:        d.UID,
		Stance:     d.Stance,
		SwitchedAt: d.SwitchedAt,
		CreatedAt:  d.CreatedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}

type debateCommentDoc struct {
	CommentID string `store:"commentId"`
	DebateID  string `store:"debateId"`
	AccountID string `store:"accountId"`
	UID       int64  `store:"uid"`
	Stance    string `store:"stance"`
	Body      string `store:"body"`
	CreatedAt int64  `store:"createdAt"`
}

func toDebateCommentDoc(c api.DebateComment) debateCommentDoc {
	return debateCommentDoc{
		CommentID: c.CommentID,
		DebateID:  c.DebateID,
		AccountID: c.AccountID,
		UID:       c.UID,
		Stance:    c.Stance,
		Body:      c.Body,
		CreatedAt: c.CreatedAt,
	}
}

func fromDebateCommentDoc(d debateCommentDoc) api.DebateComment {
	return api.DebateComment{
		CommentID: d.CommentID,
		DebateID:  d.DebateID,
		AccountID: d.AccountID,
		UID:       d.UID,
		Stance:    d.Stance,
		Body:      d.Body,
		CreatedAt: d.CreatedAt,
	}
}

type debateDanmakuDoc struct {
	DanmakuID string `store:"danmakuId"`
	DebateID  string `store:"debateId"`
	AccountID string `store:"accountId"`
	UID       int64  `store:"uid"`
	Stance    string `store:"stance"`
	Text      string `store:"text"`
	Color     string `store:"color,omitempty"`
	CreatedAt int64  `store:"createdAt"`
}

func toDebateDanmakuDoc(m api.DebateDanmaku) debateDanmakuDoc {
	return debateDanmakuDoc{
		DanmakuID: m.DanmakuID,
		DebateID:  m.DebateID,
		AccountID: m.AccountID,
		UID:       m.UID,
		Stance:    m.Stance,
		Text:      m.Text,
		Color:     m.Color,
		CreatedAt: m.CreatedAt,
	}
}

func fromDebateDanmakuDoc(d debateDanmakuDoc) api.DebateDanmaku {
	return api.DebateDanmaku{
		DanmakuID: d.DanmakuID,
		DebateID:  d.DebateID,
		AccountID: d.AccountID,
		UID:       d.UID,
		Stance:    d.Stance,
		Text:      d.Text,
		Color:     d.Color,
		CreatedAt: d.CreatedAt,
	}
}

// --- Forms ---

type formQuestionDoc struct {
	QuestionID string   `store:"questionId"`
	Type       string   `store:"type"`
	Label      string   `store:"label"`
	Required   bool     `store:"required"`
	Options    []string `store:"options,omitempty"`
	Min        *float64 `store:"min,omitempty"`
	Max        *float64 `store:"max,omitempty"`
	MaxLength  int      `store:"maxLength,omitempty"`
}

type formDoc struct {
	FormID          string            `store:"formId"`
	OwnerAccountID  string            `store:"ownerAccountId"`
	OwnerUID        int64             `store:"ownerUid"`
	Kind            string            `store:"kind"`
	Title           string            `store:"title"`
	Description     string            `store:"description,omitempty"`
	Questions       []formQuestionDoc `store:"questions"`
	MaxQuota        int64             `store:"maxQuota"`
	RegisteredCount int64             `store:"registeredCount"`
	SubmissionCount int64             `store:"submissionCount"`
	OnePerUser      bool              `store:"onePerUser"`
	OpensAt         int64             `store:"opensAt,omitempty"`
	ClosesAt        int64             `store:"closesAt,omitempty"`
	Status          string            `store:"status"`
	CreatedAt       int64             `store:"createdAt"`
	UpdatedAt       int64             `store:"updatedAt"`
	ClosedAt        int64             `store:"closedAt,omitempty"`
}

func toFormQuestionDocs(qs []api.FormQuestion) []formQuestionDoc {
	out := make([]formQuestionDoc, len(qs))
	for i, q := range qs {
		var minPtr, maxPtr *float64
		if q.Min != nil {
			v := *q.Min
			minPtr = &v
		}
		if q.Max != nil {
			v := *q.Max
			maxPtr = &v
		}
		out[i] = formQuestionDoc{
			QuestionID: q.QuestionID,
			Type:       q.Type,
			Label:      q.Label,
			Required:   q.Required,
			Options:    append([]string{}, q.Options...),
			Min:        minPtr,
			Max:        maxPtr,
			MaxLength:  q.MaxLength,
		}
	}
	return out
}

func fromFormQuestionDocs(qs []formQuestionDoc) []api.FormQuestion {
	out := make([]api.FormQuestion, len(qs))
	for i, q := range qs {
		var minPtr, maxPtr *float64
		if q.Min != nil {
			v := *q.Min
			minPtr = &v
		}
		if q.Max != nil {
			v := *q.Max
			maxPtr = &v
		}
		out[i] = api.FormQuestion{
			QuestionID: q.QuestionID,
			Type:       q.Type,
			Label:      q.Label,
			Required:   q.Required,
			Options:    append([]string{}, q.Options...),
			Min:        minPtr,
			Max:        maxPtr,
			MaxLength:  q.MaxLength,
		}
	}
	return out
}

func toFormDoc(f api.Form) formDoc {
	return formDoc{
		FormID:          f.FormID,
		OwnerAccountID:  f.OwnerAccountID,
		OwnerUID:        f.OwnerUID,
		Kind:            f.Kind,
		Title:           f.Title,
		Description:     f.Description,
		Questions:       toFormQuestionDocs(f.Questions),
		MaxQuota:        f.MaxQuota,
		RegisteredCount: f.RegisteredCount,
		SubmissionCount: f.SubmissionCount,
		OnePerUser:      f.OnePerUser,
		OpensAt:         f.OpensAt,
		ClosesAt:        f.ClosesAt,
		Status:          f.Status,
		CreatedAt:       f.CreatedAt,
		UpdatedAt:       f.UpdatedAt,
		ClosedAt:        f.ClosedAt,
	}
}

func fromFormDoc(d formDoc) api.Form {
	return api.Form{
		FormID:          d.FormID,
		OwnerAccountID:  d.OwnerAccountID,
		OwnerUID:        d.OwnerUID,
		Kind:            d.Kind,
		Title:           d.Title,
		Description:     d.Description,
		Questions:       fromFormQuestionDocs(d.Questions),
		MaxQuota:        d.MaxQuota,
		RegisteredCount: d.RegisteredCount,
		SubmissionCount: d.SubmissionCount,
		OnePerUser:      d.OnePerUser,
		OpensAt:         d.OpensAt,
		ClosesAt:        d.ClosesAt,
		Status:          d.Status,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
		ClosedAt:        d.ClosedAt,
	}
}

type formSubmissionDoc struct {
	SubmissionID      string         `store:"submissionId"`
	FormID            string         `store:"formId"`
	AccountID         string         `store:"accountId"`
	UID               int64          `store:"uid"`
	Status            string         `store:"status"`
	EnforceOnePerUser bool           `store:"enforceOnePerUser"`
	Answers           map[string]any `store:"answers"`
	FileKeys          []string       `store:"fileKeys,omitempty"`
	CreatedAt         int64          `store:"createdAt"`
	UpdatedAt         int64          `store:"updatedAt"`
	CanceledAt        int64          `store:"canceledAt,omitempty"`
}

func normalizeAnswerValue(val any) any {
	switch v := val.(type) {
	case []any:
		out := make([]any, len(v))
		allStrings := true
		for i, item := range v {
			norm := normalizeAnswerValue(item)
			out[i] = norm
			if _, ok := norm.(string); !ok {
				allStrings = false
			}
		}
		if allStrings {
			strOut := make([]string, len(out))
			for i, item := range out {
				strOut[i] = item.(string)
			}
			return strOut
		}
		return out
	case datastore.Document:
		m := make(map[string]any, len(v))
		for k, item := range v {
			m[k] = normalizeAnswerValue(item)
		}
		return m
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, item := range v {
			m[k] = normalizeAnswerValue(item)
		}
		return m
	default:
		return val
	}
}

func fromFormSubmissionDoc(d formSubmissionDoc) api.FormSubmission {
	ans := make(map[string]any, len(d.Answers))
	for k, v := range d.Answers {
		ans[k] = normalizeAnswerValue(v)
	}
	return api.FormSubmission{
		SubmissionID:      d.SubmissionID,
		FormID:            d.FormID,
		AccountID:         d.AccountID,
		UID:               d.UID,
		Status:            d.Status,
		EnforceOnePerUser: d.EnforceOnePerUser,
		Answers:           ans,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		CanceledAt:        d.CanceledAt,
	}
}

type formExportDoc struct {
	ExportID       string `store:"exportId"`
	FormID         string `store:"formId"`
	OwnerAccountID string `store:"ownerAccountId"`
	Status         string `store:"status"`
	JobID          string `store:"jobId,omitempty"`
	ObjectKey      string `store:"objectKey,omitempty"`
	ContentType    string `store:"contentType,omitempty"`
	RowCount       int64  `store:"rowCount"`
	SizeBytes      int64  `store:"sizeBytes"`
	ErrorReason    string `store:"errorReason,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
	UpdatedAt      int64  `store:"updatedAt"`
	CompletedAt    int64  `store:"completedAt,omitempty"`
}

func fromFormExportDoc(d formExportDoc) api.FormExport {
	return api.FormExport{
		ExportID:       d.ExportID,
		FormID:         d.FormID,
		OwnerAccountID: d.OwnerAccountID,
		Status:         d.Status,
		JobID:          d.JobID,
		ObjectKey:      d.ObjectKey,
		ContentType:    d.ContentType,
		RowCount:       d.RowCount,
		SizeBytes:      d.SizeBytes,
		ErrorReason:    d.ErrorReason,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
		CompletedAt:    d.CompletedAt,
	}
}

// --- Remix Graph ---

type remixNodeDoc struct {
	WorkKind        string   `store:"workKind"`
	WorkID          string   `store:"workId"`
	RootKind        string   `store:"rootKind"`
	RootID          string   `store:"rootId"`
	ParentKind      string   `store:"parentKind"`
	ParentID        string   `store:"parentId"`
	Ancestors       []string `store:"ancestors"`
	Depth           int      `store:"depth"`
	RemixType       string   `store:"remixType"`
	RelayTopic      string   `store:"relayTopic,omitempty"`
	Note            string   `store:"note,omitempty"`
	AuthorAccountID string   `store:"authorAccountId"`
	AuthorUID       int64    `store:"authorUid"`
	ChildCount      int64    `store:"childCount"`
	CreatedAt       int64    `store:"createdAt"`
	UpdatedAt       int64    `store:"updatedAt"`
}

func toRemixNodeDoc(n api.RemixNode) remixNodeDoc {
	anc := n.Ancestors
	if anc == nil {
		anc = []string{}
	}
	return remixNodeDoc{
		WorkKind:        n.WorkKind,
		WorkID:          n.WorkID,
		RootKind:        n.RootKind,
		RootID:          n.RootID,
		ParentKind:      n.ParentKind,
		ParentID:        n.ParentID,
		Ancestors:       anc,
		Depth:           n.Depth,
		RemixType:       n.RemixType,
		RelayTopic:      n.RelayTopic,
		Note:            n.Note,
		AuthorAccountID: n.AuthorAccountID,
		AuthorUID:       n.AuthorUID,
		ChildCount:      n.ChildCount,
		CreatedAt:       n.CreatedAt,
		UpdatedAt:       n.UpdatedAt,
	}
}

func fromRemixNodeDoc(d remixNodeDoc) api.RemixNode {
	anc := make([]string, len(d.Ancestors))
	copy(anc, d.Ancestors)
	return api.RemixNode{
		WorkKind:        d.WorkKind,
		WorkID:          d.WorkID,
		RootKind:        d.RootKind,
		RootID:          d.RootID,
		ParentKind:      d.ParentKind,
		ParentID:        d.ParentID,
		Ancestors:       anc,
		Depth:           d.Depth,
		RemixType:       d.RemixType,
		RelayTopic:      d.RelayTopic,
		Note:            d.Note,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		ChildCount:      d.ChildCount,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

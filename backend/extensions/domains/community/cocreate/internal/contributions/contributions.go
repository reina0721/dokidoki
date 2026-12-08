// Package contributions builds passive cross-domain contribution adapters owned by
// domains.cocreate: comments.targets@1, content.embed-resolvers@1, search.sources@1,
// dataexport.sources@1, and accounts.cleanup@1.
package contributions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func summarize(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func firstPollCover(p api.Poll) string {
	for _, opt := range p.Options {
		if opt.ImageKey != "" {
			return opt.ImageKey
		}
	}
	return ""
}

// --- comments.targets@1 ---

func NewPollCommentTargetResolver(st api.Store, clk clock.Source) content.TargetResolver {
	return content.TargetResolver{
		TargetType: "poll",
		Resolve: func(ctx context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			id := strings.TrimSpace(ref)
			if id == "" {
				return content.ResolvedTarget{}, false, nil
			}
			p, err := st.GetPoll(ctx, id)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			now := clock.Now(clk).UTC().UnixMilli()
			mode := "open"
			if p.Status != api.PollStatusOpen || (p.ClosesAt > 0 && now >= p.ClosesAt) {
				mode = "closed"
			}
			return content.ResolvedTarget{
				TargetType:     "poll",
				TargetID:       p.PollID,
				OwnerAccountID: p.CreatorAccountID,
				OwnerUID:       p.CreatorUID,
				Accessible:     true,
				Policy:         content.CommentPolicy{Mode: mode},
			}, true, nil
		},
	}
}

func NewDebateCommentTargetResolver(st api.Store, clk clock.Source) content.TargetResolver {
	return content.TargetResolver{
		TargetType: "debate",
		Resolve: func(ctx context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			id := strings.TrimSpace(ref)
			if id == "" {
				return content.ResolvedTarget{}, false, nil
			}
			d, err := st.GetDebate(ctx, id)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			now := clock.Now(clk).UTC().UnixMilli()
			mode := "open"
			if d.Status != api.DebateStatusOpen || (d.ClosesAt > 0 && now >= d.ClosesAt) {
				mode = "closed"
			}
			return content.ResolvedTarget{
				TargetType:     "debate",
				TargetID:       d.DebateID,
				OwnerAccountID: d.CreatorAccountID,
				OwnerUID:       d.CreatorUID,
				Accessible:     true,
				Policy:         content.CommentPolicy{Mode: mode},
			}, true, nil
		},
	}
}

func NewFormCommentTargetResolver(st api.Store, clk clock.Source) content.TargetResolver {
	return content.TargetResolver{
		TargetType: "form",
		Resolve: func(ctx context.Context, ref, _, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			id := strings.TrimSpace(ref)
			if id == "" {
				return content.ResolvedTarget{}, false, nil
			}
			f, err := st.GetForm(ctx, id)
			if errors.Is(err, api.ErrNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			now := clock.Now(clk).UTC().UnixMilli()
			mode := "open"
			if f.Status != api.FormStatusOpen || (f.ClosesAt > 0 && now >= f.ClosesAt) {
				mode = "closed"
			}
			return content.ResolvedTarget{
				TargetType:     "form",
				TargetID:       f.FormID,
				OwnerAccountID: f.OwnerAccountID,
				OwnerUID:       f.OwnerUID,
				Accessible:     true,
				Policy:         content.CommentPolicy{Mode: mode},
			}, true, nil
		},
	}
}

// --- content.embed-resolvers@1 ---

func NewPollEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "poll",
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil {
				return out, nil
			}
			polls, err := st.BatchGetPolls(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				p, ok := polls[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: "poll", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      "poll",
					ID:        p.PollID,
					Title:     p.Title,
					Summary:   summarize(p.Description, 200),
					CoverURL:  firstPollCover(p),
					AuthorUID: p.CreatorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

func NewDebateEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "debate",
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil {
				return out, nil
			}
			debates, err := st.BatchGetDebates(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				d, ok := debates[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: "debate", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				summary := d.Description
				if summary == "" {
					summary = d.RedLabel + " vs " + d.BlueLabel
				}
				out[id] = content.EmbedCard{
					Kind:      "debate",
					ID:        d.DebateID,
					Title:     d.Title,
					Summary:   summarize(summary, 200),
					AuthorUID: d.CreatorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

func NewFormEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: "form",
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil {
				return out, nil
			}
			forms, err := st.BatchGetForms(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				f, ok := forms[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: "form", ID: id, Available: false, Reason: "not_found"}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      "form",
					ID:        f.FormID,
					Title:     f.Title,
					Summary:   summarize(f.Description, 200),
					AuthorUID: f.OwnerUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// --- search.sources@1 ---

func NewSearchSource(st api.Store, kind string) content.SearchSource {
	return content.SearchSource{
		Kind: kind,
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			return st.SearchLocal(ctx, kind, q)
		},
	}
}

// --- dataexport.sources@1 ---

func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "cocreate",
		Filename: "cocreate-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"polls":[],"pollVotes":[],"debates":[],"debateStances":[],"debateComments":[],"debateDanmaku":[],"forms":[],"formSubmissions":[],"remixes":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// --- accounts.cleanup@1 ---

func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "cocreate",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	polls := make([]map[string]any, 0, len(b.Polls))
	for _, p := range b.Polls {
		polls = append(polls, map[string]any{
			"pollId":        p.PollID,
			"title":         p.Title,
			"selectionMode": p.SelectionMode,
			"anonymous":     p.Anonymous,
			"status":        p.Status,
			"totalVoters":   p.TotalVoters,
			"createdAt":     p.CreatedAt,
		})
	}
	votes := make([]map[string]any, 0, len(b.PollVotes))
	for _, v := range b.PollVotes {
		votes = append(votes, map[string]any{
			"pollId":    v.PollID,
			"optionIds": v.OptionIDs,
			"createdAt": v.CreatedAt,
		})
	}
	debates := make([]map[string]any, 0, len(b.Debates))
	for _, d := range b.Debates {
		debates = append(debates, map[string]any{
			"debateId":     d.DebateID,
			"title":        d.Title,
			"redLabel":     d.RedLabel,
			"blueLabel":    d.BlueLabel,
			"status":       d.Status,
			"winnerStance": d.WinnerStance,
			"createdAt":    d.CreatedAt,
		})
	}
	stances := make([]map[string]any, 0, len(b.DebateStances))
	for _, st := range b.DebateStances {
		stances = append(stances, map[string]any{
			"debateId":   st.DebateID,
			"stance":     st.Stance,
			"switchedAt": st.SwitchedAt,
			"createdAt":  st.CreatedAt,
		})
	}
	comments := make([]map[string]any, 0, len(b.DebateComments))
	for _, c := range b.DebateComments {
		comments = append(comments, map[string]any{
			"commentId": c.CommentID,
			"debateId":  c.DebateID,
			"stance":    c.Stance,
			"body":      c.Body,
			"createdAt": c.CreatedAt,
		})
	}
	danmaku := make([]map[string]any, 0, len(b.DebateDanmaku))
	for _, m := range b.DebateDanmaku {
		danmaku = append(danmaku, map[string]any{
			"danmakuId": m.DanmakuID,
			"debateId":  m.DebateID,
			"stance":    m.Stance,
			"text":      m.Text,
			"color":     m.Color,
			"createdAt": m.CreatedAt,
		})
	}
	forms := make([]map[string]any, 0, len(b.Forms))
	for _, f := range b.Forms {
		forms = append(forms, map[string]any{
			"formId":          f.FormID,
			"kind":            f.Kind,
			"title":           f.Title,
			"status":          f.Status,
			"maxQuota":        f.MaxQuota,
			"registeredCount": f.RegisteredCount,
			"createdAt":       f.CreatedAt,
		})
	}
	subs := make([]map[string]any, 0, len(b.FormSubmissions))
	for _, s := range b.FormSubmissions {
		subs = append(subs, map[string]any{
			"submissionId": s.SubmissionID,
			"formId":       s.FormID,
			"status":       s.Status,
			"answers":      s.Answers,
			"createdAt":    s.CreatedAt,
			"canceledAt":   s.CanceledAt,
		})
	}
	remixes := make([]map[string]any, 0, len(b.RemixNodes))
	for _, r := range b.RemixNodes {
		remixes = append(remixes, map[string]any{
			"workKind":   r.WorkKind,
			"workId":     r.WorkID,
			"parentKind": r.ParentKind,
			"parentId":   r.ParentID,
			"remixType":  r.RemixType,
			"relayTopic": r.RelayTopic,
			"note":       r.Note,
			"depth":      r.Depth,
			"createdAt":  r.CreatedAt,
		})
	}
	return json.MarshalIndent(map[string]any{
		"polls":           polls,
		"pollVotes":       votes,
		"debates":         debates,
		"debateStances":   stances,
		"debateComments":  comments,
		"debateDanmaku":   danmaku,
		"forms":           forms,
		"formSubmissions": subs,
		"remixes":         remixes,
	}, "", "  ")
}

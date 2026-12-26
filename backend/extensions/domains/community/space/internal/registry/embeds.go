package registry

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

type EmbedResolvers struct {
	items map[string]content.EmbedResolver
}

func NewEmbedResolvers() *EmbedResolvers {
	return &EmbedResolvers{items: map[string]content.EmbedResolver{}}
}

func (*EmbedResolvers) EmbedKind(r content.EmbedResolver) string {
	return strings.ToLower(strings.TrimSpace(r.Kind))
}

func (e *EmbedResolvers) AddEmbedResolver(r content.EmbedResolver) error {
	kind := e.EmbedKind(r)
	if kind == "" || r.BatchResolve == nil {
		return errors.New("invalid embed resolver")
	}
	if _, dup := e.items[kind]; dup {
		return errors.New("duplicate embed resolver kind: " + kind)
	}
	r.Kind = kind
	e.items[kind] = r
	return nil
}

type SealedEmbeds struct {
	items map[string]content.EmbedResolver
}

func (e *EmbedResolvers) Seal() *SealedEmbeds {
	copied := make(map[string]content.EmbedResolver, len(e.items))
	for k, v := range e.items {
		copied[k] = v
	}
	return &SealedEmbeds{items: copied}
}

func fallbackEmbedKinds(kind string) []string {
	switch kind {
	case "post":
		return []string{"post", "article", "circle_post"}
	case "circle_post":
		return []string{"circle_post", "article", "post"}
	case "wiki":
		return []string{"wiki", "entry"}
	case "qa":
		return []string{"qa", "question"}
	default:
		return []string{kind}
	}
}

func (s *SealedEmbeds) BatchResolveEmbeds(ctx context.Context, viewerAccountID string, refs []content.EmbedRef) (map[string]content.EmbedCard, error) {
	out := make(map[string]content.EmbedCard, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	byKind := map[string][]string{}
	for _, ref := range refs {
		kind := strings.ToLower(strings.TrimSpace(ref.Kind))
		id := strings.TrimSpace(ref.ID)
		if kind == "" || id == "" {
			continue
		}
		if !slices.Contains(byKind[kind], id) {
			byKind[kind] = append(byKind[kind], id)
		}
	}
	for kind, ids := range byKind {
		cands := fallbackEmbedKinds(kind)
		var anySupported bool
		unresolved := slices.Clone(ids)
		for _, cand := range cands {
			if len(unresolved) == 0 {
				break
			}
			resolver, ok := s.items[cand]
			if !ok {
				continue
			}
			anySupported = true
			cards, err := resolver.BatchResolve(ctx, viewerAccountID, unresolved)
			if err != nil {
				return nil, err
			}
			var stillMissing []string
			for _, id := range unresolved {
				if card, found := cards[id]; found && (card.Available || card.Reason != "not_found") {
					card.Kind = kind
					out[kind+":"+id] = card
				} else {
					stillMissing = append(stillMissing, id)
				}
			}
			unresolved = stillMissing
		}
		if !anySupported {
			for _, id := range ids {
				out[kind+":"+id] = content.EmbedCard{Kind: kind, ID: id, Available: false, Reason: "unsupported_kind"}
			}
			continue
		}
		for _, id := range unresolved {
			if _, ok := out[kind+":"+id]; !ok {
				out[kind+":"+id] = content.EmbedCard{Kind: kind, ID: id, Available: false, Reason: "not_found"}
			}
		}
	}
	return out, nil
}

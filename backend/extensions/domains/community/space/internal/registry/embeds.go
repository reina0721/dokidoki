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
		resolver, ok := s.items[kind]
		if !ok {
			for _, id := range ids {
				out[kind+":"+id] = content.EmbedCard{Kind: kind, ID: id, Available: false, Reason: "unsupported_kind"}
			}
			continue
		}
		cards, err := resolver.BatchResolve(ctx, viewerAccountID, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if card, found := cards[id]; found {
				out[kind+":"+id] = card
			} else {
				out[kind+":"+id] = content.EmbedCard{Kind: kind, ID: id, Available: false, Reason: "unavailable"}
			}
		}
	}
	return out, nil
}

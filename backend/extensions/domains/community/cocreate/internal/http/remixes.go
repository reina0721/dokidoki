package httpapi

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

const (
	maxRemixWorkIDLen  = 128
	maxRelayTopicRunes = 80
	maxRemixNoteRunes  = 500
)

var workKindRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func validWorkRef(kind, id string) (string, string, bool) {
	k := strings.ToLower(strings.TrimSpace(kind))
	i := strings.TrimSpace(id)
	if !workKindRe.MatchString(k) || i == "" || len(i) > maxRemixWorkIDLen || strings.ContainsAny(i, ":\r\n\t ") {
		return "", "", false
	}
	return k, i, true
}

func (h Handlers) createRemix(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.ensureEnabled(w, r)
	if !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	var in createRemixRequest
	if !h.decodeRequiredJSON(w, r, &in) {
		return
	}
	workKind, workID, validChild := validWorkRef(in.WorkKind, in.WorkID)
	parentKind, parentID, validParent := validWorkRef(in.ParentKind, in.ParentID)
	if !validChild || !validParent {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	remixType, validType := api.NormalizeRemixType(in.RemixType)
	if !validType {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	relayTopic := strings.TrimSpace(in.RelayTopic)
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(relayTopic) > maxRelayTopicRunes || utf8.RuneCountInString(note) > maxRemixNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	if relayTopic != "" {
		relayTopic, ok = h.filterText(r.Context(), relayTopic)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
			return
		}
	}
	if note != "" {
		note, ok = h.filterText(r.Context(), note)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.content_blocked")
			return
		}
	}

	// Best-effort ownership check via optional space.work-lookup@1 when child work is registered in space.
	if h.Works != nil {
		if work, found, wErr := h.Works.ResolveWork(r.Context(), p.AccountID, workKind, workID); wErr == nil && found {
			if work.AuthorAccountID != "" && work.AuthorAccountID != p.AccountID && !h.isModeratorAccount(r.Context(), p.AccountID) {
				h.writeErr(w, r, http.StatusForbidden, "cocreate.forbidden")
				return
			}
		}
	}

	node, err := h.Store.CreateRemix(r.Context(), api.CreateRemixInput{
		WorkKind:        workKind,
		WorkID:          workID,
		ParentKind:      parentKind,
		ParentID:        parentID,
		RemixType:       remixType,
		RelayTopic:      relayTopic,
		Note:            note,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		MaxRemixDepth:   cfg.MaxRemixDepth,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateRemixNodes(r.Context(), p.AccountID, []api.RemixNode{node})
	h.Responder.Created(w, r, toRemixNodeDTO(node, cards))
}

func (h Handlers) deleteRemix(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.ensureEnabled(w, r); !ok {
		return
	}
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	workKind, workID, valid := validWorkRef(r.PathValue("workKind"), r.PathValue("workId"))
	if !valid {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	err := h.Store.DeleteRemix(r.Context(), workKind, workID, p.AccountID, h.isModeratorAccount(r.Context(), p.AccountID), h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.recordAudit(r.Context(), auditRemixDelete, p, audit.Allowed, audit.Ref("remix", workKind+":"+workID))
	h.Responder.NoContent(w, r)
}

func (h Handlers) getRemixLineage(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	workKind, workID, valid := validWorkRef(r.PathValue("workKind"), r.PathValue("workId"))
	if !valid {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	childLimit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_pagination")
			return
		}
		childLimit = v
	}
	lineage, err := h.Store.GetRemixLineage(r.Context(), workKind, workID, childLimit)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	var cards map[string]content.EmbedCard
	if strings.ToLower(strings.TrimSpace(r.URL.Query().Get("hydrate"))) != "false" {
		allNodes := make([]api.RemixNode, 0, len(lineage.Ancestors)+1+len(lineage.Children))
		allNodes = append(allNodes, lineage.Ancestors...)
		allNodes = append(allNodes, lineage.Node)
		allNodes = append(allNodes, lineage.Children...)
		cards = h.hydrateRemixNodes(r.Context(), viewerID(viewer), allNodes)
	}

	ancDTOs := make([]remixNodeDTO, len(lineage.Ancestors))
	for i, n := range lineage.Ancestors {
		ancDTOs[i] = toRemixNodeDTO(n, cards)
	}
	childDTOs := make([]remixNodeDTO, len(lineage.Children))
	for i, n := range lineage.Children {
		childDTOs[i] = toRemixNodeDTO(n, cards)
	}
	h.Responder.OK(w, r, remixLineageDTO{
		Ancestors: ancDTOs,
		Node:      toRemixNodeDTO(lineage.Node, cards),
		Children:  childDTOs,
		HasMore:   lineage.HasMore,
	})
}

func (h Handlers) getRemixTree(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	workKind, workID, valid := validWorkRef(r.PathValue("workKind"), r.PathValue("workId"))
	if !valid {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
		return
	}
	cfg := h.settings(r.Context())
	maxDepth := 4
	if raw := strings.TrimSpace(r.URL.Query().Get("maxDepth")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		if v > cfg.MaxRemixDepth {
			v = cfg.MaxRemixDepth
		}
		maxDepth = v
	}
	maxNodes := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("maxNodes")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 500 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "cocreate.invalid_input")
			return
		}
		maxNodes = v
	}

	tree, err := h.Store.GetRemixTree(r.Context(), workKind, workID, maxDepth, maxNodes)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	var cards map[string]content.EmbedCard
	if strings.ToLower(strings.TrimSpace(r.URL.Query().Get("hydrate"))) != "false" {
		allNodes := make([]api.RemixNode, 0, 1+len(tree.Nodes))
		allNodes = append(allNodes, tree.Root)
		allNodes = append(allNodes, tree.Nodes...)
		cards = h.hydrateRemixNodes(r.Context(), viewerID(viewer), allNodes)
	}

	nodeDTOs := make([]remixNodeDTO, len(tree.Nodes))
	for i, n := range tree.Nodes {
		nodeDTOs[i] = toRemixNodeDTO(n, cards)
	}
	h.Responder.OK(w, r, remixTreeDTO{
		Root:          toRemixNodeDTO(tree.Root, cards),
		Nodes:         nodeDTOs,
		Truncated:     tree.Truncated,
		TotalReturned: len(nodeDTOs),
	})
}

func (h Handlers) hydrateRemixNodes(ctx context.Context, viewerAccountID string, nodes []api.RemixNode) map[string]content.EmbedCard {
	if h.Embeds == nil || len(nodes) == 0 {
		return nil
	}
	refs := make([]content.EmbedRef, 0, len(nodes))
	seen := make(map[string]struct{}, len(nodes))
	for _, n := range nodes {
		k := n.WorkKind + ":" + n.WorkID
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		refs = append(refs, content.EmbedRef{Kind: n.WorkKind, ID: n.WorkID})
	}
	cards, err := h.Embeds.BatchResolveEmbeds(ctx, viewerAccountID, refs)
	if err != nil {
		return nil
	}
	return cards
}

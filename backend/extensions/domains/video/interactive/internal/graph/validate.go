// Package graph validates interactive video branching graph structure and ending reachability.
package graph

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
)

const (
	MaxNodes          = 200
	MaxChoicesPerNode = 8
	MaxIDRunes        = 64
	MaxTitleRunes     = 120
	MaxExprRunes      = 256
)

func validCode(s string) bool {
	if s == "" || len(s) > MaxIDRunes {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// Validate normalizes and strictly validates graph bounds, referential integrity,
// valid part references, unique ending codes, and BFS reachability to at least one ending.
func Validate(in api.Graph, validPartIDs []string) (api.Graph, error) {
	entryID := strings.TrimSpace(in.EntryNodeID)
	if entryID == "" || utf8.RuneCountInString(entryID) > MaxIDRunes {
		return api.Graph{}, fmt.Errorf("%w: invalid entryNodeId", api.ErrInvalidGraph)
	}
	if len(in.Nodes) == 0 || len(in.Nodes) > MaxNodes {
		return api.Graph{}, fmt.Errorf("%w: nodes count must be between 1 and %d", api.ErrInvalidGraph, MaxNodes)
	}

	partSet := make(map[string]struct{}, len(validPartIDs))
	for _, pid := range validPartIDs {
		partSet[strings.TrimSpace(pid)] = struct{}{}
	}

	nodesByID := make(map[string]api.Node, len(in.Nodes))
	endingCodes := make(map[string]struct{})
	normalizedNodes := make([]api.Node, 0, len(in.Nodes))

	for _, raw := range in.Nodes {
		nodeID := strings.TrimSpace(raw.NodeID)
		partID := strings.TrimSpace(raw.PartID)
		title := strings.TrimSpace(raw.Title)
		if nodeID == "" || utf8.RuneCountInString(nodeID) > MaxIDRunes {
			return api.Graph{}, fmt.Errorf("%w: invalid nodeId", api.ErrInvalidGraph)
		}
		if _, dup := nodesByID[nodeID]; dup {
			return api.Graph{}, fmt.Errorf("%w: duplicate nodeId %s", api.ErrInvalidGraph, nodeID)
		}
		if partID == "" || utf8.RuneCountInString(partID) > MaxIDRunes {
			return api.Graph{}, fmt.Errorf("%w: invalid partId on node %s", api.ErrInvalidGraph, nodeID)
		}
		if len(partSet) > 0 {
			if _, ok := partSet[partID]; !ok {
				return api.Graph{}, fmt.Errorf("%w: unknown partId %s on node %s", api.ErrInvalidGraph, partID, nodeID)
			}
		}
		if utf8.RuneCountInString(title) > MaxTitleRunes {
			return api.Graph{}, fmt.Errorf("%w: node title too long", api.ErrInvalidGraph)
		}
		if len(raw.Choices) > MaxChoicesPerNode {
			return api.Graph{}, fmt.Errorf("%w: node %s exceeds %d choices", api.ErrInvalidGraph, nodeID, MaxChoicesPerNode)
		}
		endingCode := strings.TrimSpace(raw.EndingCode)
		endingTitle := strings.TrimSpace(raw.EndingTitle)
		if raw.IsEnding {
			if !validCode(endingCode) || utf8.RuneCountInString(endingTitle) > MaxTitleRunes {
				return api.Graph{}, fmt.Errorf("%w: ending node %s requires valid endingCode", api.ErrInvalidGraph, nodeID)
			}
			if _, dup := endingCodes[endingCode]; dup {
				return api.Graph{}, fmt.Errorf("%w: duplicate endingCode %s", api.ErrInvalidGraph, endingCode)
			}
			endingCodes[endingCode] = struct{}{}
		} else {
			endingCode = ""
			endingTitle = ""
		}

		choices := make([]api.Choice, 0, len(raw.Choices))
		choiceIDs := make(map[string]struct{}, len(raw.Choices))
		for _, ch := range raw.Choices {
			cid := strings.TrimSpace(ch.ChoiceID)
			label := strings.TrimSpace(ch.Label)
			target := strings.TrimSpace(ch.TargetNodeID)
			expr := strings.TrimSpace(ch.ConditionExpr)
			if cid == "" || utf8.RuneCountInString(cid) > MaxIDRunes {
				return api.Graph{}, fmt.Errorf("%w: invalid choiceId on node %s", api.ErrInvalidGraph, nodeID)
			}
			if _, dup := choiceIDs[cid]; dup {
				return api.Graph{}, fmt.Errorf("%w: duplicate choiceId %s on node %s", api.ErrInvalidGraph, cid, nodeID)
			}
			choiceIDs[cid] = struct{}{}
			if label == "" || utf8.RuneCountInString(label) > MaxTitleRunes {
				return api.Graph{}, fmt.Errorf("%w: invalid choice label on node %s", api.ErrInvalidGraph, nodeID)
			}
			if target == "" || utf8.RuneCountInString(target) > MaxIDRunes {
				return api.Graph{}, fmt.Errorf("%w: invalid targetNodeId on node %s", api.ErrInvalidGraph, nodeID)
			}
			if utf8.RuneCountInString(expr) > MaxExprRunes {
				return api.Graph{}, fmt.Errorf("%w: conditionExpr too long", api.ErrInvalidGraph)
			}
			if math.IsNaN(ch.TriggerAtSeconds) || math.IsInf(ch.TriggerAtSeconds, 0) || ch.TriggerAtSeconds < 0 {
				return api.Graph{}, fmt.Errorf("%w: invalid triggerAtSeconds", api.ErrInvalidGraph)
			}
			if math.IsNaN(ch.DurationSeconds) || math.IsInf(ch.DurationSeconds, 0) || ch.DurationSeconds <= 0 {
				return api.Graph{}, fmt.Errorf("%w: invalid durationSeconds", api.ErrInvalidGraph)
			}
			choices = append(choices, api.Choice{
				ChoiceID:         cid,
				Label:            label,
				TriggerAtSeconds: ch.TriggerAtSeconds,
				DurationSeconds:  ch.DurationSeconds,
				TargetNodeID:     target,
				ConditionExpr:    expr,
			})
		}

		node := api.Node{
			NodeID:      nodeID,
			PartID:      partID,
			Title:       title,
			IsEnding:    raw.IsEnding,
			EndingCode:  endingCode,
			EndingTitle: endingTitle,
			Choices:     choices,
		}
		nodesByID[nodeID] = node
		normalizedNodes = append(normalizedNodes, node)
	}

	if _, ok := nodesByID[entryID]; !ok {
		return api.Graph{}, fmt.Errorf("%w: entryNodeId %s does not exist", api.ErrInvalidGraph, entryID)
	}

	// Verify every choice target exists in the node table.
	for _, n := range normalizedNodes {
		for _, ch := range n.Choices {
			if _, ok := nodesByID[ch.TargetNodeID]; !ok {
				return api.Graph{}, fmt.Errorf("%w: targetNodeId %s does not exist", api.ErrInvalidGraph, ch.TargetNodeID)
			}
		}
	}

	// BFS from entryNodeId to ensure at least one ending node is reachable.
	visited := map[string]bool{entryID: true}
	queue := []string{entryID}
	reachableEnding := false
	for len(queue) > 0 {
		curID := queue[0]
		queue = queue[1:]
		cur := nodesByID[curID]
		if cur.IsEnding {
			reachableEnding = true
		}
		for _, ch := range cur.Choices {
			if !visited[ch.TargetNodeID] {
				visited[ch.TargetNodeID] = true
				queue = append(queue, ch.TargetNodeID)
			}
		}
	}
	if !reachableEnding {
		return api.Graph{}, fmt.Errorf("%w: at least one ending node must be reachable from entryNodeId", api.ErrInvalidGraph)
	}

	out := api.Graph{
		VideoUUID:   strings.ToLower(strings.TrimSpace(in.VideoUUID)),
		EntryNodeID: entryID,
		Nodes:       slices.Clone(normalizedNodes),
		UpdatedAt:   in.UpdatedAt,
	}
	return out, nil
}

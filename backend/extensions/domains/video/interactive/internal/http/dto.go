package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
)

type ChoiceDTO struct {
	ChoiceID         string  `json:"choiceId"`
	Label            string  `json:"label"`
	TriggerAtSeconds float64 `json:"triggerAtSeconds"`
	DurationSeconds  float64 `json:"durationSeconds"`
	TargetNodeID     string  `json:"targetNodeId"`
	ConditionExpr    string  `json:"conditionExpr,omitempty"`
}

type NodeDTO struct {
	NodeID      string      `json:"nodeId"`
	PartID      string      `json:"partId"`
	Title       string      `json:"title,omitempty"`
	IsEnding    bool        `json:"isEnding"`
	EndingCode  string      `json:"endingCode,omitempty"`
	EndingTitle string      `json:"endingTitle,omitempty"`
	Choices     []ChoiceDTO `json:"choices"`
}

type PutGraphRequest struct {
	EntryNodeID string    `json:"entryNodeId"`
	Nodes       []NodeDTO `json:"nodes"`
}

type GraphData struct {
	VideoUUID   string    `json:"videoUuid"`
	EntryNodeID string    `json:"entryNodeId"`
	Nodes       []NodeDTO `json:"nodes"`
	UpdatedAt   string    `json:"updatedAt,omitempty"`
}

type ReachEndingData struct {
	VideoUUID    string `json:"videoUuid"`
	EndingCode   string `json:"endingCode"`
	NewlyReached bool   `json:"newlyReached"`
	ReachCount   int64  `json:"reachCount"`
	ReachedAt    string `json:"reachedAt,omitempty"`
}

type EndingStatData struct {
	EndingCode  string  `json:"endingCode"`
	EndingTitle string  `json:"endingTitle,omitempty"`
	ReachCount  int64   `json:"reachCount"`
	Percentage  float64 `json:"percentage"`
}

type GraphStatsData struct {
	VideoUUID            string           `json:"videoUuid"`
	TotalReaches         int64            `json:"totalReaches"`
	Endings              []EndingStatData `json:"endings"`
	ViewerReachedEndings []string         `json:"viewerReachedEndings"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toGraphData(g api.Graph) GraphData {
	nodes := make([]NodeDTO, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		choices := make([]ChoiceDTO, 0, len(n.Choices))
		for _, c := range n.Choices {
			choices = append(choices, ChoiceDTO{
				ChoiceID:         c.ChoiceID,
				Label:            c.Label,
				TriggerAtSeconds: c.TriggerAtSeconds,
				DurationSeconds:  c.DurationSeconds,
				TargetNodeID:     c.TargetNodeID,
				ConditionExpr:    c.ConditionExpr,
			})
		}
		nodes = append(nodes, NodeDTO{
			NodeID:      n.NodeID,
			PartID:      n.PartID,
			Title:       n.Title,
			IsEnding:    n.IsEnding,
			EndingCode:  n.EndingCode,
			EndingTitle: n.EndingTitle,
			Choices:     choices,
		})
	}
	return GraphData{
		VideoUUID:   g.VideoUUID,
		EntryNodeID: g.EntryNodeID,
		Nodes:       nodes,
		UpdatedAt:   formatMillis(g.UpdatedAt),
	}
}

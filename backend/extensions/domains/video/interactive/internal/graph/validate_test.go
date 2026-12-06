package graph

import (
	"errors"
	"strconv"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
)

func TestValidateGraphIntegrityAndBFSReachability(t *testing.T) {
	valid := api.Graph{
		VideoUUID:   "vid-1",
		EntryNodeID: "start",
		Nodes: []api.Node{
			{
				NodeID: "start",
				PartID: "1",
				Title:  "Intro",
				Choices: []api.Choice{
					{ChoiceID: "c1", Label: "Left", TriggerAtSeconds: 10, DurationSeconds: 5, TargetNodeID: "end_good"},
					{ChoiceID: "c2", Label: "Loop", TriggerAtSeconds: 10, DurationSeconds: 5, TargetNodeID: "start"},
				},
			},
			{
				NodeID:      "end_good",
				PartID:      "2",
				Title:       "Victory",
				IsEnding:    true,
				EndingCode:  "good_end",
				EndingTitle: "True Ending",
			},
		},
	}
	if _, err := Validate(valid, []string{"1", "2"}); err != nil {
		t.Fatalf("valid graph failed: %v", err)
	}

	// Unknown partId fails when video parts are provided.
	if _, err := Validate(valid, []string{"1"}); !errors.Is(err, api.ErrInvalidGraph) {
		t.Fatalf("expected invalid graph for unknown partId, got %v", err)
	}

	// Cycle with NO reachable ending fails BFS check.
	noReachableEnding := api.Graph{
		VideoUUID:   "vid-1",
		EntryNodeID: "a",
		Nodes: []api.Node{
			{NodeID: "a", PartID: "1", Choices: []api.Choice{{ChoiceID: "c1", Label: "Go B", TriggerAtSeconds: 1, DurationSeconds: 3, TargetNodeID: "b"}}},
			{NodeID: "b", PartID: "1", Choices: []api.Choice{{ChoiceID: "c1", Label: "Go A", TriggerAtSeconds: 1, DurationSeconds: 3, TargetNodeID: "a"}}},
			{NodeID: "orphan_end", PartID: "1", IsEnding: true, EndingCode: "unreachable"},
		},
	}
	if _, err := Validate(noReachableEnding, nil); !errors.Is(err, api.ErrInvalidGraph) {
		t.Fatalf("expected invalid graph when ending is unreachable, got %v", err)
	}

	// Dangling targetNodeId fails.
	dangling := api.Graph{
		VideoUUID:   "vid-1",
		EntryNodeID: "a",
		Nodes: []api.Node{
			{NodeID: "a", PartID: "1", IsEnding: true, EndingCode: "e1", Choices: []api.Choice{{ChoiceID: "c1", Label: "Ghost", TriggerAtSeconds: 1, DurationSeconds: 2, TargetNodeID: "missing"}}},
		},
	}
	if _, err := Validate(dangling, nil); !errors.Is(err, api.ErrInvalidGraph) {
		t.Fatalf("expected invalid graph on dangling targetNodeId, got %v", err)
	}

	// Exceeding MaxNodes fails.
	tooMany := api.Graph{VideoUUID: "vid-1", EntryNodeID: "n0", Nodes: make([]api.Node, 0, MaxNodes+1)}
	for i := 0; i <= MaxNodes; i++ {
		tooMany.Nodes = append(tooMany.Nodes, api.Node{NodeID: "n" + strconv.Itoa(i), PartID: "1", IsEnding: i == 0, EndingCode: "e0"})
	}
	if _, err := Validate(tooMany, nil); !errors.Is(err, api.ErrInvalidGraph) {
		t.Fatalf("expected invalid graph for >%d nodes, got %v", MaxNodes, err)
	}

	// Exceeding MaxChoicesPerNode fails.
	tooManyChoices := api.Node{NodeID: "n0", PartID: "1", IsEnding: true, EndingCode: "e0"}
	for i := 0; i <= MaxChoicesPerNode; i++ {
		tooManyChoices.Choices = append(tooManyChoices.Choices, api.Choice{
			ChoiceID: "c" + strconv.Itoa(i), Label: "Opt", TriggerAtSeconds: 1, DurationSeconds: 2, TargetNodeID: "n0",
		})
	}
	if _, err := Validate(api.Graph{VideoUUID: "vid-1", EntryNodeID: "n0", Nodes: []api.Node{tooManyChoices}}, nil); !errors.Is(err, api.ErrInvalidGraph) {
		t.Fatalf("expected invalid graph for >%d choices, got %v", MaxChoicesPerNode, err)
	}
}

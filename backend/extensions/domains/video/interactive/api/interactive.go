package api

import (
	"context"
	"errors"
)

var (
	ErrNotFound       = errors.New("interactive graph not found")
	ErrEndingNotFound = errors.New("interactive ending not found")
	ErrInvalidGraph   = errors.New("invalid interactive video graph")
)

type Choice struct {
	ChoiceID         string
	Label            string
	TriggerAtSeconds float64
	DurationSeconds  float64
	TargetNodeID     string
	ConditionExpr    string
}

type Node struct {
	NodeID      string
	PartID      string
	Title       string
	IsEnding    bool
	EndingCode  string
	EndingTitle string
	Choices     []Choice
}

type Graph struct {
	VideoUUID   string
	EntryNodeID string
	Nodes       []Node
	UpdatedAt   int64
}

type EndingStat struct {
	EndingCode  string
	EndingTitle string
	ReachCount  int64
	Percentage  float64
}

type ReachResult struct {
	VideoUUID    string
	EndingCode   string
	NewlyReached bool
	ReachCount   int64
	ReachedAt    int64
}

type GraphStats struct {
	VideoUUID            string
	TotalReaches         int64
	Endings              []EndingStat
	ViewerReachedEndings []string
}

type Store interface {
	GetGraph(ctx context.Context, videoUUID string) (Graph, error)
	UpsertGraph(ctx context.Context, g Graph) (Graph, error)
	DeleteGraph(ctx context.Context, videoUUID string) error
	RecordEndingReach(ctx context.Context, videoUUID, accountID, endingCode string, now int64) (ReachResult, error)
	GetStats(ctx context.Context, videoUUID, viewerAccountID string) (GraphStats, error)
}

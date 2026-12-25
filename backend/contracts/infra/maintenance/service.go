package maintenance

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnknownTarget      = errors.New("maintenance target not found")
	ErrInvalidMode        = errors.New("invalid maintenance mode")
	ErrRunnerUnavailable  = errors.New("maintenance repair runner unavailable")
)

// FindingEntry represents one bounded index-inspection observation returned by Service.Inspect.
type FindingEntry struct {
	ID    string `json:"id"`
	Class string `json:"class"`
	Field string `json:"field,omitempty"`
	Type  string `json:"type,omitempty"`
	Count int64  `json:"count"`
}

// RetentionEntry represents one bounded retention count row returned by Service.Retention.
type RetentionEntry struct {
	Owner string `json:"owner"`
	View  string `json:"view"`
	Class string `json:"class"`
	Count int64  `json:"count"`
}

// Catalog lists all registered inspection, repair, and retention IDs in deterministic order.
type Catalog struct {
	Inspections []string `json:"inspections"`
	Repairs     []string `json:"repairs"`
	Reports     []string `json:"reports"`
}

// Report captures the structured result of one online maintenance run.
type Report struct {
	Mode        string           `json:"mode"`
	Failure     string           `json:"failure,omitempty"`
	AsOf        *time.Time       `json:"asOf,omitempty"`
	Inspections []FindingEntry   `json:"inspections,omitempty"`
	Retention   []RetentionEntry `json:"retention,omitempty"`
	Repairs     []RepairResult   `json:"repairs,omitempty"`
}

// Service exposes online, on-demand execution of registered inspections, retention reports,
// and consistency repairs ("maintenance.service@1").
type Service interface {
	Catalog() Catalog
	Inspect(ctx context.Context, inspectionID string) (Report, error)
	Retention(ctx context.Context, reportID string) (Report, error)
	RunRepairs(ctx context.Context, mode, repairID string) (Report, error)
}

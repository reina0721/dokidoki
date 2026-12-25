package maintenance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

// Service exposes online, on-demand execution of sealed maintenance inspections,
// retention reports, and consistency repairs for Console SRE routes.
type Service struct {
	runner      RepairRunner
	inspections []port.Inspection
	repairs     []port.Repair
	reports     []port.Retention
}

// NewService seals the collected maintenance contributions into a read/run-safe service.
func NewService(runner RepairRunner, inspections *Inspections, repairs *Repairs, reports *Reports) (*Service, error) {
	if inspections == nil || repairs == nil || reports == nil {
		return nil, errors.New("missing maintenance dependency")
	}
	return &Service{
		runner:      runner,
		inspections: inspections.seal(),
		repairs:     repairs.seal(),
		reports:     reports.seal(),
	}, nil
}

// Catalog returns deterministic sorted lists of registered inspection, repair, and report IDs.
func (s *Service) Catalog() port.Catalog {
	ins := make([]string, 0, len(s.inspections))
	for _, item := range s.inspections {
		ins = append(ins, item.ID)
	}
	reps := make([]string, 0, len(s.repairs))
	for _, item := range s.repairs {
		reps = append(reps, item.ID)
	}
	rpts := make([]string, 0, len(s.reports))
	for _, item := range s.reports {
		rpts = append(rpts, item.ID)
	}
	return port.Catalog{
		Inspections: ins,
		Repairs:     reps,
		Reports:     rpts,
	}
}

// Inspect executes all registered index inspections, or a single inspection when inspectionID is set.
func (s *Service) Inspect(ctx context.Context, inspectionID string) (port.Report, error) {
	selected := s.inspections
	if target := strings.TrimSpace(inspectionID); target != "" {
		selected = slices.DeleteFunc(slices.Clone(selected), func(i port.Inspection) bool { return i.ID != target })
		if len(selected) == 0 {
			return port.Report{Mode: "inspect"}, port.ErrUnknownTarget
		}
	}
	found, err := inspect(ctx, selected)
	out := port.Report{
		Mode:        "inspect",
		Inspections: make([]port.FindingEntry, 0, len(found)),
	}
	for _, f := range found {
		out.Inspections = append(out.Inspections, port.FindingEntry{
			ID:    f.ID,
			Class: f.Class,
			Field: f.Field,
			Type:  f.Type,
			Count: f.Count,
		})
	}
	if err != nil {
		out.Failure = classifyFailure(err)
		return out, err
	}
	return out, nil
}

// Retention executes all default retention reports, or a single explicit/default report when reportID is set.
func (s *Service) Retention(ctx context.Context, reportID string) (port.Report, error) {
	selected := slices.Clone(s.reports)
	if target := strings.TrimSpace(reportID); target != "" {
		selected = slices.DeleteFunc(selected, func(r port.Retention) bool { return r.ID != target })
		if len(selected) == 0 {
			return port.Report{Mode: "retention"}, port.ErrUnknownTarget
		}
	} else {
		selected = slices.DeleteFunc(selected, func(r port.Retention) bool { return r.Explicit })
	}
	for _, r := range selected {
		if r.Validate != nil {
			if err := r.Validate(); err != nil {
				return port.Report{Mode: "retention", Failure: "database_or_definition"}, err
			}
		}
	}
	asOf := time.Now().UTC()
	counts, err := retention(ctx, selected, asOf)
	out := port.Report{
		Mode:      "retention",
		AsOf:      &asOf,
		Retention: make([]port.RetentionEntry, 0, len(counts)),
	}
	for _, c := range counts {
		out.Retention = append(out.Retention, port.RetentionEntry{
			Owner: c.Owner,
			View:  c.View,
			Class: c.Class,
			Count: c.Count,
		})
	}
	if err != nil {
		out.Failure = classifyFailure(err)
		return out, err
	}
	return out, nil
}

// RunRepairs executes plan, apply, or verify across all repairs or one selected repairID.
func (s *Service) RunRepairs(ctx context.Context, mode, repairID string) (port.Report, error) {
	mode = strings.TrimSpace(mode)
	switch mode {
	case "plan", "apply", "verify":
	default:
		return port.Report{Mode: mode}, port.ErrInvalidMode
	}
	if s.runner == nil {
		return port.Report{Mode: mode, Failure: "runner_unavailable"}, port.ErrRunnerUnavailable
	}
	selected := slices.Clone(s.repairs)
	if target := strings.TrimSpace(repairID); target != "" {
		selected = slices.DeleteFunc(selected, func(r port.Repair) bool { return r.ID != target })
		if len(selected) == 0 {
			return port.Report{Mode: mode}, port.ErrUnknownTarget
		}
	}
	results, err := s.runner.RunRepairs(ctx, mode, selected)
	out := port.Report{
		Mode:    mode,
		Repairs: results,
	}
	if err != nil {
		out.Failure = classifyFailure(err)
		return out, err
	}
	return out, nil
}

func classifyFailure(err error) string {
	switch {
	case errors.Is(err, port.ErrBusy):
		return "lease_busy"
	case errors.Is(err, port.ErrLost):
		return "lease_lost"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	default:
		return "database_or_definition"
	}
}

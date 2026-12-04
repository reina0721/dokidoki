package maintenance

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings struct {
	Mode, Repair, Report string
	repairKey, reportKey string
}

func lookup(s config.Section, key string) (value string, field string, set bool, err error) {
	legacy := "MONGO_" + key
	current, hasCurrent := s.Lookup(key)
	previous, hasPrevious := s.Lookup(legacy)
	if hasCurrent {
		if hasPrevious && current != previous {
			return "", key, false, &config.FieldError{Field: key}
		}
		return current, key, true, nil
	}
	if hasPrevious {
		return previous, legacy, true, nil
	}
	return "", key, false, nil
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	mode, key, set, err := lookup(s, "MAINTENANCE_MODE")
	if err != nil {
		return Settings{}, err
	}
	if !set {
		mode = "inspect"
	}
	switch mode {
	case "inspect", "plan", "apply", "verify", "retention":
	default:
		return Settings{}, &config.FieldError{Field: key}
	}
	repair, repairKey, _, err := lookup(s, "MAINTENANCE_REPAIR")
	if err != nil {
		return Settings{}, err
	}
	if repair != "" && (mode == "inspect" || mode == "retention") {
		return Settings{}, &config.FieldError{Field: repairKey}
	}
	report, reportKey, _, err := lookup(s, "MAINTENANCE_REPORT")
	if err != nil {
		return Settings{}, err
	}
	if report != "" && mode != "retention" {
		return Settings{}, &config.FieldError{Field: reportKey}
	}
	return Settings{Mode: mode, Repair: repair, Report: report, repairKey: repairKey, reportKey: reportKey}, ctx.Err()
}

type RepairRunner interface {
	RunRepairs(context.Context, string, []port.Repair) ([]port.RepairResult, error)
}

type report struct {
	Failure     string               `json:"failure,omitempty"`
	Mode        string               `json:"mode"`
	Inspections *[]finding           `json:"inspections,omitempty"`
	AsOf        *time.Time           `json:"asOf,omitempty"`
	Retention   *[]count             `json:"retention,omitempty"`
	Repairs     *[]port.RepairResult `json:"repairs,omitempty"`
}

func Job(cfg Settings, runner RepairRunner, inspections *Inspections, repairs *Repairs, reports *Reports, source clock.Source, out io.Writer) (host.Unit, error) {
	if inspections == nil || repairs == nil || reports == nil || out == nil {
		return host.Unit{}, errors.New("missing maintenance dependency")
	}
	indexList, repairList := inspections.seal(), repairs.seal()
	reportList := reports.seal()
	if cfg.Report != "" {
		reportList = slices.DeleteFunc(reportList, func(r port.Retention) bool { return r.ID != cfg.Report })
		if len(reportList) == 0 {
			return host.Unit{}, &config.FieldError{Field: cmp.Or(cfg.reportKey, "MAINTENANCE_REPORT")}
		}
	} else {
		reportList = slices.DeleteFunc(reportList, func(r port.Retention) bool { return r.Explicit })
	}
	if cfg.Mode == "retention" {
		for _, r := range reportList {
			if r.Validate != nil {
				if err := r.Validate(); err != nil {
					return host.Unit{}, err
				}
			}
		}
	}
	if cfg.Repair != "" {
		repairList = slices.DeleteFunc(repairList, func(r port.Repair) bool { return r.ID != cfg.Repair })
		if len(repairList) == 0 {
			return host.Unit{}, &config.FieldError{Field: cmp.Or(cfg.repairKey, "MAINTENANCE_REPAIR")}
		}
	}
	if cfg.Mode != "inspect" && cfg.Mode != "retention" && runner == nil {
		return host.Unit{}, errors.New("missing maintenance repair runner")
	}
	if cfg.Mode == "inspect" && len(indexList) == 0 || cfg.Mode == "retention" && len(reportList) == 0 || cfg.Mode != "inspect" && cfg.Mode != "retention" && len(repairList) == 0 {
		return host.Unit{}, errors.New("maintenance release has no selected checks")
	}
	run := func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		r := report{Mode: cfg.Mode}
		var err error
		if cfg.Mode == "inspect" {
			var found []finding
			found, err = inspect(ctx, indexList)
			r.Inspections = &found
		} else if cfg.Mode == "retention" {
			asOf := clock.Now(source)
			var counts []count
			counts, err = retention(ctx, reportList, asOf)
			r.AsOf = &asOf
			if err == nil {
				r.Retention = &counts
			}
		} else {
			var results []port.RepairResult
			results, err = runner.RunRepairs(ctx, cfg.Mode, repairList)
			r.Repairs = &results
		}
		if err != nil {
			switch {
			case errors.Is(err, port.ErrBusy):
				r.Failure = "lease_busy"
			case errors.Is(err, port.ErrLost):
				r.Failure = "lease_lost"
			case errors.Is(err, context.Canceled):
				r.Failure = "canceled"
			case errors.Is(err, context.DeadlineExceeded):
				r.Failure = "deadline_exceeded"
			default:
				r.Failure = "database_or_definition"
			}
		}
		if writeErr := json.NewEncoder(out).Encode(r); writeErr != nil {
			return writeErr
		}
		if err != nil {
			if cfg.Mode == "retention" {
				return errors.New("retention report unavailable")
			}
			return err
		}
		if r.Repairs != nil {
			for _, result := range *r.Repairs {
				if cfg.Mode == "verify" && result.State != "clean" || cfg.Mode == "apply" && (result.State == "pending" || result.State == "invalid") {
					return errors.New("maintenance requires operator review")
				}
			}
		}
		return nil
	}
	return host.Unit{ID: "system.maintenance.run", Start: run}, nil
}

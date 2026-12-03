package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongomaintenance/internal/diagnostics"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongomaintenance/internal/migrations"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Settings struct{ Mode, Repair, Report string }

func Load(ctx context.Context, s config.Section) (Settings, error) {
	const modeKey = "MONGO_MAINTENANCE_MODE"
	mode, set := s.Lookup(modeKey)
	if !set {
		mode = "inspect"
	}
	switch mode {
	case "inspect", "plan", "apply", "verify", "retention":
	default:
		return Settings{}, &config.FieldError{Field: modeKey}
	}
	repair, _ := s.Lookup("MONGO_MAINTENANCE_REPAIR")
	if repair != "" && (mode == "inspect" || mode == "retention") {
		return Settings{}, &config.FieldError{Field: "MONGO_MAINTENANCE_REPAIR"}
	}
	selection, _ := s.Lookup("MONGO_MAINTENANCE_REPORT")
	if selection != "" && mode != "retention" {
		return Settings{}, &config.FieldError{Field: "MONGO_MAINTENANCE_REPORT"}
	}
	return Settings{Mode: mode, Repair: repair, Report: selection}, ctx.Err()
}

type database interface{ Database() *mongo.Database }

type report struct {
	Failure     string               `json:"failure,omitempty"`
	Mode        string               `json:"mode"`
	Inspections *[]port.Finding      `json:"inspections,omitempty"`
	AsOf        *time.Time           `json:"asOf,omitempty"`
	Retention   *[]count             `json:"retention,omitempty"`
	Repairs     *[]port.RepairResult `json:"repairs,omitempty"`
}

func Job(cfg Settings, handle database, tx transaction.Transactor, inspections *Inspections, repairs *Repairs, reports *Reports, out io.Writer) (host.Unit, error) {
	if handle == nil || tx == nil || inspections == nil || repairs == nil || reports == nil || out == nil {
		return host.Unit{}, errors.New("missing maintenance dependency")
	}
	indexList, repairList := inspections.seal(), repairs.seal()
	reportList := reports.seal()
	if cfg.Report != "" {
		reportList = slices.DeleteFunc(reportList, func(r port.Retention) bool { return r.ID != cfg.Report })
		if len(reportList) == 0 {
			return host.Unit{}, &config.FieldError{Field: "MONGO_MAINTENANCE_REPORT"}
		}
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
			return host.Unit{}, &config.FieldError{Field: "MONGO_MAINTENANCE_REPAIR"}
		}
	}
	if cfg.Mode == "inspect" && len(indexList) == 0 || cfg.Mode == "retention" && len(reportList) == 0 || cfg.Mode != "inspect" && cfg.Mode != "retention" && len(repairList) == 0 {
		return host.Unit{}, errors.New("maintenance release has no selected checks")
	}
	run := func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		active := handle.Database()
		if active == nil {
			return errors.New("maintenance database unavailable")
		}
		db := active.Client().Database(active.Name(), options.Database().SetReadPreference(readpref.Primary()))
		r := report{Mode: cfg.Mode}
		var err error
		if cfg.Mode == "inspect" {
			var found []port.Finding
			found, err = diagnostics.Inspect(ctx, db, indexList)
			r.Inspections = &found
		} else if cfg.Mode == "retention" {
			asOf := time.Now()
			var counts []count
			counts, err = retention(ctx, reportList, asOf)
			r.AsOf = &asOf
			if err == nil {
				r.Retention = &counts
			}
		} else {
			var results []port.RepairResult
			results, err = migrations.Run(ctx, db, tx, cfg.Mode, repairList)
			r.Repairs = &results
		}
		if err != nil {
			switch {
			case errors.Is(err, migrations.ErrBusy):
				r.Failure = "lease_busy"
			case errors.Is(err, migrations.ErrLost):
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
	return host.Unit{ID: "system.mongomaintenance.run", Start: run}, nil
}

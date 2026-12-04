package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store/sqlite"
)

type Database interface{ native.Database }
type PageInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Incoming     native.Incoming
	Blocking     native.Policy
	Profiles     native.ProfileSource
	Observer     telemetry.Observer
}

func BindPage(in PageInputs) (result api.PageReader, err error) {
	return native.Store{DB: in.Database, Tx: in.Transactions, Incoming: in.Incoming, Blocking: in.Blocking, Profiles: in.Profiles, Observer: in.Observer}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "comments", Version: 1, Statements: native.Schema()})
}

type StoreInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Profiles     discussion.Sender
	Clock        clock.Source
}

type WriteStore interface{ discussion.Store }

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return discussion.Writes{Records: native.Store{DB: in.Database, Tx: in.Transactions, Clock: in.Clock}, Transactions: in.Transactions, Profiles: in.Profiles, Clock: in.Clock}, nil
}

type InspectionInputs struct {
	Database Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(native.Inspection(in.Database))
}

type RetentionInputs struct {
	Database Database
	Reports  maintenance.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	return in.Reports.AddReport(native.Retention(in.Database))
}

type Joined interface{ RequireJoined(context.Context) error }
type RepairSink interface {
	AddRepair(maintenance.Repair) error
}
type RepairInputs struct {
	Database Database
	Boundary Joined
	Out      RepairSink
}

func RegisterRepair(in RepairInputs) error {
	r, e := native.Repair(in.Database, in.Boundary)
	if e != nil {
		return e
	}
	return in.Out.AddRepair(r)
}

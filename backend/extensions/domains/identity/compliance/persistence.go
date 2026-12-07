package compliance

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/service"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type ComplianceEvaluatorSink interface {
	AddComplianceEvaluator(access.ComplianceEvaluator) error
}

type StoreInputs struct {
	Database   docconn.Connection
	Cache      hotcache.Factory
	Clock      clock.Source
	Evaluators ComplianceEvaluatorSink
}

type StoreOutputs struct {
	Store  api.Store
	Status api.Status
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st, err := store.New(in.Database, in.Cache)
	if err != nil {
		return StoreOutputs{}, err
	}
	eval := service.Evaluator{Store: st, Clock: in.Clock}
	if in.Evaluators != nil {
		if err := in.Evaluators.AddComplianceEvaluator(eval.EvaluateAccess); err != nil {
			return StoreOutputs{}, err
		}
	}
	return StoreOutputs{Store: st, Status: st}, nil
}

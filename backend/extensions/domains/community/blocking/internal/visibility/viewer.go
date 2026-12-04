package visibility

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type AccountReader interface {
	ValidSession(context.Context, rules.Subject, string) (bool, error)
	HintUUID(context.Context, int64, string) (string, error)
}
type BlockFilterSource uint8

const (
	BlockHomepage BlockFilterSource = iota + 1
	BlockComments
	BlockDanmaku
)

type BlockViewer struct {
	UID           int64
	UUID          string
	Token         string
	BootstrapHint string
}

func loadRules(ctx context.Context, records Reader, accounts AccountReader, source BlockFilterSource, viewer BlockViewer, observer telemetry.Observer) (string, contentBlockRules, error) {
	uuid, err := blockViewerUUID(ctx, accounts, source, viewer)
	if err != nil || uuid == "" {
		return "", contentBlockRules{}, err
	}
	var active contentBlockRules
	outcome := "unknown"
	if observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordWork(ctx, observer, "stored_regex", outcome, time.Since(start)) }()
	}
	err = records.VisitRules(ctx, uuid, func(kind string, value *string) error { return active.add(rules.BlockKind(kind), value) })
	if err != nil {
		return "", contentBlockRules{}, err
	}
	if observer != nil {
		outcome = active.regexWork()
	}
	return uuid, active, nil
}
func Facts(ctx context.Context, records Reader, accounts AccountReader, source BlockFilterSource, viewer BlockViewer, observer telemetry.Observer) (api.RuleSet, error) {
	uuid, active, err := loadRules(ctx, records, accounts, source, viewer, observer)
	if err != nil {
		return api.RuleSet{}, err
	}
	if active.authors == nil {
		active.authors = []*string{}
	}
	if active.regexes == nil {
		active.regexes = []*string{}
	}
	return api.RuleSet{Viewer: uuid, Authors: active.authors, Tags: active.tags, Keywords: active.keywords, Expressions: active.regexes}, nil
}
func blockViewerUUID(ctx context.Context, accounts AccountReader, source BlockFilterSource, viewer BlockViewer) (string, error) {
	switch source {
	case BlockComments:
		if viewer.UUID == "" || viewer.Token == "" {
			return "", nil
		}
		ok, err := accounts.ValidSession(ctx, rules.Subject{UUID: viewer.UUID}, viewer.Token)
		if err != nil || !ok {
			return "", err
		}
		return viewer.UUID, nil
	case BlockHomepage, BlockDanmaku:
		// Verify the hint and resolve the UUID from the same primary snapshot.
		// A duplicate UID is ambiguous even if just one of the hints matches.
		return accounts.HintUUID(ctx, viewer.UID, viewer.BootstrapHint)
	default:
		return "", errors.New("unknown block filter source")
	}
}

type Reader interface {
	VisitRules(context.Context, string, func(string, *string) error) error
}
type Policy struct {
	Rules    Reader
	Accounts AccountReader
	Observer telemetry.Observer
}

func (p Policy) ForSession(ctx context.Context, uuid, token string) (api.RuleSet, error) {
	return Facts(ctx, p.Rules, p.Accounts, BlockComments, BlockViewer{UUID: uuid, Token: token}, p.Observer)
}
func (p Policy) ForHint(ctx context.Context, uid int64, hint string) (api.RuleSet, error) {
	return Facts(ctx, p.Rules, p.Accounts, BlockHomepage, BlockViewer{UID: uid, BootstrapHint: hint}, p.Observer)
}

package visibility

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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

type BlockFilter struct {
	Success          bool
	Stages           mongo.Pipeline
	AdditionalFields bson.M
}

// BuildBlockFilter prepares the stages to insert before pagination or counting.
// Merge AdditionalFields into the consumer's final inclusion projection.
// An anonymous or unrecognized viewer receives empty stages and a nil error.
func BuildBlockFilter(ctx context.Context, db *mongo.Database, accounts AccountReader, source BlockFilterSource, viewer BlockViewer) (BlockFilter, error) {
	return ObservedBlockFilter(ctx, db, accounts, source, viewer, nil)
}

func ObservedBlockFilter(ctx context.Context, db *mongo.Database, accounts AccountReader, source BlockFilterSource, viewer BlockViewer, observer telemetry.Observer) (BlockFilter, error) {
	uuid, active, err := loadRules(ctx, db, accounts, source, viewer, observer)
	if uuid == "" || err != nil {
		return BlockFilter{Stages: mongo.Pipeline{}, AdditionalFields: bson.M{}}, err
	}
	return BlockFilter{Success: true, Stages: active.stages(source, uuid), AdditionalFields: bson.M{"isBlockedByOther": 1}}, nil
}
func loadRules(ctx context.Context, db *mongo.Database, accounts AccountReader, source BlockFilterSource, viewer BlockViewer, observer telemetry.Observer) (string, contentBlockRules, error) {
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
	projection := bson.M{"_id": 0, "type": 1, "value": 1}
	cur, err := db.Collection("blocklists").Find(ctx, bson.M{"operatorUUID": uuid}, options.Find().SetProjection(projection))
	if err != nil {
		return "", contentBlockRules{}, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			Type  rules.BlockKind `bson:"type"`
			Value *string         `bson:"value"`
		}
		if err := cur.Decode(&row); err != nil {
			return "", contentBlockRules{}, err
		}
		if err := active.add(row.Type, row.Value); err != nil {
			return "", contentBlockRules{}, err
		}
	}
	if err := cur.Err(); err != nil {
		return "", contentBlockRules{}, err
	}
	if observer != nil {
		outcome = active.regexWork()
	}
	return uuid, active, nil
}
func Facts(ctx context.Context, db *mongo.Database, accounts AccountReader, source BlockFilterSource, viewer BlockViewer, observer telemetry.Observer) (api.RuleSet, error) {
	uuid, active, err := loadRules(ctx, db, accounts, source, viewer, observer)
	if err != nil {
		return api.RuleSet{}, err
	}
	texts := func(values bson.A) []*string {
		out := make([]*string, len(values))
		for i, v := range values {
			if v != nil {
				word := v.(string)
				out[i] = &word
			}
		}
		return out
	}
	return api.RuleSet{Viewer: uuid, Authors: texts(active.authors), Tags: active.tags, Keywords: active.keywords, Expressions: texts(active.regexes)}, nil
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

package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/control"
)

const primaryConfigKey = "site"

type configDocument struct {
	ConfigKey          string    `store:"configKey"`
	Mode               string    `store:"mode"`
	CustomFeedURL      string    `store:"customFeedUrl,omitempty"`
	Channel            string    `store:"channel"`
	AuthMode           string    `store:"authMode"`
	BearerToken        string    `store:"bearerToken,omitempty"`
	SecretResource     string    `store:"secretResource,omitempty"`
	LastSequence       uint64    `store:"lastSequence"`
	UpdatedByAccountID string    `store:"updatedByAccountId,omitempty"`
	UpdatedAt          time.Time `store:"updatedAt"`
}

type operationDocument struct {
	OperationID    string     `store:"operationId"`
	Action         string     `store:"action"`
	FromVersion    string     `store:"fromVersion"`
	TargetVersion  string     `store:"targetVersion"`
	Status         string     `store:"status"`
	FailureReason  string     `store:"failureReason,omitempty"`
	ActorAccountID string     `store:"actorAccountId"`
	CreatedAt      time.Time  `store:"createdAt"`
	CompletedAt    *time.Time `store:"completedAt,omitempty"`
}

type Repository struct {
	store datastore.Store
}

func NewRepository(store datastore.Store) *Repository {
	return &Repository{store: store}
}

func (r *Repository) collection(name string) (datastore.Collection, error) {
	if r == nil || r.store == nil {
		return nil, errors.New("database unavailable")
	}
	return r.store.Collection(name), nil
}

func (r *Repository) LoadConfig(ctx context.Context) (control.SourceRecord, bool, error) {
	col, err := r.collection(ConfigCollection)
	if err != nil {
		return control.SourceRecord{}, false, err
	}
	var doc configDocument
	err = col.FindOne(ctx, datastore.Eq("configKey", primaryConfigKey), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return control.SourceRecord{}, false, nil
	}
	if err != nil {
		return control.SourceRecord{}, false, err
	}
	return control.SourceRecord{
		Mode:               doc.Mode,
		CustomFeedURL:      doc.CustomFeedURL,
		Channel:            doc.Channel,
		AuthMode:           doc.AuthMode,
		BearerToken:        doc.BearerToken,
		SecretResource:     doc.SecretResource,
		LastSequence:       doc.LastSequence,
		UpdatedByAccountID: doc.UpdatedByAccountID,
		UpdatedAt:          doc.UpdatedAt,
	}, true, nil
}

func (r *Repository) SaveConfig(ctx context.Context, rec control.SourceRecord) error {
	col, err := r.collection(ConfigCollection)
	if err != nil {
		return err
	}
	doc := configDocument{
		ConfigKey:          primaryConfigKey,
		Mode:               rec.Mode,
		CustomFeedURL:      rec.CustomFeedURL,
		Channel:            rec.Channel,
		AuthMode:           rec.AuthMode,
		BearerToken:        rec.BearerToken,
		SecretResource:     rec.SecretResource,
		LastSequence:       rec.LastSequence,
		UpdatedByAccountID: rec.UpdatedByAccountID,
		UpdatedAt:          rec.UpdatedAt,
	}
	_, err = col.ReplaceOne(ctx, datastore.Eq("configKey", primaryConfigKey), doc, true)
	return err
}

func (r *Repository) AdvanceSequenceWatermark(ctx context.Context, seq uint64) error {
	if seq == 0 {
		return nil
	}
	col, err := r.collection(ConfigCollection)
	if err != nil {
		return nil
	}
	_, err = col.UpdateOne(
		ctx,
		datastore.And(datastore.Eq("configKey", primaryConfigKey), datastore.Lt("lastSequence", seq)),
		datastore.NewMutation().Set("lastSequence", seq),
		false,
	)
	return err
}

func (r *Repository) CreateOperation(ctx context.Context, op control.OperationRecord) error {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return err
	}
	doc := operationDocument{
		OperationID:    op.OperationID,
		Action:         op.Action,
		FromVersion:    op.FromVersion,
		TargetVersion:  op.TargetVersion,
		Status:         op.Status,
		FailureReason:  op.FailureReason,
		ActorAccountID: op.ActorAccountID,
		CreatedAt:      op.CreatedAt,
		CompletedAt:    op.CompletedAt,
	}
	return col.InsertOne(ctx, doc)
}

func (r *Repository) ReconcilePendingOperations(ctx context.Context, activeVersion, rolledBackFrom, failureReason string, transitionAt time.Time) error {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return nil
	}
	var pending []operationDocument
	if err := col.Find(ctx, datastore.Eq("status", "switching"), datastore.FindOptions{Limit: 20}, &pending); err != nil {
		return err
	}
	if transitionAt.IsZero() {
		transitionAt = time.Now().UTC()
	}
	for _, op := range pending {
		var nextStatus, nextReason string
		switch {
		case rolledBackFrom != "" && op.TargetVersion == rolledBackFrom:
			nextStatus = "rolled_back"
			nextReason = failureReason
		case activeVersion != "" && op.TargetVersion == activeVersion:
			nextStatus = "succeeded"
		default:
			continue
		}
		_, _ = col.UpdateOne(
			ctx,
			datastore.And(datastore.Eq("operationId", op.OperationID), datastore.Eq("status", "switching")),
			datastore.NewMutation().
				Set("status", nextStatus).
				Set("failureReason", nextReason).
				Set("completedAt", transitionAt.UTC()),
			false,
		)
	}
	return nil
}

func (r *Repository) ListOperations(ctx context.Context, page, pageSize int) ([]control.OperationRecord, int64, error) {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return nil, 0, err
	}
	total, err := col.Count(ctx, datastore.All())
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []control.OperationRecord{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []operationDocument
	err = col.Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("operationId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	)
	if err != nil {
		return nil, 0, err
	}
	out := make([]control.OperationRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, control.OperationRecord{
			OperationID:    d.OperationID,
			Action:         d.Action,
			FromVersion:    d.FromVersion,
			TargetVersion:  d.TargetVersion,
			Status:         d.Status,
			FailureReason:  d.FailureReason,
			ActorAccountID: d.ActorAccountID,
			CreatedAt:      d.CreatedAt,
			CompletedAt:    d.CompletedAt,
		})
	}
	return out, total, nil
}

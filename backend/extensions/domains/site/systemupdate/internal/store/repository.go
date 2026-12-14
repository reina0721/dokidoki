package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/api"
)

const (
	primaryConfigKey = "site"
	maxStoredTargets = 64
)

type configDocument struct {
	ConfigKey          string    `store:"configKey"`
	NodeID             string    `store:"nodeId,omitempty"`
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

type storedRemoteConfig struct {
	ApplyWebhookURL    string `json:"applyWebhookUrl,omitempty"`
	RollbackWebhookURL string `json:"rollbackWebhookUrl,omitempty"`
	StatusProbeURL     string `json:"statusProbeUrl,omitempty"`
	VersionProbeURL    string `json:"versionProbeUrl,omitempty"`
	VersionJSONPath    string `json:"versionJsonPath,omitempty"`
	AuthMode           string `json:"authMode,omitempty"`
	HMACSecret         string `json:"hmacSecret,omitempty"`
	SecretResource     string `json:"secretResource,omitempty"`
}

type storedTargetProgress struct {
	TargetID         string     `json:"targetId"`
	Component        string     `json:"component"`
	Driver           string     `json:"driver"`
	BatchIndex       int        `json:"batchIndex"`
	FromVersion      string     `json:"fromVersion,omitempty"`
	TargetVersion    string     `json:"targetVersion,omitempty"`
	ResourceID       string     `json:"resourceId,omitempty"`
	Phase            string     `json:"phase"`
	Status           string     `json:"status"`
	Percent          int        `json:"percent,omitempty"`
	DownloadedBytes  int64      `json:"downloadedBytes,omitempty"`
	TotalBytes       int64      `json:"totalBytes,omitempty"`
	SpeedBytesPerSec int64      `json:"speedBytesPerSec,omitempty"`
	ActiveURL        string     `json:"activeUrl,omitempty"`
	ObservedVersion  string     `json:"observedVersion,omitempty"`
	ReasonCode       string     `json:"reasonCode,omitempty"`
	Summary          string     `json:"summary,omitempty"`
	LeaseExpiresAt   *time.Time `json:"leaseExpiresAt,omitempty"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type targetDocument struct {
	TargetID           string    `store:"targetId"`
	DisplayName        string    `store:"displayName"`
	Component          string    `store:"component"`
	Driver             string    `store:"driver"`
	BatchOrder         int       `store:"batchOrder"`
	CurrentVersion     string    `store:"currentVersion,omitempty"`
	MatchProfile       string    `store:"matchProfile,omitempty"`
	MatchOS            string    `store:"matchOs,omitempty"`
	MatchArch          string    `store:"matchArch,omitempty"`
	MatchLabelsJSON    string    `store:"matchLabelsJson,omitempty"`
	ManagedDaemonsJSON string    `store:"managedDaemonsJson,omitempty"`
	ServeStatic        bool      `store:"serveStatic,omitempty"`
	SpaFallback        bool      `store:"spaFallback,omitempty"`
	ReloadHint         string    `store:"reloadHint,omitempty"`
	RetainGenerations  int       `store:"retainGenerations,omitempty"`
	RemoteJSON         string    `store:"remoteJson,omitempty"`
	HooksJSON          string    `store:"hooksJson,omitempty"`
	UpdatedByAccountID string    `store:"updatedByAccountId,omitempty"`
	UpdatedAt          time.Time `store:"updatedAt"`
}

type operationDocument struct {
	OperationID     string     `store:"operationId"`
	Action          string     `store:"action"`
	Channel         string     `store:"channel,omitempty"`
	FromVersion     string     `store:"fromVersion"`
	TargetVersion   string     `store:"targetVersion"`
	Status          string     `store:"status"`
	CurrentBatch    int        `store:"currentBatch,omitempty"`
	TotalBatches    int        `store:"totalBatches,omitempty"`
	Percent         int        `store:"percent,omitempty"`
	CancelRequested bool       `store:"cancelRequested,omitempty"`
	LastReceiptSeq  uint64     `store:"lastReceiptSeq,omitempty"`
	FailureReason   string     `store:"failureReason,omitempty"`
	ActorAccountID  string     `store:"actorAccountId"`
	TargetsJSON     string     `store:"targetsJson,omitempty"`
	ReceiptsJSON    string     `store:"receiptsJson,omitempty"`
	CreatedAt       time.Time  `store:"createdAt"`
	CompletedAt     *time.Time `store:"completedAt,omitempty"`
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

func (r *Repository) LoadConfig(ctx context.Context) (api.SourceRecord, bool, error) {
	col, err := r.collection(ConfigCollection)
	if err != nil {
		return api.SourceRecord{}, false, err
	}
	var doc configDocument
	err = col.FindOne(ctx, datastore.Eq("configKey", primaryConfigKey), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.SourceRecord{}, false, nil
	}
	if err != nil {
		return api.SourceRecord{}, false, err
	}
	return api.SourceRecord{
		NodeID:             doc.NodeID,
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

func (r *Repository) SaveConfig(ctx context.Context, rec api.SourceRecord) error {
	col, err := r.collection(ConfigCollection)
	if err != nil {
		return err
	}
	doc := configDocument{
		ConfigKey:          primaryConfigKey,
		NodeID:             rec.NodeID,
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

func (r *Repository) ListTargets(ctx context.Context) ([]api.TargetRecord, error) {
	col, err := r.collection(TargetsCollection)
	if err != nil {
		return nil, err
	}
	var docs []targetDocument
	if err := col.Find(ctx, datastore.All(), datastore.FindOptions{Limit: maxStoredTargets}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.TargetRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, decodeTargetDocument(d))
	}
	slices.SortFunc(out, func(a, b api.TargetRecord) int {
		return cmp.Or(cmp.Compare(a.BatchOrder, b.BatchOrder), cmp.Compare(a.TargetID, b.TargetID))
	})
	return out, nil
}

func (r *Repository) GetTarget(ctx context.Context, targetID string) (api.TargetRecord, bool, error) {
	col, err := r.collection(TargetsCollection)
	if err != nil {
		return api.TargetRecord{}, false, err
	}
	var doc targetDocument
	err = col.FindOne(ctx, datastore.Eq("targetId", targetID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.TargetRecord{}, false, nil
	}
	if err != nil {
		return api.TargetRecord{}, false, err
	}
	return decodeTargetDocument(doc), true, nil
}

func (r *Repository) UpsertTarget(ctx context.Context, target api.TargetRecord) error {
	col, err := r.collection(TargetsCollection)
	if err != nil {
		return err
	}
	doc, err := encodeTargetDocument(target)
	if err != nil {
		return err
	}
	_, err = col.ReplaceOne(ctx, datastore.Eq("targetId", target.TargetID), doc, true)
	return err
}

func (r *Repository) DeleteTarget(ctx context.Context, targetID string) (bool, error) {
	col, err := r.collection(TargetsCollection)
	if err != nil {
		return false, err
	}
	n, err := col.DeleteOne(ctx, datastore.Eq("targetId", targetID))
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repository) CreateOperation(ctx context.Context, op api.OperationRecord) error {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return err
	}
	doc, err := encodeOperationDocument(op)
	if err != nil {
		return err
	}
	return col.InsertOne(ctx, doc)
}

func (r *Repository) GetOperation(ctx context.Context, operationID string) (api.OperationRecord, bool, error) {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return api.OperationRecord{}, false, err
	}
	var doc operationDocument
	err = col.FindOne(ctx, datastore.Eq("operationId", operationID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.OperationRecord{}, false, nil
	}
	if err != nil {
		return api.OperationRecord{}, false, err
	}
	return decodeOperationDocument(doc), true, nil
}

func (r *Repository) UpdateOperation(ctx context.Context, op api.OperationRecord) error {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return err
	}
	doc, err := encodeOperationDocument(op)
	if err != nil {
		return err
	}
	_, err = col.ReplaceOne(ctx, datastore.Eq("operationId", op.OperationID), doc, false)
	return err
}

func (r *Repository) ListPendingOperations(ctx context.Context) ([]api.OperationRecord, error) {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return nil, err
	}
	var docs []operationDocument
	filter := datastore.Or(
		datastore.Eq("status", "running"),
		datastore.Eq("status", "switching"),
		datastore.Eq("status", "handover_restarting"),
		datastore.Eq("status", "waiting_remote"),
	)
	if err := col.Find(ctx, filter, datastore.FindOptions{Limit: 20}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.OperationRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, decodeOperationDocument(d))
	}
	return out, nil
}

func (r *Repository) ReconcilePendingOperations(ctx context.Context, activeVersion, rolledBackFrom, failureReason string, transitionAt time.Time) error {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return nil
	}
	var pending []operationDocument
	filter := datastore.Or(datastore.Eq("status", "switching"), datastore.Eq("status", "handover_restarting"))
	if err := col.Find(ctx, filter, datastore.FindOptions{Limit: 20}, &pending); err != nil {
		return err
	}
	if transitionAt.IsZero() {
		transitionAt = time.Now().UTC()
	}
	for _, op := range pending {
		rec := decodeOperationDocument(op)
		if rec.TotalBatches > 1 && rec.CurrentBatch+1 < rec.TotalBatches && rolledBackFrom == "" {
			// Multi-batch operations with remaining targets after daemon handover are resumed by the coordinator.
			continue
		}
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
		// Conditional reconciliation update intentionally ignores unmatched rows if another node finalized first.
		_, _ = col.UpdateOne(
			ctx,
			datastore.And(datastore.Eq("operationId", op.OperationID), filter),
			datastore.NewMutation().
				Set("status", nextStatus).
				Set("failureReason", nextReason).
				Set("percent", 100).
				Set("completedAt", transitionAt.UTC()),
			false,
		)
	}
	return nil
}

func (r *Repository) ListOperations(ctx context.Context, page, pageSize int) ([]api.OperationRecord, int64, error) {
	col, err := r.collection(OperationsCollection)
	if err != nil {
		return nil, 0, err
	}
	total, err := col.Count(ctx, datastore.All())
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.OperationRecord{}, 0, nil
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
	out := make([]api.OperationRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, decodeOperationDocument(d))
	}
	return out, total, nil
}

func encodeTargetDocument(t api.TargetRecord) (targetDocument, error) {
	var labelsJSON, daemonsJSON, remoteJSON, hooksJSON string
	if len(t.MatchLabels) > 0 {
		raw, err := json.Marshal(t.MatchLabels)
		if err != nil {
			return targetDocument{}, err
		}
		labelsJSON = string(raw)
	}
	if len(t.ManagedDaemons) > 0 {
		raw, err := json.Marshal(t.ManagedDaemons)
		if err != nil {
			return targetDocument{}, err
		}
		daemonsJSON = string(raw)
	}
	if t.Remote != nil {
		raw, err := json.Marshal(storedRemoteConfig{
			ApplyWebhookURL:    t.Remote.ApplyWebhookURL,
			RollbackWebhookURL: t.Remote.RollbackWebhookURL,
			StatusProbeURL:     t.Remote.StatusProbeURL,
			VersionProbeURL:    t.Remote.VersionProbeURL,
			VersionJSONPath:    t.Remote.VersionJSONPath,
			AuthMode:           t.Remote.AuthMode,
			HMACSecret:         t.Remote.HMACSecret,
			SecretResource:     t.Remote.SecretResource,
		})
		if err != nil {
			return targetDocument{}, err
		}
		remoteJSON = string(raw)
	}
	if t.Hooks != nil {
		raw, err := json.Marshal(t.Hooks)
		if err != nil {
			return targetDocument{}, err
		}
		hooksJSON = string(raw)
	}
	return targetDocument{
		TargetID:           t.TargetID,
		DisplayName:        t.DisplayName,
		Component:          t.Component,
		Driver:             string(t.Driver),
		BatchOrder:         t.BatchOrder,
		CurrentVersion:     t.CurrentVersion,
		MatchProfile:       t.MatchProfile,
		MatchOS:            t.MatchOS,
		MatchArch:          t.MatchArch,
		MatchLabelsJSON:    labelsJSON,
		ManagedDaemonsJSON: daemonsJSON,
		ServeStatic:        t.ServeStatic,
		SpaFallback:        t.SpaFallback,
		ReloadHint:         t.ReloadHint,
		RetainGenerations:  t.RetainGenerations,
		RemoteJSON:         remoteJSON,
		HooksJSON:          hooksJSON,
		UpdatedByAccountID: t.UpdatedByAccountID,
		UpdatedAt:          t.UpdatedAt,
	}, nil
}

func decodeTargetDocument(d targetDocument) api.TargetRecord {
	var labels map[string]string
	if d.MatchLabelsJSON != "" {
		// Malformed historical JSON falls back to nil labels rather than blocking target listing.
		_ = json.Unmarshal([]byte(d.MatchLabelsJSON), &labels)
	}
	var daemons []string
	if d.ManagedDaemonsJSON != "" {
		// Malformed historical JSON falls back to default daemon list.
		_ = json.Unmarshal([]byte(d.ManagedDaemonsJSON), &daemons)
	}
	var remote *api.RemoteWebhookConfig
	if d.RemoteJSON != "" {
		var sr storedRemoteConfig
		if err := json.Unmarshal([]byte(d.RemoteJSON), &sr); err == nil {
			remote = &api.RemoteWebhookConfig{
				ApplyWebhookURL:    sr.ApplyWebhookURL,
				RollbackWebhookURL: sr.RollbackWebhookURL,
				StatusProbeURL:     sr.StatusProbeURL,
				VersionProbeURL:    sr.VersionProbeURL,
				VersionJSONPath:    sr.VersionJSONPath,
				AuthMode:           sr.AuthMode,
				HMACSecret:         sr.HMACSecret,
				SecretResource:     sr.SecretResource,
				HasHMACSecret:      (sr.AuthMode == "hmac_secret" && sr.HMACSecret != "") || (sr.AuthMode == "secret_ref" && sr.SecretResource != ""),
			}
		}
	}
	var hooks *release.LifecycleHooks
	if d.HooksJSON != "" {
		var h release.LifecycleHooks
		if err := json.Unmarshal([]byte(d.HooksJSON), &h); err == nil {
			hooks = &h
		}
	}
	return api.TargetRecord{
		TargetID:           d.TargetID,
		DisplayName:        d.DisplayName,
		Component:          d.Component,
		Driver:             release.TargetDriver(d.Driver),
		BatchOrder:         d.BatchOrder,
		CurrentVersion:     d.CurrentVersion,
		MatchProfile:       d.MatchProfile,
		MatchOS:            d.MatchOS,
		MatchArch:          d.MatchArch,
		MatchLabels:        labels,
		ManagedDaemons:     daemons,
		ServeStatic:        d.ServeStatic,
		SpaFallback:        d.SpaFallback,
		ReloadHint:         d.ReloadHint,
		RetainGenerations:  d.RetainGenerations,
		Remote:             remote,
		Hooks:              hooks,
		UpdatedByAccountID: d.UpdatedByAccountID,
		UpdatedAt:          d.UpdatedAt,
	}
}

func encodeOperationDocument(op api.OperationRecord) (operationDocument, error) {
	var targetsJSON, receiptsJSON string
	if len(op.Targets) > 0 {
		items := make([]storedTargetProgress, 0, len(op.Targets))
		for _, tp := range op.Targets {
			items = append(items, storedTargetProgress{
				TargetID:         tp.TargetID,
				Component:        tp.Component,
				Driver:           string(tp.Driver),
				BatchIndex:       tp.BatchIndex,
				FromVersion:      tp.FromVersion,
				TargetVersion:    tp.TargetVersion,
				ResourceID:       tp.ResourceID,
				Phase:            string(tp.Phase),
				Status:           tp.Status,
				Percent:          tp.Percent,
				DownloadedBytes:  tp.DownloadedBytes,
				TotalBytes:       tp.TotalBytes,
				SpeedBytesPerSec: tp.SpeedBytesPerSec,
				ActiveURL:        tp.ActiveURL,
				ObservedVersion:  tp.ObservedVersion,
				ReasonCode:       tp.ReasonCode,
				Summary:          tp.Summary,
				LeaseExpiresAt:   tp.LeaseExpiresAt,
				UpdatedAt:        tp.UpdatedAt,
			})
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return operationDocument{}, err
		}
		targetsJSON = string(raw)
	}
	if len(op.Receipts) > 0 {
		receipts := op.Receipts
		if len(receipts) > 256 {
			receipts = receipts[len(receipts)-256:]
		}
		raw, err := json.Marshal(receipts)
		if err != nil {
			return operationDocument{}, err
		}
		receiptsJSON = string(raw)
	}
	return operationDocument{
		OperationID:     op.OperationID,
		Action:          op.Action,
		Channel:         op.Channel,
		FromVersion:     op.FromVersion,
		TargetVersion:   op.TargetVersion,
		Status:          op.Status,
		CurrentBatch:    op.CurrentBatch,
		TotalBatches:    op.TotalBatches,
		Percent:         op.Percent,
		CancelRequested: op.CancelRequested,
		LastReceiptSeq:  op.LastReceiptSeq,
		FailureReason:   op.FailureReason,
		ActorAccountID:  op.ActorAccountID,
		TargetsJSON:     targetsJSON,
		ReceiptsJSON:    receiptsJSON,
		CreatedAt:       op.CreatedAt,
		CompletedAt:     op.CompletedAt,
	}, nil
}

func decodeOperationDocument(d operationDocument) api.OperationRecord {
	var targets []api.TargetProgressSnapshot
	if d.TargetsJSON != "" {
		var stored []storedTargetProgress
		// Unreadable historical target snapshots degrade gracefully to empty slice.
		if err := json.Unmarshal([]byte(d.TargetsJSON), &stored); err == nil {
			targets = make([]api.TargetProgressSnapshot, 0, len(stored))
			for _, tp := range stored {
				targets = append(targets, api.TargetProgressSnapshot{
					TargetID:         tp.TargetID,
					Component:        tp.Component,
					Driver:           release.TargetDriver(tp.Driver),
					BatchIndex:       tp.BatchIndex,
					FromVersion:      tp.FromVersion,
					TargetVersion:    tp.TargetVersion,
					ResourceID:       tp.ResourceID,
					Phase:            release.ExecutionPhase(tp.Phase),
					Status:           tp.Status,
					Percent:          tp.Percent,
					DownloadedBytes:  tp.DownloadedBytes,
					TotalBytes:       tp.TotalBytes,
					SpeedBytesPerSec: tp.SpeedBytesPerSec,
					ActiveURL:        tp.ActiveURL,
					ObservedVersion:  tp.ObservedVersion,
					ReasonCode:       tp.ReasonCode,
					Summary:          tp.Summary,
					LeaseExpiresAt:   tp.LeaseExpiresAt,
					UpdatedAt:        tp.UpdatedAt,
				})
			}
		}
	}
	var receipts []release.PhaseReceipt
	if d.ReceiptsJSON != "" {
		// Unreadable historical receipt logs degrade gracefully to empty slice.
		_ = json.Unmarshal([]byte(d.ReceiptsJSON), &receipts)
	}
	return api.OperationRecord{
		OperationID:     d.OperationID,
		Action:          d.Action,
		Channel:         d.Channel,
		FromVersion:     d.FromVersion,
		TargetVersion:   d.TargetVersion,
		Status:          d.Status,
		CurrentBatch:    d.CurrentBatch,
		TotalBatches:    d.TotalBatches,
		Percent:         d.Percent,
		CancelRequested: d.CancelRequested,
		LastReceiptSeq:  d.LastReceiptSeq,
		FailureReason:   d.FailureReason,
		ActorAccountID:  d.ActorAccountID,
		Targets:         targets,
		Receipts:        receipts,
		CreatedAt:       d.CreatedAt,
		CompletedAt:     d.CompletedAt,
	}
}

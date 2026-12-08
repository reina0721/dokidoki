package ctrlbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

const (
	mongoNamespacesCol    = "control_config_namespaces"
	mongoNamespaceRevsCol = "control_config_revisions"
	mongoFlagsCol         = "control_feature_flags"
	mongoFlagRevsCol      = "control_feature_flag_revisions"
	mongoChangeEventsCol  = "control_change_events"
	mongoSequencesCol     = "control_change_sequences"
	changeSeqKey          = "control_change_seq"
)

// MongoBackend implements runtimecfg.Backend and PushWatcher over a dedicated control-plane MongoDB database.
type MongoBackend struct {
	ep     storageport.Endpoint
	mu     sync.RWMutex
	client *mongo.Client
	db     *mongo.Database
}

func NewMongoBackend(ep storageport.Endpoint) *MongoBackend {
	return &MongoBackend{ep: ep.Clone()}
}

func (b *MongoBackend) clientOptions(opTimeout time.Duration) *options.ClientOptions {
	connectTimeout := 8 * time.Second
	if d, err := time.ParseDuration(b.ep.Timeout); err == nil && d > 0 {
		connectTimeout = d
	}
	opts := options.Client().
		ApplyURI(b.ep.URI).
		SetTimeout(opTimeout).
		SetReadPreference(readpref.Primary()).
		SetReadConcern(readconcern.Majority()).
		SetConnectTimeout(connectTimeout).
		SetServerSelectionTimeout(connectTimeout).
		SetAppName("DokiDoki-ControlConfig")
	if b.ep.MaxPoolSize > 0 {
		opts.SetMaxPoolSize(b.ep.MaxPoolSize)
	}
	if b.ep.Username != "" {
		opts.SetAuth(options.Credential{AuthSource: "admin", Username: b.ep.Username, Password: b.ep.Password})
	}
	return opts
}

func (b *MongoBackend) Open(ctx context.Context) error {
	if strings.TrimSpace(b.ep.URI) == "" || strings.TrimSpace(b.ep.Database) == "" {
		return errors.New("dedicated control document store requires URI and database name")
	}
	timeout := 8 * time.Second
	if d, err := time.ParseDuration(b.ep.Timeout); err == nil && d > 0 {
		timeout = d
	}
	client, err := mongo.Connect(b.clientOptions(timeout))
	if err != nil {
		return fmt.Errorf("connect control document store: %w", err)
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		// Best-effort client cleanup while returning the primary MongoDB connectivity error.
		_ = client.Disconnect(context.WithoutCancel(ctx))
		return fmt.Errorf("ping control document store: %w", err)
	}
	db := client.Database(b.ep.Database)
	if err := ensureMongoControlIndexes(ctx, db); err != nil {
		// Best-effort client cleanup while returning the primary index initialization error.
		_ = client.Disconnect(context.WithoutCancel(ctx))
		return err
	}
	b.mu.Lock()
	b.client = client
	b.db = db
	b.mu.Unlock()
	return nil
}

func ensureMongoControlIndexes(ctx context.Context, db *mongo.Database) error {
	var hello struct {
		SetName string `bson:"setName"`
		Msg     string `bson:"msg"`
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return err
	}
	if hello.SetName == "" && hello.Msg != "isdbgrid" {
		return errors.New("MongoDB control store requires a replica set or sharded cluster for transactions")
	}

	if _, err := db.Collection(mongoNamespacesCol).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "namespace", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	if _, err := db.Collection(mongoNamespaceRevsCol).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "namespace", Value: 1}, {Key: "version", Value: -1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	if _, err := db.Collection(mongoFlagsCol).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "key", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	if _, err := db.Collection(mongoFlagRevsCol).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "key", Value: 1}, {Key: "version", Value: -1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	_, err := db.Collection(mongoChangeEventsCol).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "seq", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return err
	}
	// Bootstrapping the counter outside concurrent transactions avoids a first-write upsert race.
	var latest struct {
		Seq int64 `bson:"seq"`
	}
	err = db.Collection(mongoChangeEventsCol).FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.D{{Key: "seq", Value: -1}})).Decode(&latest)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	_, err = db.Collection(mongoSequencesCol).UpdateOne(ctx, bson.M{"_id": changeSeqKey}, bson.M{"$max": bson.M{"seq": latest.Seq}}, options.UpdateOne().SetUpsert(true))
	return err
}

func (b *MongoBackend) Close(ctx context.Context) error {
	b.mu.Lock()
	client := b.client
	b.client = nil
	b.db = nil
	b.mu.Unlock()
	if client == nil {
		return nil
	}
	closeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return client.Disconnect(closeCtx)
}

func (b *MongoBackend) database() (*mongo.Database, error) {
	b.mu.RLock()
	db := b.db
	b.mu.RUnlock()
	if db == nil {
		return nil, runtimecfg.ErrUnavailable
	}
	return db, nil
}

func (b *MongoBackend) Ping(ctx context.Context) error {
	b.mu.RLock()
	client := b.client
	b.mu.RUnlock()
	if client == nil {
		return runtimecfg.ErrUnavailable
	}
	return client.Ping(ctx, readpref.Primary())
}

// mutate commits state, immutable history, the shared sequence counter and its
// journal entry in one transaction. Concurrent counter writers retry from a new snapshot.
func (b *MongoBackend) mutate(ctx context.Context, fn func(context.Context, *mongo.Database) (int64, error)) (int64, error) {
	db, err := b.database()
	if err != nil {
		return 0, err
	}
	session, err := db.Client().StartSession()
	if err != nil {
		return 0, err
	}
	defer session.EndSession(context.WithoutCancel(ctx))
	opts := options.Transaction().SetReadConcern(readconcern.Snapshot()).SetWriteConcern(writeconcern.Majority()).SetReadPreference(readpref.Primary())
	result, err := session.WithTransaction(ctx, func(tx context.Context) (any, error) {
		return fn(tx, db)
	}, opts)
	if err != nil {
		return 0, err
	}
	return result.(int64), nil
}

func (b *MongoBackend) nextSeq(ctx context.Context, db *mongo.Database) (int64, error) {
	var doc struct {
		Seq int64 `bson:"seq"`
	}
	err := db.Collection(mongoSequencesCol).FindOneAndUpdate(
		ctx,
		bson.M{"_id": changeSeqKey},
		bson.M{"$inc": bson.M{"seq": int64(1)}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	return doc.Seq, err
}

func (b *MongoBackend) appendEvent(ctx context.Context, db *mongo.Database, kind, targetKey string, targetVer int64, reloadMode runtimecfg.ReloadMode, createdAt int64) (int64, error) {
	seq, err := b.nextSeq(ctx, db)
	if err != nil {
		return 0, err
	}
	_, err = db.Collection(mongoChangeEventsCol).InsertOne(ctx, bson.M{
		"seq":           seq,
		"kind":          kind,
		"targetKey":     targetKey,
		"targetVersion": targetVer,
		"reloadMode":    string(reloadMode),
		"createdAt":     createdAt,
	})
	return seq, err
}

type mongoSettingDoc struct {
	Namespace      string `bson:"namespace"`
	Version        int64  `bson:"version"`
	RawJSON        string `bson:"rawJson"`
	UpdatedBy      string `bson:"updatedBy,omitempty"`
	ChangeNote     string `bson:"changeNote,omitempty"`
	UpdatedAtMilli int64  `bson:"updatedAt"`
}

type mongoSettingRevDoc struct {
	Namespace      string `bson:"namespace"`
	Version        int64  `bson:"version"`
	RawJSON        string `bson:"rawJson"`
	ActorAccountID string `bson:"actorAccountId,omitempty"`
	ChangeNote     string `bson:"changeNote,omitempty"`
	Action         string `bson:"action"`
	RestoredFrom   int64  `bson:"restoredFrom,omitempty"`
	CreatedAtMilli int64  `bson:"createdAt"`
}

type mongoFlagDoc struct {
	Key         string `bson:"key"`
	Version     int64  `bson:"version"`
	PayloadJSON string `bson:"payloadJson"`
	UpdatedAt   int64  `bson:"updatedAt"`
}

func (b *MongoBackend) GetNamespace(ctx context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error) {
	db, err := b.database()
	if err != nil {
		return runtimecfg.NamespaceRecord{}, false, err
	}
	var doc mongoSettingDoc
	err = db.Collection(mongoNamespacesCol).FindOne(ctx, bson.M{"namespace": namespace}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return runtimecfg.NamespaceRecord{}, false, nil
	}
	if err != nil {
		return runtimecfg.NamespaceRecord{}, false, err
	}
	vals := map[string]any{}
	if doc.RawJSON != "" {
		if err := json.Unmarshal([]byte(doc.RawJSON), &vals); err != nil {
			return runtimecfg.NamespaceRecord{}, false, err
		}
	}
	return runtimecfg.NamespaceRecord{
		Namespace:      doc.Namespace,
		Version:        doc.Version,
		Values:         vals,
		RawJSON:        []byte(doc.RawJSON),
		UpdatedBy:      doc.UpdatedBy,
		ChangeNote:     doc.ChangeNote,
		UpdatedAtMilli: doc.UpdatedAtMilli,
	}, true, nil
}

func (b *MongoBackend) SaveNamespace(ctx context.Context, rec runtimecfg.NamespaceRecord, rev runtimecfg.NamespaceRevision, expectedVersion *int64, reloadMode runtimecfg.ReloadMode) (int64, error) {
	return b.mutate(ctx, func(ctx context.Context, db *mongo.Database) (int64, error) {
		col := db.Collection(mongoNamespacesCol)
		doc := mongoSettingDoc{
			Namespace:      rec.Namespace,
			Version:        rec.Version,
			RawJSON:        string(rec.RawJSON),
			UpdatedBy:      rec.UpdatedBy,
			ChangeNote:     rec.ChangeNote,
			UpdatedAtMilli: rec.UpdatedAtMilli,
		}
		if expectedVersion != nil {
			if *expectedVersion == 0 {
				if _, err := col.InsertOne(ctx, doc); err != nil {
					if mongo.IsDuplicateKeyError(err) {
						return 0, runtimecfg.ErrVersionConflict
					}
					return 0, err
				}
			} else {
				res, err := col.ReplaceOne(ctx, bson.M{"namespace": rec.Namespace, "version": *expectedVersion}, doc)
				if err != nil {
					return 0, err
				}
				if res.MatchedCount == 0 {
					return 0, runtimecfg.ErrVersionConflict
				}
			}
		} else {
			if _, err := col.ReplaceOne(ctx, bson.M{"namespace": rec.Namespace}, doc, options.Replace().SetUpsert(true)); err != nil {
				return 0, err
			}
		}
		if _, err := db.Collection(mongoNamespaceRevsCol).InsertOne(ctx, mongoSettingRevDoc{
			Namespace:      rev.Namespace,
			Version:        rev.Version,
			RawJSON:        string(rev.RawJSON),
			ActorAccountID: rev.ActorAccountID,
			ChangeNote:     rev.ChangeNote,
			Action:         rev.Action,
			RestoredFrom:   rev.RestoredFrom,
			CreatedAtMilli: rev.CreatedAtMilli,
		}); err != nil {
			return 0, err
		}
		return b.appendEvent(ctx, db, "namespace", rec.Namespace, rec.Version, reloadMode, rec.UpdatedAtMilli)
	})
}

func (b *MongoBackend) GetNamespaceRevision(ctx context.Context, namespace string, version int64) (runtimecfg.NamespaceRevision, bool, error) {
	db, err := b.database()
	if err != nil {
		return runtimecfg.NamespaceRevision{}, false, err
	}
	var doc mongoSettingRevDoc
	err = db.Collection(mongoNamespaceRevsCol).FindOne(ctx, bson.M{"namespace": namespace, "version": version}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return runtimecfg.NamespaceRevision{}, false, nil
	}
	if err != nil {
		return runtimecfg.NamespaceRevision{}, false, err
	}
	vals := map[string]any{}
	if doc.RawJSON != "" {
		if err := json.Unmarshal([]byte(doc.RawJSON), &vals); err != nil {
			return runtimecfg.NamespaceRevision{}, false, err
		}
	}
	return runtimecfg.NamespaceRevision{
		Namespace:      doc.Namespace,
		Version:        doc.Version,
		Values:         vals,
		RawJSON:        []byte(doc.RawJSON),
		ActorAccountID: doc.ActorAccountID,
		ChangeNote:     doc.ChangeNote,
		Action:         doc.Action,
		RestoredFrom:   doc.RestoredFrom,
		CreatedAtMilli: doc.CreatedAtMilli,
	}, true, nil
}

func (b *MongoBackend) ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]runtimecfg.NamespaceRevision, int64, error) {
	db, err := b.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(mongoNamespaceRevsCol)
	filter := bson.M{"namespace": namespace}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "version", Value: -1}}).SetSkip(int64((page-1)*pageSize)).SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor already iterated or primary decode error captured; close error does not alter returned rows.
		_ = cur.Close(ctx)
	}()
	out := make([]runtimecfg.NamespaceRevision, 0, pageSize)
	for cur.Next(ctx) {
		var doc mongoSettingRevDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, 0, err
		}
		vals := map[string]any{}
		if doc.RawJSON != "" {
			if err := json.Unmarshal([]byte(doc.RawJSON), &vals); err != nil {
				return nil, 0, err
			}
		}
		out = append(out, runtimecfg.NamespaceRevision{
			Namespace:      doc.Namespace,
			Version:        doc.Version,
			Values:         vals,
			RawJSON:        []byte(doc.RawJSON),
			ActorAccountID: doc.ActorAccountID,
			ChangeNote:     doc.ChangeNote,
			Action:         doc.Action,
			RestoredFrom:   doc.RestoredFrom,
			CreatedAtMilli: doc.CreatedAtMilli,
		})
	}
	return out, total, cur.Err()
}

func (b *MongoBackend) ListFlags(ctx context.Context, page, pageSize int) ([]runtimecfg.FeatureFlag, int64, error) {
	db, err := b.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(mongoFlagsCol)
	total, err := col.CountDocuments(ctx, bson.M{})
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "key", Value: 1}}).SetSkip(int64((page-1)*pageSize)).SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor already iterated or primary decode error captured; close error does not alter returned rows.
		_ = cur.Close(ctx)
	}()
	out := make([]runtimecfg.FeatureFlag, 0, pageSize)
	for cur.Next(ctx) {
		var doc mongoFlagDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, 0, err
		}
		var flag runtimecfg.FeatureFlag
		if err := json.Unmarshal([]byte(doc.PayloadJSON), &flag); err != nil {
			return nil, 0, err
		}
		out = append(out, flag)
	}
	return out, total, cur.Err()
}

func (b *MongoBackend) GetFlag(ctx context.Context, key string) (runtimecfg.FeatureFlag, bool, error) {
	db, err := b.database()
	if err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	var doc mongoFlagDoc
	err = db.Collection(mongoFlagsCol).FindOne(ctx, bson.M{"key": key}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return runtimecfg.FeatureFlag{}, false, nil
	}
	if err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	var flag runtimecfg.FeatureFlag
	if err := json.Unmarshal([]byte(doc.PayloadJSON), &flag); err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	return flag, true, nil
}

func (b *MongoBackend) InsertFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision) (int64, error) {
	return b.mutate(ctx, func(ctx context.Context, db *mongo.Database) (int64, error) {
		payload, err := json.Marshal(flag)
		if err != nil {
			return 0, err
		}
		if _, err := db.Collection(mongoFlagsCol).InsertOne(ctx, mongoFlagDoc{
			Key: flag.Key, Version: flag.Version, PayloadJSON: string(payload), UpdatedAt: flag.UpdatedAtMilli,
		}); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return 0, runtimecfg.ErrAlreadyExists
			}
			return 0, err
		}
		if _, err := db.Collection(mongoFlagRevsCol).InsertOne(ctx, bson.M{
			"key": rev.Key, "version": rev.Version, "payloadJson": string(payload),
			"actorAccountId": rev.ActorAccountID, "action": rev.Action, "reason": rev.Reason, "createdAt": rev.CreatedAtMilli,
		}); err != nil {
			return 0, err
		}
		return b.appendEvent(ctx, db, "flag", flag.Key, flag.Version, runtimecfg.ReloadHot, flag.UpdatedAtMilli)
	})
}

func (b *MongoBackend) SaveFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision, expectedVersion *int64) (int64, error) {
	return b.mutate(ctx, func(ctx context.Context, db *mongo.Database) (int64, error) {
		payload, err := json.Marshal(flag)
		if err != nil {
			return 0, err
		}
		filter := bson.M{"key": flag.Key}
		if expectedVersion != nil {
			filter["version"] = *expectedVersion
		}
		res, err := db.Collection(mongoFlagsCol).ReplaceOne(ctx, filter, mongoFlagDoc{
			Key: flag.Key, Version: flag.Version, PayloadJSON: string(payload), UpdatedAt: flag.UpdatedAtMilli,
		})
		if err != nil {
			return 0, err
		}
		if res.MatchedCount == 0 {
			if expectedVersion != nil {
				return 0, runtimecfg.ErrVersionConflict
			}
			return 0, runtimecfg.ErrNotFound
		}
		if _, err := db.Collection(mongoFlagRevsCol).InsertOne(ctx, bson.M{
			"key": rev.Key, "version": rev.Version, "payloadJson": string(payload),
			"actorAccountId": rev.ActorAccountID, "action": rev.Action, "reason": rev.Reason, "createdAt": rev.CreatedAtMilli,
		}); err != nil {
			return 0, err
		}
		return b.appendEvent(ctx, db, "flag", flag.Key, flag.Version, runtimecfg.ReloadHot, flag.UpdatedAtMilli)
	})
}

func (b *MongoBackend) DeleteFlag(ctx context.Context, key string, rev runtimecfg.FeatureFlagRevision) (int64, error) {
	return b.mutate(ctx, func(ctx context.Context, db *mongo.Database) (int64, error) {
		payload, err := json.Marshal(rev.Snapshot)
		if err != nil {
			return 0, err
		}
		res, err := db.Collection(mongoFlagsCol).DeleteOne(ctx, bson.M{"key": key})
		if err != nil {
			return 0, err
		}
		if res.DeletedCount == 0 {
			return 0, runtimecfg.ErrNotFound
		}
		if _, err := db.Collection(mongoFlagRevsCol).InsertOne(ctx, bson.M{
			"key": rev.Key, "version": rev.Version, "payloadJson": string(payload),
			"actorAccountId": rev.ActorAccountID, "action": rev.Action, "reason": rev.Reason, "createdAt": rev.CreatedAtMilli,
		}); err != nil {
			return 0, err
		}
		return b.appendEvent(ctx, db, "flag", key, rev.Version, runtimecfg.ReloadHot, rev.CreatedAtMilli)
	})
}

func (b *MongoBackend) LatestChangeSeq(ctx context.Context) (int64, error) {
	db, err := b.database()
	if err != nil {
		return 0, err
	}
	var doc struct {
		Seq int64 `bson:"seq"`
	}
	err = db.Collection(mongoChangeEventsCol).FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.D{{Key: "seq", Value: -1}})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, nil
	}
	return doc.Seq, err
}

func (b *MongoBackend) ListChangeEventsSince(ctx context.Context, afterSeq int64, limit int) ([]runtimecfg.ChangeEvent, error) {
	db, err := b.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 256
	}
	cur, err := db.Collection(mongoChangeEventsCol).Find(
		ctx,
		bson.M{"seq": bson.M{"$gt": afterSeq}},
		options.Find().SetSort(bson.D{{Key: "seq", Value: 1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor already iterated or primary decode error captured; close error does not alter returned rows.
		_ = cur.Close(ctx)
	}()
	var out []runtimecfg.ChangeEvent
	for cur.Next(ctx) {
		var row struct {
			Seq           int64  `bson:"seq"`
			Kind          string `bson:"kind"`
			TargetKey     string `bson:"targetKey"`
			TargetVersion int64  `bson:"targetVersion"`
			ReloadMode    string `bson:"reloadMode"`
			CreatedAt     int64  `bson:"createdAt"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, runtimecfg.ChangeEvent{
			Seq:           row.Seq,
			Kind:          row.Kind,
			TargetKey:     row.TargetKey,
			TargetVersion: row.TargetVersion,
			ReloadMode:    runtimecfg.ReloadMode(row.ReloadMode),
			CreatedAt:     row.CreatedAt,
		})
	}
	return out, cur.Err()
}

// WatchPush opens a dedicated change-stream client with SetTimeout(0) so idle
// streams do not hit client-level CSOT disconnects every 8s while retaining bounded
// connect/server-selection timeouts. The journal sweep at each subscription covers
// any writes during reconnect windows.
func (b *MongoBackend) WatchPush(ctx context.Context, onWakeup func(seq int64)) error {
	if _, err := b.database(); err != nil {
		return err
	}
	const healthyDwell = 10 * time.Second
	streamClient, err := mongo.Connect(b.clientOptions(0))
	if err != nil {
		return fmt.Errorf("connect control document watch client: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		// Best-effort bounded cleanup of dedicated watch client on shutdown.
		_ = streamClient.Disconnect(closeCtx)
		cancel()
	}()
	col := streamClient.Database(b.ep.Database).Collection(mongoChangeEventsCol)

	backoff := 250 * time.Millisecond
	for ctx.Err() == nil {
		cs, watchErr := col.Watch(ctx, mongo.Pipeline{})
		if watchErr == nil {
			openedAt := time.Now()
			onWakeup(0)
			for cs.Next(ctx) {
				var event struct {
					Operation    string `bson:"operationType"`
					FullDocument struct {
						Seq int64 `bson:"seq"`
					} `bson:"fullDocument"`
				}
				if decErr := cs.Decode(&event); decErr != nil {
					onWakeup(0)
					continue
				}
				if event.Operation == "insert" {
					backoff = 250 * time.Millisecond
					onWakeup(event.FullDocument.Seq)
				}
			}
			closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			// The failed stream is discarded. Reopening and replay do not depend on cursor cleanup.
			_ = cs.Close(closeCtx)
			cancel()
			if ctx.Err() != nil {
				return nil
			}
			if time.Since(openedAt) >= healthyDwell {
				backoff = 250 * time.Millisecond
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
			backoff = min(2*backoff, 5*time.Second)
		}
	}
	return nil
}

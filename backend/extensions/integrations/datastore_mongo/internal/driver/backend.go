// Package driver implements the pluggable MongoDB adapter behind contracts/infra/datastore.
package driver

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/connstring"
)

const (
	driverID            = "mongodb"
	defaultTimeout      = 8 * time.Second
	defaultMaxPoolSize  = uint64(100)
	defaultScanBatch    = 500
	sequencesCollection = "_dokidoki_sequences"
	maxSequenceRetries  = 4
)

// Plugin builds the passive datastore.DriverPlugin descriptor for assembly registration.
func Plugin() datastore.DriverPlugin {
	return datastore.DriverPlugin{
		ID:      driverID,
		Drivers: []string{"mongodb", "mongo"},
		Open:    Open,
		Probe:   Probe,
	}
}

// Prober builds the passive storage.EndpointProber descriptor for assembly registration.
func Prober() storage.EndpointProber {
	return storage.EndpointProber{
		ID:      driverID,
		Drivers: []string{"mongodb", "mongo"},
		Probe:   Probe,
	}
}

type mongoTTLRule struct {
	field       string
	expireAfter time.Duration
}

// Backend wraps a live MongoDB client and database implementing datastore.Backend.
type Backend struct {
	endpointID string
	database   string
	client     *mongo.Client
	db         *mongo.Database

	ttlMu    sync.RWMutex
	ttlRules map[string][]mongoTTLRule

	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

var _ datastore.Backend = (*Backend)(nil)

type parsedEndpoint struct {
	clientOpts *options.ClientOptions
	database   string
	timeout    time.Duration
}

func parseEndpoint(ep storage.Endpoint, requireDatabase bool) (parsedEndpoint, error) {
	uri := strings.TrimSpace(ep.URI)
	if uri == "" {
		return parsedEndpoint{}, fmt.Errorf("%w: mongodb endpoint %q requires uri", datastore.ErrInvalidQuery, ep.ID)
	}
	if !strings.HasPrefix(uri, connstring.SchemeMongoDBSRV+"://") {
		if _, err := connstring.ParseAndValidate(uri); err != nil {
			return parsedEndpoint{}, fmt.Errorf("%w: invalid mongodb uri for endpoint %q: %v", datastore.ErrInvalidQuery, ep.ID, err)
		}
	}

	dbName := strings.TrimSpace(ep.Database)
	if dbName == "" {
		dbName = extractURIDatabase(uri)
	}
	if requireDatabase && dbName == "" {
		return parsedEndpoint{}, fmt.Errorf("%w: mongodb endpoint %q requires database", datastore.ErrInvalidQuery, ep.ID)
	}

	authMech := ""
	if ep.Options != nil {
		authMech = strings.ToUpper(strings.TrimSpace(ep.Options["authMechanism"]))
	}
	isX509Auth := authMech == "MONGODB-X509" || (ep.Username != "" && ep.Password == "" && strings.TrimSpace(ep.TLSCert) != "" && strings.TrimSpace(ep.TLSKey) != "")
	if !isX509Auth && !uriHasUserInfo(uri) && (ep.Username == "") != (ep.Password == "") {
		return parsedEndpoint{}, fmt.Errorf("%w: mongodb endpoint %q requires both username and password", datastore.ErrInvalidQuery, ep.ID)
	}

	timeout := defaultTimeout
	if strings.TrimSpace(ep.Timeout) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout))
		if err != nil || d <= 0 {
			return parsedEndpoint{}, fmt.Errorf("%w: invalid timeout %q for endpoint %q", datastore.ErrInvalidQuery, ep.Timeout, ep.ID)
		}
		timeout = d
	}

	maxPool := ep.MaxPoolSize
	if maxPool == 0 {
		maxPool = defaultMaxPoolSize
	}
	if maxPool > math.MaxUint32 {
		return parsedEndpoint{}, fmt.Errorf("%w: maxPoolSize %d exceeds uint32 limit", datastore.ErrInvalidQuery, maxPool)
	}

	mode := storage.ResolveTLSMode(ep)
	forceTLS := mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull || strings.HasPrefix(strings.ToLower(uri), "mongodb+srv://")
	if mode == storage.TLSModeDisable {
		forceTLS = false
	}
	tlsCfg, _, err := storage.BuildClientTLSConfig(ep, "", forceTLS)
	if err != nil {
		return parsedEndpoint{}, fmt.Errorf("%w: endpoint %q TLS config: %v", datastore.ErrInvalidQuery, ep.ID, err)
	}

	opts := options.Client().
		ApplyURI(uri).
		SetMaxPoolSize(maxPool).
		SetMinPoolSize(0).
		SetMaxConnIdleTime(90 * time.Second).
		SetConnectTimeout(timeout).
		SetServerSelectionTimeout(timeout).
		SetReadPreference(resolveReadPref(ep.Options))

	if opts.MaxConnecting == nil || *opts.MaxConnecting == 0 {
		opts.SetMaxConnecting(2)
	}
	appName := "DokiDoki"
	if ep.Options != nil && strings.TrimSpace(ep.Options["appName"]) != "" {
		appName = strings.TrimSpace(ep.Options["appName"])
	}
	opts.SetAppName(appName)

	if isX509Auth {
		opts.SetAuth(options.Credential{
			AuthMechanism: "MONGODB-X509",
			Username:      ep.Username,
		})
	} else if ep.Username != "" && ep.Password != "" {
		authSource := "admin"
		if ep.Options != nil && strings.TrimSpace(ep.Options["authSource"]) != "" {
			authSource = strings.TrimSpace(ep.Options["authSource"])
		}
		opts.SetAuth(options.Credential{
			AuthSource: authSource,
			Username:   ep.Username,
			Password:   ep.Password,
		})
	}
	if tlsCfg != nil {
		opts.SetTLSConfig(tlsCfg)
	}

	return parsedEndpoint{
		clientOpts: opts,
		database:   dbName,
		timeout:    timeout,
	}, nil
}

func extractURIDatabase(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(u.Path), "/")
}

func resolveReadPref(opts map[string]string) *readpref.ReadPref {
	if opts == nil {
		return readpref.Primary()
	}
	switch strings.ToLower(strings.TrimSpace(opts["readPreference"])) {
	case "secondarypreferred", "secondary_preferred":
		return readpref.SecondaryPreferred()
	case "primarypreferred", "primary_preferred":
		return readpref.PrimaryPreferred()
	case "secondary":
		return readpref.Secondary()
	case "nearest":
		return readpref.Nearest()
	default:
		return readpref.Primary()
	}
}

func uriHasUserInfo(rawURI string) bool {
	u, err := url.Parse(rawURI)
	return err == nil && u.User != nil && u.User.Username() != ""
}

// Open connects to a MongoDB endpoint, verifies primary reachability, and returns a Backend.
func Open(ctx context.Context, ep storage.Endpoint) (datastore.Backend, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, err := parseEndpoint(ep, true)
	if err != nil {
		return nil, err
	}
	client, err := mongo.Connect(cfg.clientOpts)
	if err != nil {
		return nil, fmt.Errorf("%w: connect mongodb endpoint %q: %w", datastore.ErrUnavailable, ep.ID, err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.timeout)
	pingErr := client.Ping(pingCtx, readpref.Primary())
	cancel()
	if pingErr != nil {
		closeCtx, closeCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		discErr := client.Disconnect(closeCtx)
		closeCancel()
		if errors.Is(pingErr, context.Canceled) || errors.Is(pingErr, context.DeadlineExceeded) {
			return nil, errors.Join(pingErr, discErr)
		}
		return nil, errors.Join(fmt.Errorf("%w: ping mongodb endpoint %q: %w", datastore.ErrUnavailable, ep.ID, pingErr), discErr)
	}

	return &Backend{
		endpointID: ep.ID,
		database:   cfg.database,
		client:     client,
		db:         client.Database(cfg.database),
		ttlRules:   map[string][]mongoTTLRule{},
	}, nil
}

// Probe performs an isolated live connectivity check against ep without retaining a pool.
func Probe(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	driverName := strings.TrimSpace(ep.Driver)
	if driverName == "" {
		driverName = driverID
	}
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  driverName,
		Kind:    storage.KindDocument,
		EffectiveOptions: map[string]string{
			"tlsMode": string(storage.ResolveTLSMode(ep)),
		},
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, err := parseEndpoint(ep, false)
	if err != nil {
		res.Error = sanitizeMongoProbeError(err, ep.Password)
		res.Stage = storage.ProbeStageAddress
		res.HintCode = "mongodb_invalid_config"
		res.Hint = "MongoDB 连接地址、认证参数或 TLS 证书格式无效，请检查 mongodb:// URI 与 PEM 证书。"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	client, err := mongo.Connect(cfg.clientOpts)
	if err != nil {
		res.Error = sanitizeMongoProbeError(err, ep.Password)
		res.Stage, res.HintCode, res.Hint = classifyMongoProbeError(err)
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if discErr := client.Disconnect(closeCtx); discErr != nil && res.Error == "" {
			res.Error = sanitizeMongoProbeError(discErr, ep.Password)
		}
	}()

	probeCtx, cancel := context.WithTimeout(ctx, cfg.timeout)
	defer cancel()
	if err := client.Ping(probeCtx, readpref.Primary()); err != nil {
		res.Error = sanitizeMongoProbeError(err, ep.Password)
		res.Stage, res.HintCode, res.Hint = classifyMongoProbeError(err)
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	details := map[string]string{}
	if cfg.database != "" {
		details["database"] = cfg.database
	}
	var hello struct {
		SetName           string `bson:"setName"`
		IsWritablePrimary bool   `bson:"isWritablePrimary"`
		MaxWireVersion    int32  `bson:"maxWireVersion"`
	}
	if err := client.Database("admin").RunCommand(probeCtx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err == nil {
		if hello.SetName != "" {
			details["replicaSet"] = hello.SetName
		}
		details["writablePrimary"] = strconv.FormatBool(hello.IsWritablePrimary)
		if hello.MaxWireVersion > 0 {
			details["maxWireVersion"] = strconv.Itoa(int(hello.MaxWireVersion))
		}
	}

	res.Reachable = true
	res.Stage = storage.ProbeStageReady
	res.LatencyMs = time.Since(start).Milliseconds()
	if len(details) > 0 {
		res.Details = details
	}
	return res
}

func sanitizeMongoProbeError(err error, secret string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "********")
	}
	return msg
}

func classifyMongoProbeError(err error) (stage, code, hint string) {
	if err == nil {
		return storage.ProbeStageReady, "", ""
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "authentication failed") || strings.Contains(lower, "auth error") || strings.Contains(lower, "unauthorized") {
		return storage.ProbeStageAuth, "mongodb_auth_failed", "MongoDB 认证失败：请核对用户名、密码以及认证源数据库（authSource，默认为 admin）。"
	}
	return storage.ClassifyProbeTransportError(err)
}

func (b *Backend) DriverName() string { return driverID }
func (b *Backend) EndpointID() string { return b.endpointID }

func (b *Backend) Collection(owner, name string) datastore.Collection {
	return &mongoCollection{
		backend: b,
		owner:   owner,
		name:    name,
	}
}

func (b *Backend) Ping(ctx context.Context) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.client.Ping(ctx, readpref.Primary()); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %w", datastore.ErrUnavailable, err)
	}
	return nil
}

func (b *Backend) Close(ctx context.Context) error {
	b.closed.Store(true)
	b.closeOnce.Do(func() {
		if ctx == nil {
			ctx = context.Background()
		}
		closeCtx := ctx
		var cancel context.CancelFunc
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			closeCtx, cancel = context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
		}
		b.closeErr = b.client.Disconnect(closeCtx)
	})
	return b.closeErr
}

// resolveCtx enforces single-owner transaction isolation and detaches leaked MongoDB
// sessions when transaction.DetachOwner has stripped ownership from ctx.
func (b *Backend) resolveCtx(ctx context.Context, owner string) (context.Context, error) {
	if b.closed.Load() {
		return nil, datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	handle, hasHandle, err := transaction.HandleFrom(ctx, owner)
	if err != nil {
		return nil, err
	}
	if hasHandle {
		txCtx, ok := handle.(context.Context)
		if !ok {
			return nil, transaction.ErrCrossOwnerTransaction
		}
		sess := mongo.SessionFromContext(txCtx)
		if sess == nil || sess.Client() != b.client {
			return nil, transaction.ErrCrossOwnerTransaction
		}
		if mongo.SessionFromContext(ctx) == sess {
			return ctx, nil
		}
		return mongo.NewSessionContext(ctx, sess), nil
	}
	// DetachOwner strips transaction ownership markers without clearing mongo-driver's
	// internal session key; replace it with nil so detached calls run outside any tx.
	if mongo.SessionFromContext(ctx) != nil {
		return mongo.NewSessionContext(ctx, nil), nil
	}
	return ctx, nil
}

// WithinTx executes fn inside a snapshot/majority MongoDB session transaction isolated
// strictly to owner.
func (b *Backend) WithinTx(ctx context.Context, owner string, fn func(txCtx context.Context) error) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if fn == nil {
		return fmt.Errorf("%w: transaction callback is nil", datastore.ErrInvalidQuery)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	handle, hasHandle, err := transaction.HandleFrom(ctx, owner)
	if err != nil {
		return err
	}
	if hasHandle {
		txCtx, ok := handle.(context.Context)
		if !ok {
			return transaction.ErrCrossOwnerTransaction
		}
		sess := mongo.SessionFromContext(txCtx)
		if sess == nil || sess.Client() != b.client {
			return transaction.ErrCrossOwnerTransaction
		}
		if sess.TransactionRunning() {
			if mongo.SessionFromContext(ctx) == sess {
				return fn(ctx)
			}
			nested := mongo.NewSessionContext(ctx, sess)
			return fn(transaction.WithHandle(nested, owner, nested))
		}
	}

	if mongo.SessionFromContext(ctx) != nil {
		ctx = mongo.NewSessionContext(ctx, nil)
	}

	txOpts := options.Transaction().
		SetWriteConcern(writeconcern.Majority()).
		SetReadConcern(readconcern.Snapshot()).
		SetReadPreference(readpref.Primary())

	runErr := b.client.UseSession(ctx, func(sc context.Context) error {
		sess := mongo.SessionFromContext(sc)
		_, err := sess.WithTransaction(sc, func(txCtx context.Context) (any, error) {
			scopedCtx := transaction.WithHandle(txCtx, owner, txCtx)
			return nil, fn(scopedCtx)
		}, txOpts)
		return err
	})
	return mapCommitErr(runErr)
}

type unconfirmedCommitError struct{ cause error }

func (e unconfirmedCommitError) Error() string { return transaction.ErrCommitUnconfirmed.Error() }
func (e unconfirmedCommitError) Unwrap() error { return e.cause }
func (e unconfirmedCommitError) Is(target error) bool {
	return target == transaction.ErrCommitUnconfirmed
}

func mapCommitErr(err error) error {
	if err == nil {
		return nil
	}
	if hasUnknownCommitLabel(err) {
		return unconfirmedCommitError{cause: err}
	}
	return mapMongoErr(err)
}

func hasUnknownCommitLabel(err error) bool {
	for err != nil {
		if labeled, ok := err.(mongo.ServerError); ok && labeled.HasErrorLabel("UnknownTransactionCommitResult") {
			return true
		}
		if group, ok := err.(interface{ Unwrap() []error }); ok {
			for _, cause := range group.Unwrap() {
				if hasUnknownCommitLabel(cause) {
					return true
				}
			}
			return false
		}
		err = errors.Unwrap(err)
	}
	return false
}

func (b *Backend) EnsureCollection(ctx context.Context, spec datastore.CollectionSpec) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		return fmt.Errorf("%w: collection name is required", datastore.ErrInvalidQuery)
	}

	if err := b.db.CreateCollection(ctx, name); err != nil {
		var cmdErr mongo.CommandError
		if !errors.As(err, &cmdErr) || cmdErr.Code != 48 { // 48 = NamespaceExists
			return mapMongoErr(err)
		}
	}

	desired := make([]compiledIndex, 0, len(spec.Indexes)+1)
	hasRetentionTTL := false
	rules := extractMongoTTLRules(spec)
	b.setTTLRules(name, rules)
	for _, idxSpec := range spec.Indexes {
		ci, err := compileIndex(idxSpec, false)
		if err != nil {
			return err
		}
		if spec.RetentionAt != "" && len(ci.keys) == 1 && ci.keys[0].Key == spec.RetentionAt && ci.expireAfterSeconds != nil {
			hasRetentionTTL = true
		}
		desired = append(desired, ci)
	}
	if spec.RetentionAt != "" && !hasRetentionTTL {
		ttlSpec := datastore.IndexSpec{
			Name: "ttl_" + strings.ReplaceAll(spec.RetentionAt, ".", "_"),
			Keys: []datastore.IndexKey{datastore.AscKey(spec.RetentionAt)},
		}
		ci, err := compileIndex(ttlSpec, true)
		if err != nil {
			return err
		}
		desired = append(desired, ci)
	}

	if len(desired) == 0 {
		return nil
	}

	coll := b.db.Collection(name)
	existing, err := listRawIndexes(ctx, coll)
	if err != nil {
		return err
	}

	// Build missing indexes together so a new collection needs a single build.
	var missing []mongo.IndexModel
	for _, want := range desired {
		if !matchesAnyExistingIndex(existing, want) {
			missing = append(missing, want.model)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if _, createErr := coll.Indexes().CreateMany(ctx, missing); createErr == nil {
		return nil
	} else {
		var cmdErr mongo.CommandError
		if !errors.As(createErr, &cmdErr) || (cmdErr.Code != 85 && cmdErr.Code != 86) {
			return mapMongoErr(createErr)
		}
	}
	// Another installer may have built an equivalent index under a different name.
	existing, err = listRawIndexes(ctx, coll)
	if err != nil {
		return err
	}
	for _, want := range desired {
		if matchesAnyExistingIndex(existing, want) {
			continue
		}
		_, createErr := coll.Indexes().CreateOne(ctx, want.model)
		if createErr == nil {
			existing, err = listRawIndexes(ctx, coll)
			if err != nil {
				return err
			}
			continue
		}
		// Re-check equivalence on index conflict in case another instance created it concurrently.
		var cmdErr mongo.CommandError
		if errors.As(createErr, &cmdErr) && (cmdErr.Code == 85 || cmdErr.Code == 86) {
			refreshed, listErr := listRawIndexes(ctx, coll)
			if listErr == nil && matchesAnyExistingIndex(refreshed, want) {
				existing = refreshed
				continue
			}
		}
		return mapMongoErr(createErr)
	}
	return nil
}

type rawIndexDoc struct {
	Name               string `bson:"name"`
	Key                bson.D `bson:"key"`
	Unique             bool   `bson:"unique"`
	Partial            bson.D `bson:"partialFilterExpression"`
	ExpireAfterSeconds *int32 `bson:"expireAfterSeconds"`
}

func listRawIndexes(ctx context.Context, coll *mongo.Collection) ([]rawIndexDoc, error) {
	cur, err := coll.Indexes().List(ctx)
	if err != nil {
		var cmdErr mongo.CommandError
		if errors.As(err, &cmdErr) && cmdErr.Code == 26 { // 26 = NamespaceNotFound
			return nil, nil
		}
		return nil, mapMongoErr(err)
	}
	var out []rawIndexDoc
	allErr := cur.All(ctx, &out)
	closeErr := cur.Close(ctx)
	if allErr != nil {
		return nil, errors.Join(mapMongoErr(allErr), closeErr)
	}
	if closeErr != nil {
		return nil, mapMongoErr(closeErr)
	}
	return out, nil
}

func matchesAnyExistingIndex(existing []rawIndexDoc, want compiledIndex) bool {
	for _, idx := range existing {
		if indexEquivalent(idx, want) {
			return true
		}
	}
	return false
}

func indexEquivalent(existing rawIndexDoc, want compiledIndex) bool {
	if existing.Unique != want.unique {
		return false
	}
	if (existing.ExpireAfterSeconds == nil) != (want.expireAfterSeconds == nil) {
		return false
	}
	if existing.ExpireAfterSeconds != nil && *existing.ExpireAfterSeconds != *want.expireAfterSeconds {
		return false
	}
	if len(existing.Key) != len(want.keys) {
		return false
	}
	for i := range existing.Key {
		if existing.Key[i].Key != want.keys[i].Key {
			return false
		}
		if normalizeIndexDir(existing.Key[i].Value) != normalizeIndexDir(want.keys[i].Value) {
			return false
		}
	}
	if len(existing.Partial) == 0 && len(want.partial) == 0 {
		return true
	}
	return reflect.DeepEqual(normalizePartialDoc(BSONToDoc(existing.Partial)), normalizePartialDoc(BSONToDoc(want.partial)))
}

func normalizePartialDoc(doc datastore.Document) map[string]any {
	out := make(map[string]any, len(doc))
	for k, v := range doc {
		out[k] = normalizePartialVal(v)
	}
	return out
}

func normalizePartialVal(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 1 {
			if eqVal, ok := x["$eq"]; ok {
				return normalizePartialVal(eqVal)
			}
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizePartialVal(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizePartialVal(val)
		}
		return out
	default:
		return v
	}
}

func normalizeIndexDir(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int32:
		return int(x)
	case int64:
		return int(x)
	case float64:
		return int(x)
	default:
		return 0
	}
}

func (b *Backend) Inspect(ctx context.Context, name string) (datastore.CollectionStats, error) {
	if b.closed.Load() {
		return datastore.CollectionStats{}, datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return datastore.CollectionStats{}, err
	}
	if strings.TrimSpace(name) == "" {
		return datastore.CollectionStats{}, fmt.Errorf("%w: collection name is required", datastore.ErrInvalidQuery)
	}

	coll := b.db.Collection(name)
	count, err := coll.CountDocuments(ctx, bson.D{})
	if err != nil {
		return datastore.CollectionStats{}, mapMongoErr(err)
	}
	rawIndexes, err := listRawIndexes(ctx, coll)
	if err != nil {
		return datastore.CollectionStats{}, err
	}
	infos := make([]datastore.IndexInfo, 0, len(rawIndexes))
	for _, idx := range rawIndexes {
		keys := make([]string, 0, len(idx.Key))
		for _, k := range idx.Key {
			keys = append(keys, fmt.Sprintf("%s:%d", k.Key, normalizeIndexDir(k.Value)))
		}
		infos = append(infos, datastore.IndexInfo{
			Name:   idx.Name,
			Unique: idx.Unique,
			Keys:   keys,
		})
	}
	return datastore.CollectionStats{
		Name:    name,
		Count:   count,
		Indexes: infos,
	}, nil
}

func (b *Backend) ListCollections(ctx context.Context) ([]string, error) {
	if b.closed.Load() {
		return nil, datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	names, err := b.db.ListCollectionNames(ctx, bson.D{})
	if err != nil {
		return nil, mapMongoErr(err)
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, "system.") || name == sequencesCollection {
			continue
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return out, nil
}

func (b *Backend) ScanCollection(ctx context.Context, name string, batchSize int, fn func(batch []datastore.RawDoc) error) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: collection name is required", datastore.ErrInvalidQuery)
	}
	if fn == nil {
		return fmt.Errorf("%w: scan callback is nil", datastore.ErrInvalidQuery)
	}
	if batchSize <= 0 {
		batchSize = defaultScanBatch
	}

	coll := b.db.Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
	findOpts := options.Find().
		SetSort(bson.D{{Key: "_id", Value: 1}}).
		SetBatchSize(int32(batchSize))

	cur, err := coll.Find(ctx, bson.D{}, findOpts)
	if err != nil {
		return mapMongoErr(err)
	}

	rules := b.ttlRulesFor(name)
	now := time.Now().UTC()
	batch := make([]datastore.RawDoc, 0, batchSize)
	var scanErr error
	for cur.Next(ctx) {
		var raw bson.D
		if err := cur.Decode(&raw); err != nil {
			scanErr = mapMongoErr(err)
			break
		}
		doc := BSONToDoc(raw)
		idStr := extractRawID(doc)
		expiresAt := computeMongoExpiresAt(doc, rules)
		if expiresAt != nil && !expiresAt.After(now) {
			continue
		}
		batch = append(batch, datastore.RawDoc{
			ID:        idStr,
			Doc:       doc,
			ExpiresAt: expiresAt,
		})
		if len(batch) >= batchSize {
			if err := fn(batch); err != nil {
				scanErr = err
				break
			}
			batch = make([]datastore.RawDoc, 0, batchSize)
		}
	}
	if scanErr == nil {
		if err := cur.Err(); err != nil {
			scanErr = mapMongoErr(err)
		} else if len(batch) > 0 {
			scanErr = fn(batch)
		}
	}
	closeErr := cur.Close(ctx)
	return errors.Join(scanErr, closeErr)
}

func extractRawID(doc datastore.Document) string {
	raw, ok := doc["_id"]
	if !ok || raw == nil {
		return ""
	}
	if s, ok := raw.(string); ok {
		return s
	}
	return fmt.Sprint(raw)
}

func (b *Backend) UpsertRawBatch(ctx context.Context, name string, batch []datastore.RawDoc) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: collection name is required", datastore.ErrInvalidQuery)
	}
	if len(batch) == 0 {
		return nil
	}

	rules := b.ttlRulesFor(name)
	models := make([]mongo.WriteModel, 0, len(batch))
	for _, item := range batch {
		doc := datastore.CloneDoc(item.Doc)
		if doc == nil {
			doc = datastore.Document{}
		}
		if item.ID != "" {
			doc["_id"] = item.ID
		} else {
			datastore.EnsureDocID(doc, "_id")
		}
		// Coerce only schema-declared TTL fields from RFC3339 strings to native BSON DateTime
		// without ever injecting synthetic keys that mutate the migrated document body.
		coerceMongoTTLFields(doc, rules)
		bsonDoc, err := DocToBSON(doc)
		if err != nil {
			return err
		}
		idVal, err := GoValToBSON(doc["_id"])
		if err != nil {
			return err
		}
		models = append(models, mongo.NewReplaceOneModel().
			SetFilter(bson.D{{Key: "_id", Value: idVal}}).
			SetReplacement(bsonDoc).
			SetUpsert(true))
	}

	_, err := b.db.Collection(name).BulkWrite(ctx, models, options.BulkWrite().SetOrdered(true))
	return mapMongoErr(err)
}

func extractMongoTTLRules(spec datastore.CollectionSpec) []mongoTTLRule {
	var rules []mongoTTLRule
	seenRetention := false
	for _, idx := range spec.Indexes {
		if idx.ExpireAfter > 0 && len(idx.Keys) == 1 && strings.TrimSpace(idx.Keys[0].Field) != "" {
			field := strings.TrimSpace(idx.Keys[0].Field)
			rules = append(rules, mongoTTLRule{field: field, expireAfter: idx.ExpireAfter})
			if field == spec.RetentionAt {
				seenRetention = true
			}
		}
	}
	if field := strings.TrimSpace(spec.RetentionAt); field != "" && !seenRetention {
		rules = append(rules, mongoTTLRule{field: field})
	}
	return rules
}

func (b *Backend) setTTLRules(name string, rules []mongoTTLRule) {
	b.ttlMu.Lock()
	if b.ttlRules == nil {
		b.ttlRules = map[string][]mongoTTLRule{}
	}
	b.ttlRules[name] = slices.Clone(rules)
	b.ttlMu.Unlock()
}

func (b *Backend) ttlRulesFor(name string) []mongoTTLRule {
	b.ttlMu.RLock()
	rules := b.ttlRules[name]
	b.ttlMu.RUnlock()
	return rules
}

func coerceMongoTTLFields(doc datastore.Document, rules []mongoTTLRule) {
	for _, rule := range rules {
		if rule.field == "" {
			continue
		}
		raw, ok := lookupPath(doc, rule.field)
		if !ok {
			continue
		}
		if s, isStr := raw.(string); isStr {
			if parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(s)); err == nil && !parsed.IsZero() {
				setPath(doc, rule.field, parsed.UTC())
			}
		}
	}
}

func computeMongoExpiresAt(doc datastore.Document, rules []mongoTTLRule) *time.Time {
	if len(rules) == 0 {
		if ts, ok := parseMongoTimestamp(doc["expiresAt"]); ok {
			t := ts.UTC()
			return &t
		}
		return nil
	}
	var earliest *time.Time
	for _, rule := range rules {
		raw, ok := lookupPath(doc, rule.field)
		if !ok {
			continue
		}
		ts, ok := parseMongoTimestamp(raw)
		if !ok {
			continue
		}
		exp := ts.UTC().Add(rule.expireAfter)
		if earliest == nil || exp.Before(*earliest) {
			t := exp
			earliest = &t
		}
	}
	return earliest
}

func parseMongoTimestamp(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		if x.IsZero() {
			return time.Time{}, false
		}
		return x.UTC(), true
	case *time.Time:
		if x == nil || x.IsZero() {
			return time.Time{}, false
		}
		return x.UTC(), true
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(x)); err == nil && !parsed.IsZero() {
			return parsed.UTC(), true
		}
	}
	return time.Time{}, false
}

func lookupPath(doc map[string]any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	var cur any = doc
	for _, part := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			if dm, ok2 := cur.(datastore.Document); ok2 {
				m = map[string]any(dm)
			} else {
				return nil, false
			}
		}
		val, exists := m[part]
		if !exists {
			return nil, false
		}
		cur = val
	}
	return cur, true
}

func setPath(doc map[string]any, path string, val any) {
	parts := strings.Split(path, ".")
	cur := doc
	for i := 0; i < len(parts)-1; i++ {
		next, ok := cur[parts[i]]
		if !ok {
			return
		}
		switch m := next.(type) {
		case map[string]any:
			cur = m
		case datastore.Document:
			cur = map[string]any(m)
		default:
			return
		}
	}
	cur[parts[len(parts)-1]] = val
}

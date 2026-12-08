package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/config"
)

const (
	// JobKindDeliverActivity is the jobs.handlers@1 kind for signed cross-instance delivery.
	JobKindDeliverActivity = "federation.deliver-activity"

	activityStreamsContext = "https://www.w3.org/ns/activitystreams"
	publicAudienceURI      = "https://www.w3.org/ns/activitystreams#Public"
)

// Options configures the federation domain engine without net/http dependencies.
type Options struct {
	RemoteKeys    hotcache.Namespace
	Store         api.Store
	SignedDeliver api.SignedDeliverFunc
	KeyFetcher    api.RemoteKeyFetcher
	Jobs          jobs.Enqueuer
	RuntimeCfg    runtimecfg.Reader
	Clock         clock.Source
	Random        io.Reader
	Logger        *slog.Logger
}

// Service implements api.Engine cleanly without net/http imports.
type Service struct {
	remoteKeys hotcache.Namespace
	store      api.Store
	deliver    api.SignedDeliverFunc
	keyFetcher api.RemoteKeyFetcher
	jobs       jobs.Enqueuer
	runtimeCfg runtimecfg.Reader
	clk        clock.Source
	rng        io.Reader
	logger     *slog.Logger
}

// New constructs a federation Engine service.
func New(opts Options) *Service {
	return &Service{
		store:      opts.Store,
		remoteKeys: opts.RemoteKeys,
		deliver:    opts.SignedDeliver,
		keyFetcher: opts.KeyFetcher,
		jobs:       opts.Jobs,
		runtimeCfg: opts.RuntimeCfg,
		clk:        opts.Clock,
		rng:        opts.Random,
		logger:     opts.Logger,
	}
}

func (s *Service) now() time.Time {
	return clock.Now(s.clk).UTC()
}

func (s *Service) newID() (string, error) {
	return entropy.UUIDv7(s.rng)
}

// ActorURI builds the canonical ActivityPub Person URI for handle on instanceDomain.
func ActorURI(instanceDomain, handle string) string {
	return fmt.Sprintf("https://%s/api/v1/federation/actors/%s", strings.ToLower(strings.TrimSpace(instanceDomain)), strings.ToLower(strings.TrimSpace(handle)))
}

// ActorKeyID builds the canonical ActivityPub main-key ID URI.
func ActorKeyID(instanceDomain, handle string) string {
	return ActorURI(instanceDomain, handle) + "#main-key"
}

// ActorDID builds the ATProto did:web identifier for handle on instanceDomain.
func ActorDID(instanceDomain, handle string) string {
	return fmt.Sprintf("did:web:%s:users:%s", strings.ToLower(strings.TrimSpace(instanceDomain)), strings.ToLower(strings.TrimSpace(handle)))
}

// EvaluateDomain checks persisted domain policies + runtimecfg block/allow lists.
// Deny rules always win over allow rules.
func (s *Service) EvaluateDomain(ctx context.Context, domain string) (api.DomainDecision, error) {
	return EvaluateDomainWith(ctx, s.store, s.runtimeCfg, domain)
}

// EvaluateDomainWith evaluates defederation policy using store + runtimecfg without
// requiring a constructed Service (shared with outbound redirect/delivery policy checks).
func EvaluateDomainWith(ctx context.Context, store api.Store, runtimeCfg runtimecfg.Reader, domain string) (api.DomainDecision, error) {
	norm := strings.ToLower(strings.TrimSpace(domain))
	if norm == "" {
		return api.DomainDecision{Allowed: false, Action: api.DomainActionBlock}, nil
	}
	cfg := config.Load(ctx, runtimeCfg)
	blocked := config.ParseDomainCSV(cfg.BlockedDomains)
	if slices.Contains(blocked, norm) {
		return api.DomainDecision{Allowed: false, Action: api.DomainActionBlock}, nil
	}

	var dbPolicy api.DomainPolicy
	var hasDB bool
	if store != nil {
		p, found, err := store.GetDomainPolicy(ctx, norm)
		if err != nil {
			return api.DomainDecision{}, err
		}
		dbPolicy = p
		hasDB = found
	}
	if hasDB {
		switch dbPolicy.Action {
		case api.DomainActionBlock:
			return api.DomainDecision{Allowed: false, Action: api.DomainActionBlock}, nil
		case api.DomainActionSilence:
			return api.DomainDecision{Allowed: true, Silenced: true, Action: api.DomainActionSilence}, nil
		case api.DomainActionAllow:
			return api.DomainDecision{Allowed: true, Action: api.DomainActionAllow}, nil
		}
	}

	allowed := config.ParseDomainCSV(cfg.AllowedDomains)
	if len(allowed) > 0 && !slices.Contains(allowed, norm) {
		return api.DomainDecision{Allowed: false, Action: api.DomainActionBlock}, nil
	}
	return api.DomainDecision{Allowed: true, Action: api.DomainActionAllow}, nil
}

// RemoteKeys bounds both retained bytes and simultaneous loads for an actor key.
func RemoteKeys(factory hotcache.Factory) (hotcache.Namespace, error) {
	if factory == nil {
		return nil, nil
	}
	return factory.Namespace(hotcache.Spec{
		Name:          "federation-keys",
		MaxEntries:    512,
		MaxBytes:      2 << 20,
		MaxEntryBytes: 16 << 10,
		DefaultTTL:    time.Minute,
		LoadTimeout:   10 * time.Second,
	})
}

// FetchRemotePublicKey delegates remote key lookup after enforcing domain policy.
func (s *Service) FetchRemotePublicKey(ctx context.Context, keyID string) (api.RemoteKey, error) {
	u, err := url.Parse(strings.TrimSpace(keyID))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" {
		return api.RemoteKey{}, api.ErrInvalidSignature
	}
	dec, err := s.EvaluateDomain(ctx, u.Hostname())
	if err != nil {
		return api.RemoteKey{}, err
	}
	if !dec.Allowed {
		return api.RemoteKey{}, api.ErrDomainBlocked
	}
	if s.keyFetcher == nil {
		return api.RemoteKey{}, api.ErrInvalidSignature
	}
	return hotcache.Load(ctx, s.remoteKeys, keyID, func(loadCtx context.Context) (api.RemoteKey, int64, time.Duration, error) {
		key, err := s.keyFetcher(loadCtx, keyID)
		return key, int64(len(keyID) + len(key.PublicKeyPEM) + len(key.InboxURL)), 0, err
	})
}

// OptInOrUpdate enables/disables federation for accountID, generating an RSA-2048 keypair
// and did:web identifier on first opt-in.
func (s *Service) OptInOrUpdate(ctx context.Context, accountID string, uid int64, enabled bool, handle, displayName, summary string) (api.ActorRecord, error) {
	if s.store == nil {
		return api.ActorRecord{}, errors.New("federation store unavailable")
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.Enabled {
		return api.ActorRecord{}, api.ErrDisabled
	}

	existing, found, err := s.store.GetActorByAccount(ctx, accountID)
	if err != nil {
		return api.ActorRecord{}, err
	}
	normHandle := strings.ToLower(strings.TrimSpace(handle))
	if normHandle == "" && found {
		normHandle = existing.Handle
	}
	if normHandle == "" {
		return api.ActorRecord{}, errors.New("federation handle required")
	}

	pubPEM, privPEM := existing.PublicKeyPEM, existing.PrivateKeyPEM
	if !found || pubPEM == "" || privPEM == "" {
		pubPEM, privPEM, err = GenerateRSAKeyPairPEM(s.rng)
		if err != nil {
			return api.ActorRecord{}, err
		}
	}
	if displayName == "" {
		if found && existing.DisplayName != "" {
			displayName = existing.DisplayName
		} else {
			displayName = normHandle
		}
	}
	did := ActorDID(cfg.InstanceDomain, normHandle)
	return s.store.UpsertActor(ctx, api.UpsertActorInput{
		AccountID:     accountID,
		UID:           uid,
		Handle:        normHandle,
		DisplayName:   displayName,
		Summary:       summary,
		Enabled:       enabled,
		PublicKeyPEM:  pubPEM,
		PrivateKeyPEM: privPEM,
		DID:           did,
		Now:           s.now().UnixMilli(),
	})
}

// ProcessInboxActivity validates domain policy & supported activity types, updates follower
// state, records the activity, and enqueues an Accept activity for inbound Follow requests.
func (s *Service) ProcessInboxActivity(ctx context.Context, in api.InboxActivityInput) (api.ActivityRecord, error) {
	if s.store == nil {
		return api.ActivityRecord{}, errors.New("federation store unavailable")
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.Enabled {
		return api.ActivityRecord{}, api.ErrDisabled
	}
	actor, found, err := s.store.GetActorByHandle(ctx, in.LocalHandle)
	if err != nil {
		return api.ActivityRecord{}, err
	}
	if !found || !actor.Enabled {
		return api.ActivityRecord{}, api.ErrNotFound
	}

	dec, err := s.EvaluateDomain(ctx, in.RemoteDomain)
	if err != nil {
		return api.ActivityRecord{}, err
	}
	if !dec.Allowed {
		return api.ActivityRecord{}, api.ErrDomainBlocked
	}

	actID := strings.TrimSpace(in.ActivityID)
	if actID == "" || in.RemoteActorID == "" {
		return api.ActivityRecord{}, api.ErrInvalidActivity
	}
	localURI := ActorURI(cfg.InstanceDomain, actor.Handle)
	switch in.ActivityType {
	case "Follow":
		if in.ObjectID != localURI || in.RemoteInboxURL == "" {
			return api.ActivityRecord{}, api.ErrInvalidActivity
		}
	case "Undo":
		if in.ObjectType != "Follow" || in.ObjectID == "" || in.ObjectActor != in.RemoteActorID || in.ObjectTarget != localURI {
			return api.ActivityRecord{}, api.ErrInvalidActivity
		}
	case "Create", "Delete", "Like", "Announce":
	default:
		return api.ActivityRecord{}, api.ErrUnsupportedType
	}
	nowMs := s.now().UnixMilli()
	rec := api.ActivityRecord{
		ActivityID:     actID,
		LocalHandle:    actor.Handle,
		AccountID:      actor.AccountID,
		Direction:      api.DirectionInbound,
		ActivityType:   in.ActivityType,
		ActorURI:       in.RemoteActorID,
		ObjectID:       in.ObjectID,
		RemoteDomain:   strings.ToLower(in.RemoteDomain),
		Content:        in.Content,
		Summary:        in.Summary,
		InReplyTo:      in.InReplyTo,
		RawPayload:     in.RawPayload,
		DeliveryStatus: "received",
		CreatedAt:      nowMs,
	}
	pending, err := s.store.ApplyInbox(ctx, rec, in.RemoteInboxURL)
	if err != nil {
		return api.ActivityRecord{}, err
	}
	if pending {
		if err := s.enqueueAccept(ctx, cfg.InstanceDomain, actor, actID, in.RemoteActorID, in.RemoteInboxURL, in.RemoteDomain, nowMs); err != nil {
			if s.logger != nil {
				s.logger.Warn("federation accept enqueue failed", "actor", actor.Handle, "error", err)
			}
			return api.ActivityRecord{}, err
		}
		if err := s.store.MarkAcceptQueued(ctx, rec); err != nil {
			return api.ActivityRecord{}, err
		}
	}
	return rec, nil
}

func (s *Service) enqueueAccept(ctx context.Context, instanceDomain string, actor api.ActorRecord, followActivityID, remoteActorID, remoteInboxURL, remoteDomain string, nowMs int64) error {
	if s.jobs == nil && s.deliver == nil {
		return errors.New("federation delivery unavailable")
	}
	localActorURI := ActorURI(instanceDomain, actor.Handle)
	digest := sha256.Sum256([]byte(remoteActorID + "\x00" + followActivityID))
	acceptID := fmt.Sprintf("%s/activities/accept-%x", localActorURI, digest)
	acceptBody, err := json.Marshal(map[string]any{
		"@context": activityStreamsContext,
		"id":       acceptID,
		"type":     "Accept",
		"actor":    localActorURI,
		"object": map[string]any{
			"id":     followActivityID,
			"type":   "Follow",
			"actor":  remoteActorID,
			"object": localActorURI,
		},
	})
	if err != nil {
		return err
	}
	return s.enqueueDeliveryJob(ctx, actor.Handle, acceptID, remoteInboxURL, remoteDomain, acceptBody, nowMs)
}

// PublishNote creates an outbound ActivityPub Create/Note activity and queues signed
// delivery jobs to all accepted followers on allowed domains.
func (s *Service) PublishNote(ctx context.Context, in api.PublishNoteInput) (api.ActivityRecord, int, error) {
	if s.store == nil {
		return api.ActivityRecord{}, 0, errors.New("federation store unavailable")
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.Enabled {
		return api.ActivityRecord{}, 0, api.ErrDisabled
	}
	actor, found, err := s.store.GetActorByAccount(ctx, in.AccountID)
	if err != nil {
		return api.ActivityRecord{}, 0, err
	}
	if !found || !actor.Enabled {
		return api.ActivityRecord{}, 0, api.ErrActorNotOptedIn
	}

	id, err := s.newID()
	if err != nil {
		return api.ActivityRecord{}, 0, err
	}
	now := s.now()
	nowMs := now.UnixMilli()
	localActorURI := ActorURI(cfg.InstanceDomain, actor.Handle)
	activityID := localActorURI + "/activities/" + id
	noteID := localActorURI + "/notes/" + id

	noteObj := map[string]any{
		"id":           noteID,
		"type":         "Note",
		"attributedTo": localActorURI,
		"content":      in.Content,
		"published":    now.Format(time.RFC3339),
		"to":           []string{publicAudienceURI},
		"cc":           []string{localActorURI + "/followers"},
	}
	if in.Summary != "" {
		noteObj["summary"] = in.Summary
	}
	if in.InReplyTo != "" {
		noteObj["inReplyTo"] = in.InReplyTo
	}

	payload, err := json.Marshal(map[string]any{
		"@context":  activityStreamsContext,
		"id":        activityID,
		"type":      "Create",
		"actor":     localActorURI,
		"published": now.Format(time.RFC3339),
		"to":        []string{publicAudienceURI},
		"cc":        []string{localActorURI + "/followers"},
		"object":    noteObj,
	})
	if err != nil {
		return api.ActivityRecord{}, 0, err
	}

	rec := api.ActivityRecord{
		ActivityID:     activityID,
		LocalHandle:    actor.Handle,
		AccountID:      actor.AccountID,
		Direction:      api.DirectionOutbound,
		ActivityType:   "Create",
		ActorURI:       localActorURI,
		ObjectID:       noteID,
		Content:        in.Content,
		Summary:        in.Summary,
		InReplyTo:      in.InReplyTo,
		RawPayload:     payload,
		DeliveryStatus: "queued",
		CreatedAt:      nowMs,
	}
	if _, err := s.store.SaveActivity(ctx, rec); err != nil {
		return api.ActivityRecord{}, 0, err
	}

	followers, err := s.store.ListFollowers(ctx, actor.Handle, 500)
	if err != nil {
		return rec, 0, err
	}
	seenInboxes := make(map[string]bool)
	queued := 0
	for _, f := range followers {
		inbox := strings.TrimSpace(f.RemoteInboxURL)
		if inbox == "" || seenInboxes[inbox] {
			continue
		}
		dec, err := s.EvaluateDomain(ctx, f.RemoteDomain)
		if err != nil || !dec.Allowed {
			continue
		}
		seenInboxes[inbox] = true
		if err := s.enqueueDeliveryJob(ctx, actor.Handle, activityID, inbox, f.RemoteDomain, payload, nowMs); err == nil {
			queued++
		}
	}
	return rec, queued, nil
}

func (s *Service) enqueueDeliveryJob(ctx context.Context, localHandle, activityID, targetInbox, targetDomain string, body []byte, nowMs int64) error {
	jobPayload, err := json.Marshal(map[string]any{
		"localHandle":  localHandle,
		"activityId":   activityID,
		"targetInbox":  targetInbox,
		"targetDomain": strings.ToLower(strings.TrimSpace(targetDomain)),
		"body":         string(body),
	})
	if err != nil {
		return err
	}
	if s.jobs != nil {
		_, enqErr := s.jobs.Enqueue(ctx, jobs.Request{
			Queue:       jobs.QueueGeneral,
			Kind:        JobKindDeliverActivity,
			DedupeKey:   fmt.Sprintf("fed:%s:%s", activityID, targetInbox),
			Payload:     jobPayload,
			RunAt:       time.UnixMilli(nowMs).UTC(),
			MaxAttempts: 3,
		})
		if enqErr != nil && !errors.Is(enqErr, jobs.ErrDuplicateJob) {
			return enqErr
		}
		return nil
	}
	if s.deliver != nil {
		return s.DeliverJob(ctx, jobPayload)
	}
	return nil
}

// DeliverJob executes one queued cross-instance signed ActivityPub delivery job.
func (s *Service) DeliverJob(ctx context.Context, payload []byte) error {
	if s.store == nil || s.deliver == nil {
		return nil
	}
	cfg := config.Load(ctx, s.runtimeCfg)
	if !cfg.Enabled {
		return nil
	}
	var fields map[string]string
	if err := json.Unmarshal(payload, &fields); err != nil {
		return err
	}
	localHandle := strings.TrimSpace(fields["localHandle"])
	targetInbox := strings.TrimSpace(fields["targetInbox"])
	targetDomain := strings.TrimSpace(fields["targetDomain"])
	body := []byte(fields["body"])
	if localHandle == "" || targetInbox == "" || len(body) == 0 {
		return errors.New("incomplete federation delivery job payload")
	}

	if targetDomain == "" {
		if u, err := url.Parse(targetInbox); err == nil {
			targetDomain = u.Hostname()
		}
	}
	dec, err := s.EvaluateDomain(ctx, targetDomain)
	if err != nil {
		return err
	}
	if !dec.Allowed {
		return nil
	}

	actor, found, err := s.store.GetActorByHandle(ctx, localHandle)
	if err != nil || !found || !actor.Enabled || actor.PrivateKeyPEM == "" {
		return err
	}
	keyID := ActorKeyID(cfg.InstanceDomain, actor.Handle)
	statusCode, err := s.deliver(ctx, targetInbox, keyID, actor.PrivateKeyPEM, body, s.now())
	if err != nil {
		return err
	}
	if statusCode >= 500 || statusCode == 429 {
		return fmt.Errorf("remote inbox transient status %d", statusCode)
	}
	return nil
}

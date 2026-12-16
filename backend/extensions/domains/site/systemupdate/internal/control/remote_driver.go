package control

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	secretport "github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/config"
)

const (
	webhookTimestampHeader = "X-DokiDoki-Timestamp"
	webhookSignatureHeader = "X-DokiDoki-Signature"
	maxWebhookSkew         = 5 * time.Minute
	maxProbeResponseBytes  = 64 << 10
)

type remoteDispatchResource struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	URLs    []string `json:"urls"`
	Digest  string   `json:"digest"`
	Size    int64    `json:"size"`
	Format  string   `json:"format"`
}

type remoteDispatchPayload struct {
	OperationID     string                  `json:"operationId"`
	TargetID        string                  `json:"targetId"`
	Component       string                  `json:"component"`
	Action          string                  `json:"action"`
	FromVersion     string                  `json:"fromVersion"`
	TargetVersion   string                  `json:"targetVersion"`
	FeedbackPath    string                  `json:"feedbackPath"`
	Resource        *remoteDispatchResource `json:"resource,omitempty"`
	RequestedAtUnix int64                   `json:"requestedAtUnix"`
}

type notifyWebhookPayload struct {
	Event         string    `json:"event"`
	OperationID   string    `json:"operationId"`
	Action        string    `json:"action"`
	Channel       string    `json:"channel,omitempty"`
	FromVersion   string    `json:"fromVersion"`
	TargetVersion string    `json:"targetVersion"`
	Status        string    `json:"status"`
	FailureReason string    `json:"failureReason,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
}

type remoteWaitState struct {
	targetID       string
	lastSeq        uint64
	leaseExpiresAt time.Time
	done           bool
	succeeded      bool
	observedVer    string
	failureCode    string
	wakeCh         chan struct{}
}

// ComputeWebhookHMAC computes "sha256=<lower-hex>" over "<timestamp>.<body>".
func ComputeWebhookHMAC(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookHMAC validates timestamp freshness and constant-time HMAC-SHA256 equality.
func VerifyWebhookHMAC(secret, timestampHeader, signatureHeader string, body []byte, now time.Time) bool {
	if strings.TrimSpace(secret) == "" || strings.TrimSpace(timestampHeader) == "" || strings.TrimSpace(signatureHeader) == "" {
		return false
	}
	unixSec, err := strconv.ParseInt(strings.TrimSpace(timestampHeader), 10, 64)
	if err != nil {
		return false
	}
	ts := time.Unix(unixSec, 0).UTC()
	diff := now.Sub(ts)
	if diff < 0 {
		diff = -diff
	}
	if diff > maxWebhookSkew {
		return false
	}
	expected := ComputeWebhookHMAC(secret, strings.TrimSpace(timestampHeader), body)
	sig := strings.TrimSpace(signatureHeader)
	return hmac.Equal([]byte(expected), []byte(sig))
}

func (s *Service) resolveTargetHMACSecret(ctx context.Context, remote *RemoteWebhookConfig) (string, bool) {
	if remote == nil {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(remote.AuthMode)) {
	case "", "none":
		return "", true
	case "hmac_secret":
		if strings.TrimSpace(remote.HMACSecret) == "" {
			return "", false
		}
		return strings.TrimSpace(remote.HMACSecret), true
	case "secret_ref":
		if s.Secrets == nil || !s.Secrets.Configured() || strings.TrimSpace(remote.SecretResource) == "" {
			return "", false
		}
		txt, err := s.Secrets.ReadResource(ctx, secretport.Resource(strings.TrimSpace(remote.SecretResource)))
		if err != nil || txt.State != secretport.Present {
			return "", false
		}
		tok, err := extractSecretStringField(txt.Value)
		if err != nil {
			return "", false
		}
		return tok, true
	default:
		return "", false
	}
}

func extractSecretStringField(raw string) (string, error) {
	var obj struct {
		Token  string `json:"token"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return "", errors.New("invalid secret JSON")
	}
	if s := strings.TrimSpace(obj.Secret); s != "" {
		return s, nil
	}
	if t := strings.TrimSpace(obj.Token); t != "" {
		return t, nil
	}
	return "", errors.New("missing token or secret field in secret resource")
}

func (s *Service) dispatchRemoteWebhook(ctx context.Context, cfg config.Settings, webhookURL string, remote *RemoteWebhookConfig, payload remoteDispatchPayload) error {
	if s.OutboundPost == nil {
		return errors.New("safe outbound HTTP client unavailable")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	headers := map[string]string{
		"Content-Type": "application/json; charset=utf-8",
		"User-Agent":   "DokiDoki-SystemUpdate/2.0",
	}
	if secret, ok := s.resolveTargetHMACSecret(ctx, remote); ok && secret != "" {
		ts := strconv.FormatInt(s.now().Unix(), 10)
		headers[webhookTimestampHeader] = ts
		headers[webhookSignatureHeader] = ComputeWebhookHMAC(secret, ts, raw)
	} else if !ok {
		return errors.New("remote webhook credentials unavailable")
	}

	statusCode, err := s.OutboundPost(ctx, webhookURL, headers, raw, time.Duration(cfg.WebhookTimeoutSeconds)*time.Second)
	if err != nil {
		return err
	}
	if statusCode < 200 || statusCode >= 300 {
		return errors.New("remote webhook returned non-2xx status")
	}
	return nil
}

func (s *Service) awaitRemoteConvergence(
	ctx context.Context,
	cfg config.Settings,
	opID string,
	target TargetRecord,
	targetVersion string,
	wait *remoteWaitState,
	onPollProgress func(observedVersion, streak string),
) (observedVersion string, reasonCode string, ok bool) {
	overallDeadline := s.now().Add(time.Duration(cfg.ConvergenceTimeoutSeconds) * time.Second)
	pollInterval := time.Duration(cfg.ConvergencePollIntervalSeconds) * time.Second
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	hasPullProbe := target.Remote != nil && (strings.TrimSpace(target.Remote.VersionProbeURL) != "" || strings.TrimSpace(target.Remote.StatusProbeURL) != "")
	readyHits := 0

	for {
		now := s.now()
		done, succeeded, obsVer, failCode, leaseExp := s.inspectRemoteWaiter(wait)
		if done {
			return obsVer, failCode, succeeded
		}
		if s.isOperationCancelRequested(ctx, opID) {
			return "", "cancelled_by_admin", false
		}
		if now.After(leaseExp) {
			return obsVer, "remote_lease_expired", false
		}
		if hasPullProbe && now.After(overallDeadline) && wait.lastSeq == 0 {
			return obsVer, "remote_convergence_timeout", false
		}

		if hasPullProbe {
			probedVer, probeOK := s.pollRemoteTarget(ctx, cfg, target.Remote, targetVersion)
			if probeOK {
				readyHits++
				onPollProgress(probedVer, strconv.Itoa(readyHits)+"/2")
				if readyHits >= 2 {
					return probedVer, "", true
				}
			} else {
				readyHits = 0
				if probedVer != "" {
					onPollProgress(probedVer, "0/2")
				}
			}
		}

		select {
		case <-ctx.Done():
			return "", "context_cancelled", false
		case <-wait.wakeCh:
		case <-ticker.C:
		}
	}
}

func (s *Service) pollRemoteTarget(ctx context.Context, cfg config.Settings, remote *RemoteWebhookConfig, wantVersion string) (observed string, matched bool) {
	if s.OutboundGet == nil || remote == nil {
		return "", false
	}
	timeout := min(time.Duration(cfg.WebhookTimeoutSeconds)*time.Second, 10*time.Second)
	if statusURL := strings.TrimSpace(remote.StatusProbeURL); statusURL != "" {
		statusCode, _, err := s.OutboundGet(ctx, statusURL, 4096, timeout)
		if err != nil || statusCode < 200 || statusCode >= 300 {
			return "", false
		}
	}

	verURL := strings.TrimSpace(remote.VersionProbeURL)
	if verURL == "" {
		return wantVersion, strings.TrimSpace(remote.StatusProbeURL) != ""
	}
	statusCode, raw, err := s.OutboundGet(ctx, verURL, maxProbeResponseBytes, timeout)
	if err != nil || statusCode < 200 || statusCode >= 300 {
		return "", false
	}

	extracted := extractProbedVersion(raw, remote.VersionJSONPath)
	if extracted == "" {
		return "", false
	}
	gotSV, errGot := release.ParseSemVer(extracted)
	wantSV, errWant := release.ParseSemVer(wantVersion)
	if errGot != nil || errWant != nil {
		return extracted, strings.TrimPrefix(extracted, "v") == strings.TrimPrefix(wantVersion, "v")
	}
	return gotSV.CoreString(), release.CompareSemVer(gotSV, wantSV) == 0
}

func extractProbedVersion(raw []byte, jsonPath string) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "{") {
		if sv, err := release.ParseSemVer(trimmed); err == nil {
			return sv.CoreString()
		}
		return ""
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return ""
	}
	paths := []string{"version", "data.version", "build.version"}
	if custom := strings.TrimSpace(jsonPath); custom != "" {
		paths = []string{custom}
	}
	for _, p := range paths {
		if val := lookupDotPath(root, p); val != "" {
			return strings.TrimPrefix(strings.TrimSpace(val), "v")
		}
	}
	return ""
}

func lookupDotPath(m map[string]any, dotPath string) string {
	cur := any(m)
	for seg := range strings.SplitSeq(dotPath, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		next, exists := obj[seg]
		if !exists {
			return ""
		}
		cur = next
	}
	str, _ := cur.(string)
	return str
}

func (s *Service) ensureRemoteWaiter(opID, targetID string, leaseExp time.Time) *remoteWaitState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.remoteWaiters == nil {
		s.remoteWaiters = make(map[string]*remoteWaitState)
	}
	key := opID + ":" + targetID
	if existing, ok := s.remoteWaiters[key]; ok {
		if existing.leaseExpiresAt.IsZero() && !leaseExp.IsZero() {
			existing.leaseExpiresAt = leaseExp
		}
		return existing
	}
	w := &remoteWaitState{
		targetID:       targetID,
		leaseExpiresAt: leaseExp,
		wakeCh:         make(chan struct{}, 1),
	}
	s.remoteWaiters[key] = w
	return w
}

func (s *Service) unregisterRemoteWaiter(opID, targetID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.remoteWaiters != nil {
		delete(s.remoteWaiters, opID+":"+targetID)
	}
}

func (s *Service) inspectRemoteWaiter(w *remoteWaitState) (done, succeeded bool, observedVer, failureCode string, leaseExp time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return w.done, w.succeeded, w.observedVer, w.failureCode, w.leaseExpiresAt
}

// ReceiveRemoteFeedback authenticates an inbound HMAC-signed phase receipt from a remote_webhook agent,
// enforces monotonic sequence idempotency, renews phase lease deadlines, and streams live progress.
func (s *Service) ReceiveRemoteFeedback(ctx context.Context, operationID, timestampHeader, signatureHeader string, rawBody []byte, in RemoteFeedbackInput) Result[release.PhaseReceipt] {
	if s.Store == nil {
		return Result[release.PhaseReceipt]{Outcome: OutcomeServiceUnavailable}
	}
	opID := strings.TrimSpace(operationID)
	targetID := strings.TrimSpace(in.TargetID)
	if opID == "" || !release.ValidComponentIdentifier(targetID) || !release.ValidExecutionPhase(in.Phase) || !release.ValidPhaseStatus(in.Status) || in.Seq == 0 {
		return Result[release.PhaseReceipt]{Outcome: OutcomeInvalidFeedback}
	}
	if in.Percent < 0 || in.Percent > 100 || len(in.Summary) > 512 || len(in.ReasonCode) > 128 {
		return Result[release.PhaseReceipt]{Outcome: OutcomeInvalidFeedback}
	}

	op, exists, err := s.Store.GetOperation(ctx, opID)
	if err != nil {
		return Result[release.PhaseReceipt]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !exists {
		return Result[release.PhaseReceipt]{Outcome: OutcomeOperationNotFound}
	}

	target, foundTarget, err := s.findEffectiveTargetByID(ctx, targetID)
	if err != nil {
		return Result[release.PhaseReceipt]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !foundTarget || target.Driver != release.DriverRemoteWebhook || target.Remote == nil {
		return Result[release.PhaseReceipt]{Outcome: OutcomeTargetNotFound}
	}

	secret, ok := s.resolveTargetHMACSecret(ctx, target.Remote)
	if !ok || secret == "" || !VerifyWebhookHMAC(secret, timestampHeader, signatureHeader, rawBody, s.now()) {
		return Result[release.PhaseReceipt]{Outcome: OutcomeUnauthorizedCallback}
	}

	cfg := s.loadSettings(ctx)
	leaseSec := in.LeaseSeconds
	if leaseSec <= 0 {
		leaseSec = cfg.DefaultPhaseLeaseSeconds
	} else if leaseSec > config.MaxPhaseLeaseSeconds {
		leaseSec = config.MaxPhaseLeaseSeconds
	}

	now := s.now()
	leaseExp := now.Add(time.Duration(leaseSec) * time.Second)
	w := s.ensureRemoteWaiter(opID, targetID, leaseExp)
	s.mu.Lock()
	if in.Seq <= w.lastSeq {
		s.mu.Unlock()
		return Result[release.PhaseReceipt]{
			Outcome: OutcomeOK,
			Value: release.PhaseReceipt{
				OperationID: opID,
				TargetID:    targetID,
				Component:   target.Component,
				Driver:      release.DriverRemoteWebhook,
				Seq:         in.Seq,
				Phase:       in.Phase,
				Status:      in.Status,
				Timestamp:   now,
			},
		}
	}
	w.lastSeq = in.Seq
	w.leaseExpiresAt = leaseExp
	if in.ObservedVersion != "" {
		w.observedVer = strings.TrimSpace(in.ObservedVersion)
	}
	if in.Status == release.PhaseStatusFailed {
		w.done = true
		w.succeeded = false
		if in.ReasonCode != "" {
			w.failureCode = in.ReasonCode
		} else {
			w.failureCode = "remote_reported_failure"
		}
	} else if (in.Phase == release.ExecPhasePostSwitch || in.Phase == release.ExecPhaseVerifyingRollback) && in.Status == release.PhaseStatusSucceeded {
		w.done = true
		w.succeeded = true
	}
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
	s.mu.Unlock()
	rc := s.appendOperationReceipt(ctx, &op, release.PhaseReceipt{
		OperationID:      opID,
		TargetID:         targetID,
		Component:        target.Component,
		Driver:           release.DriverRemoteWebhook,
		Phase:            in.Phase,
		Status:           in.Status,
		Percent:          in.Percent,
		DownloadedBytes:  in.DownloadedBytes,
		TotalBytes:       in.TotalBytes,
		SpeedBytesPerSec: in.SpeedBytesPerSec,
		StepCurrent:      in.StepCurrent,
		StepTotal:        in.StepTotal,
		ObservedVersion:  strings.TrimSpace(in.ObservedVersion),
		ReasonCode:       strings.TrimSpace(in.ReasonCode),
		Summary:          strings.TrimSpace(in.Summary),
		LeaseSeconds:     leaseSec,
		Timestamp:        now,
	}, &leaseExp)

	return Result[release.PhaseReceipt]{Outcome: OutcomeOK, Value: rc}
}

func (s *Service) emitNotifyWebhook(ctx context.Context, cfg config.Settings, event string, op OperationRecord) {
	if s.OutboundPost == nil || !cfg.NotifyEnabledFor(event) {
		return
	}
	payload := notifyWebhookPayload{
		Event:         event,
		OperationID:   op.OperationID,
		Action:        op.Action,
		Channel:       op.Channel,
		FromVersion:   op.FromVersion,
		TargetVersion: op.TargetVersion,
		Status:        op.Status,
		FailureReason: op.FailureReason,
		Timestamp:     s.now(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	headers := map[string]string{
		"Content-Type": "application/json; charset=utf-8",
		"User-Agent":   "DokiDoki-SystemUpdate/2.0",
	}
	_, _ = s.OutboundPost(ctx, cfg.NotifyWebhookURL, headers, raw, time.Duration(cfg.WebhookTimeoutSeconds)*time.Second)
}

// Package antifraud implements anomalous view-spike detection, bot-farm cluster detection,
// and idempotent counter-rollback orchestration over risk telemetry signals.
package antifraud

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/signal"
)

const (
	entropyBucketCount      = 9
	maxBotEntropyNormalized = 0.45
	maxBotBurstSpanMillis   = 10 * 60 * 1000
	maxBotMedianDeltaMillis = 5 * 1000
	maxBotCadenceCV         = 0.35
)

type targetKey struct {
	targetKind string
	targetID   string
}

type clusterKey struct {
	targetKind    string
	targetID      string
	peerPrefix    string
	uaFingerprint string
}

// AnalyzeWindow inspects telemetry events covering [baselineStart, windowEnd] and returns
// detected fake_views, fake_likes, and fake_follows incidents for the active [windowStart, windowEnd] window.
func AnalyzeWindow(events []api.TelemetryEvent, cfg config.Settings, windowStart, windowEnd int64) []api.Incident {
	if len(events) == 0 || windowEnd <= windowStart {
		return nil
	}
	windowMillis := windowEnd - windowStart
	windowBucket := windowEnd / windowMillis

	var out []api.Incident
	out = append(out, detectViewSpikes(events, cfg, windowStart, windowEnd, windowBucket)...)
	out = append(out, detectBotClusters(events, api.EventKindLike, api.IncidentKindFakeLikes, cfg, windowStart, windowEnd, windowBucket)...)
	out = append(out, detectBotClusters(events, api.EventKindFollow, api.IncidentKindFakeFollows, cfg, windowStart, windowEnd, windowBucket)...)

	slices.SortFunc(out, func(a, b api.Incident) int {
		if a.Confidence != b.Confidence {
			if a.Confidence > b.Confidence {
				return -1
			}
			return 1
		}
		return strings.Compare(a.DedupeKey, b.DedupeKey)
	})
	return out
}

func detectViewSpikes(events []api.TelemetryEvent, cfg config.Settings, windowStart, windowEnd, windowBucket int64) []api.Incident {
	windowMillis := windowEnd - windowStart
	baselineStart := windowStart - 3*windowMillis

	currentByTarget := make(map[targetKey][]api.TelemetryEvent)
	priorCountByTarget := make(map[targetKey]int)
	earliestPriorByTarget := make(map[targetKey]int64)

	for _, ev := range events {
		if ev.Kind != api.EventKindView || strings.TrimSpace(ev.TargetID) == "" {
			continue
		}
		tk := targetKey{
			targetKind: normalizeTargetKind(ev.TargetKind, "video"),
			targetID:   strings.TrimSpace(ev.TargetID),
		}
		switch {
		case ev.OccurredAt >= windowStart && ev.OccurredAt <= windowEnd:
			currentByTarget[tk] = append(currentByTarget[tk], ev)
		case ev.OccurredAt >= baselineStart && ev.OccurredAt < windowStart:
			priorCountByTarget[tk]++
			if prev, ok := earliestPriorByTarget[tk]; !ok || ev.OccurredAt < prev {
				earliestPriorByTarget[tk] = ev.OccurredAt
			}
		}
	}

	keys := slices.SortedFunc(maps.Keys(currentByTarget), compareTargetKey)
	var findings []api.Incident

	for _, tk := range keys {
		cur := currentByTarget[tk]
		total := len(cur)
		if total < cfg.MinSpikeEvents {
			continue
		}

		peerCounts := make(map[string]int)
		prefixCounts := make(map[string]int)
		uaCounts := make(map[string]int)
		for _, ev := range cur {
			peer := signal.NormalizeRemotePeer(ev.RemotePeer)
			if peer == "" {
				peer = "unknown"
			}
			peerCounts[peer]++
			prefix := strings.TrimSpace(ev.PeerPrefix)
			if prefix == "" {
				prefix = signal.PeerPrefix(peer)
			}
			if prefix != "" {
				prefixCounts[prefix]++
			}
			ua := strings.TrimSpace(ev.UAFingerprint)
			if ua == "" {
				ua = signal.UAFingerprint(ev.UserAgent)
			}
			uaCounts[ua]++
		}

		uniquePeers := len(peerCounts)
		topPrefixCount := maxMapValue(prefixCounts)
		topUACount := maxMapValue(uaCounts)

		peerConcentration := 1.0 - (float64(uniquePeers) / float64(total))
		if peerConcentration < 0 {
			peerConcentration = 0
		}
		prefixConcentration := float64(topPrefixCount) / float64(total)
		uaDominance := float64(topUACount) / float64(total)

		priorCount := priorCountByTarget[tk]
		var baseline float64
		var surgeRatio float64
		if priorCount > 0 {
			slots := int((windowStart - earliestPriorByTarget[tk] + windowMillis - 1) / windowMillis)
			if slots < 1 {
				slots = 1
			}
			if slots > 3 {
				slots = 3
			}
			baseline = math.Max(1.0, float64(priorCount)/float64(slots))
			surgeRatio = float64(total) / baseline
		}

		historicalSurge := priorCount > 0 && surgeRatio >= cfg.ViewSpikeMultiplier &&
			(peerConcentration >= 0.35 || prefixConcentration >= 0.45 || surgeRatio >= cfg.ViewSpikeMultiplier*2.0)
		concentratedFlood := peerConcentration >= 0.65 || (prefixConcentration >= 0.70 && uaDominance >= 0.60)
		if !historicalSurge && !concentratedFlood {
			continue
		}

		var spikeScore float64
		if historicalSurge {
			extra := math.Min(1.0, (surgeRatio/cfg.ViewSpikeMultiplier-1.0)/3.0)
			spikeScore = 0.55 + 0.40*extra
		}
		var concScore float64
		if concentratedFlood || peerConcentration >= 0.35 || prefixConcentration >= 0.45 {
			concScore = 0.50*peerConcentration + 0.35*prefixConcentration + 0.15*uaDominance
		}
		confidence := math.Max(spikeScore, concScore)
		if historicalSurge && concentratedFlood {
			confidence += 0.10
		}
		confidence = clampConfidence(confidence)

		excessOverPeers := int64(total - uniquePeers)
		var excessOverBaseline int64
		if priorCount > 0 && surgeRatio >= cfg.ViewSpikeMultiplier {
			excessOverBaseline = int64(total) - int64(math.Round(baseline))
		}
		estimatedFake := max(excessOverPeers, excessOverBaseline)
		if estimatedFake < 1 {
			estimatedFake = 1
		}
		if estimatedFake > int64(total) {
			estimatedFake = int64(total)
		}

		suspectAccountsSet := make(map[string]struct{})
		suspectPrefixesSet := make(map[string]struct{})
		for _, ev := range cur {
			peer := signal.NormalizeRemotePeer(ev.RemotePeer)
			prefix := strings.TrimSpace(ev.PeerPrefix)
			if prefix == "" {
				prefix = signal.PeerPrefix(peer)
			}
			highPeer := peer != "" && peerCounts[peer] >= 3
			highPrefix := prefix != "" && float64(prefixCounts[prefix])/float64(total) >= 0.25
			if highPrefix {
				suspectPrefixesSet[prefix] = struct{}{}
			}
			if (highPeer || highPrefix) && strings.TrimSpace(ev.ActorAccountID) != "" {
				suspectAccountsSet[strings.TrimSpace(ev.ActorAccountID)] = struct{}{}
			}
		}

		findings = append(findings, api.Incident{
			DedupeKey:           fmt.Sprintf("%s:%s:%s:%d", api.IncidentKindFakeViews, tk.targetKind, tk.targetID, windowBucket),
			Kind:                api.IncidentKindFakeViews,
			TargetKind:          tk.targetKind,
			TargetID:            tk.targetID,
			EstimatedFakeDelta:  estimatedFake,
			SuspectAccountIDs:   slices.Sorted(maps.Keys(suspectAccountsSet)),
			SuspectPeerPrefixes: slices.Sorted(maps.Keys(suspectPrefixesSet)),
			Confidence:          confidence,
			Reason: fmt.Sprintf(
				"views=%d,uniquePeers=%d,surgeRatio=%.2f,peerConc=%.2f,prefixConc=%.2f",
				total, uniquePeers, surgeRatio, peerConcentration, prefixConcentration,
			),
			Status:      api.IncidentStatusDetected,
			WindowStart: windowStart,
			WindowEnd:   windowEnd,
			DetectedAt:  windowEnd,
			UpdatedAt:   windowEnd,
		})
	}
	return findings
}

func detectBotClusters(
	events []api.TelemetryEvent,
	eventKind string,
	incidentKind string,
	cfg config.Settings,
	windowStart, windowEnd, windowBucket int64,
) []api.Incident {
	defaultTargetKind := "video"
	if eventKind == api.EventKindFollow {
		defaultTargetKind = "creator"
	}

	clusters := make(map[clusterKey][]api.TelemetryEvent)
	for _, ev := range events {
		if ev.Kind != eventKind || ev.OccurredAt < windowStart || ev.OccurredAt > windowEnd {
			continue
		}
		targetID := strings.TrimSpace(ev.TargetID)
		if targetID == "" {
			continue
		}
		prefix := strings.TrimSpace(ev.PeerPrefix)
		if prefix == "" {
			prefix = signal.PeerPrefix(ev.RemotePeer)
		}
		if prefix == "" {
			continue
		}
		uaFP := strings.TrimSpace(ev.UAFingerprint)
		if uaFP == "" {
			uaFP = signal.UAFingerprint(ev.UserAgent)
		}
		ck := clusterKey{
			targetKind:    normalizeTargetKind(ev.TargetKind, defaultTargetKind),
			targetID:      targetID,
			peerPrefix:    prefix,
			uaFingerprint: uaFP,
		}
		clusters[ck] = append(clusters[ck], ev)
	}

	type mergedIncident struct {
		delta      int64
		accounts   map[string]struct{}
		prefixes   map[string]struct{}
		confidence float64
		reasons    []string
	}
	mergedByTarget := make(map[targetKey]*mergedIncident)

	clusterKeys := slices.SortedFunc(maps.Keys(clusters), compareClusterKey)
	for _, ck := range clusterKeys {
		evs := clusters[ck]
		if len(evs) < cfg.MinBotClusterSize {
			continue
		}

		timestamps := make([]int64, len(evs))
		acctSet := make(map[string]struct{})
		for i, ev := range evs {
			timestamps[i] = ev.OccurredAt
			if acct := strings.TrimSpace(ev.ActorAccountID); acct != "" {
				acctSet[acct] = struct{}{}
			}
		}
		slices.Sort(timestamps)

		entropyNorm, cv, medianDelta, spanMillis := computeInterArrivalStats(timestamps)
		isLowEntropy := entropyNorm <= maxBotEntropyNormalized
		isCoordinatedBurst := spanMillis <= maxBotBurstSpanMillis ||
			medianDelta <= maxBotMedianDeltaMillis ||
			(cv >= 0 && cv <= maxBotCadenceCV)
		if !isLowEntropy || !isCoordinatedBurst {
			continue
		}

		sizeFactor := math.Min(1.0, float64(len(evs))/float64(cfg.MinBotClusterSize*2))
		entropyFactor := 1.0 - entropyNorm
		burstFactor := 0.50
		switch {
		case spanMillis <= 60*1000:
			burstFactor = 1.0
		case spanMillis <= 5*60*1000:
			burstFactor = 0.85
		case spanMillis <= maxBotBurstSpanMillis:
			burstFactor = 0.70
		}
		confidence := clampConfidence(0.45 + 0.25*entropyFactor + 0.15*sizeFactor + 0.15*burstFactor)

		tk := targetKey{targetKind: ck.targetKind, targetID: ck.targetID}
		agg := mergedByTarget[tk]
		if agg == nil {
			agg = &mergedIncident{
				accounts: make(map[string]struct{}),
				prefixes: make(map[string]struct{}),
			}
			mergedByTarget[tk] = agg
		}
		agg.delta += int64(len(evs))
		agg.prefixes[ck.peerPrefix] = struct{}{}
		for acct := range acctSet {
			agg.accounts[acct] = struct{}{}
		}
		if confidence > agg.confidence {
			agg.confidence = confidence
		}
		agg.reasons = append(agg.reasons, fmt.Sprintf(
			"cluster=%d,prefix=%s,entropy=%.2f,spanMs=%d",
			len(evs), ck.peerPrefix, entropyNorm, spanMillis,
		))
	}

	targetKeys := slices.SortedFunc(maps.Keys(mergedByTarget), compareTargetKey)
	findings := make([]api.Incident, 0, len(targetKeys))
	for _, tk := range targetKeys {
		agg := mergedByTarget[tk]
		findings = append(findings, api.Incident{
			DedupeKey:           fmt.Sprintf("%s:%s:%s:%d", incidentKind, tk.targetKind, tk.targetID, windowBucket),
			Kind:                incidentKind,
			TargetKind:          tk.targetKind,
			TargetID:            tk.targetID,
			EstimatedFakeDelta:  agg.delta,
			SuspectAccountIDs:   slices.Sorted(maps.Keys(agg.accounts)),
			SuspectPeerPrefixes: slices.Sorted(maps.Keys(agg.prefixes)),
			Confidence:          agg.confidence,
			Reason:              strings.Join(agg.reasons, "; "),
			Status:              api.IncidentStatusDetected,
			WindowStart:         windowStart,
			WindowEnd:           windowEnd,
			DetectedAt:          windowEnd,
			UpdatedAt:           windowEnd,
		})
	}
	return findings
}

// computeInterArrivalStats computes normalized Shannon entropy across 9 logarithmic
// inter-arrival bins, coefficient of variation, median delta (ms), and total burst span (ms).
func computeInterArrivalStats(sortedMillis []int64) (entropyNorm float64, cv float64, medianDelta int64, spanMillis int64) {
	if len(sortedMillis) < 2 {
		return 0, 0, 0, 0
	}
	spanMillis = sortedMillis[len(sortedMillis)-1] - sortedMillis[0]
	deltas := make([]int64, len(sortedMillis)-1)
	var counts [entropyBucketCount]int
	var sum float64
	for i := range deltas {
		d := sortedMillis[i+1] - sortedMillis[i]
		if d < 0 {
			d = 0
		}
		deltas[i] = d
		sum += float64(d)
		counts[interArrivalBucket(d)]++
	}

	m := float64(len(deltas))
	var entropy float64
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / m
		entropy -= p * math.Log2(p)
	}
	entropyNorm = entropy / math.Log2(float64(entropyBucketCount))
	if entropyNorm < 0 {
		entropyNorm = 0
	}
	if entropyNorm > 1 {
		entropyNorm = 1
	}

	mean := sum / m
	if mean == 0 {
		cv = 0
	} else {
		var sqDiff float64
		for _, d := range deltas {
			diff := float64(d) - mean
			sqDiff += diff * diff
		}
		cv = math.Sqrt(sqDiff/m) / mean
	}

	slices.Sort(deltas)
	medianDelta = deltas[len(deltas)/2]
	return entropyNorm, cv, medianDelta, spanMillis
}

func interArrivalBucket(deltaMs int64) int {
	switch {
	case deltaMs < 100:
		return 0
	case deltaMs < 500:
		return 1
	case deltaMs < 1000:
		return 2
	case deltaMs < 2000:
		return 3
	case deltaMs < 5000:
		return 4
	case deltaMs < 15000:
		return 5
	case deltaMs < 60000:
		return 6
	case deltaMs < 300000:
		return 7
	default:
		return 8
	}
}

func normalizeTargetKind(raw, fallback string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return fallback
	}
	return s
}

func maxMapValue(m map[string]int) int {
	best := 0
	for _, v := range m {
		if v > best {
			best = v
		}
	}
	return best
}

func clampConfidence(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 0.99 {
		return 0.99
	}
	return math.Round(v*1000) / 1000
}

func compareTargetKey(a, b targetKey) int {
	if c := strings.Compare(a.targetKind, b.targetKind); c != 0 {
		return c
	}
	return strings.Compare(a.targetID, b.targetID)
}

func compareClusterKey(a, b clusterKey) int {
	if c := strings.Compare(a.targetKind, b.targetKind); c != 0 {
		return c
	}
	if c := strings.Compare(a.targetID, b.targetID); c != 0 {
		return c
	}
	if c := strings.Compare(a.peerPrefix, b.peerPrefix); c != 0 {
		return c
	}
	return strings.Compare(a.uaFingerprint, b.uaFingerprint)
}

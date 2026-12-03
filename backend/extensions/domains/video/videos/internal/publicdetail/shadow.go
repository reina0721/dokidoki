package publicdetail

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"time"

	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type shadowCheck struct {
	id     int64
	found  bool
	digest [32]byte
	trace  operation.Info
}

// Conservative accounting before marshaling keeps unusual or very large legacy
// rows off the sampled path. The digest owns no request map or response bytes.
func publicDigest(row map[string]any) ([32]byte, bool) {
	var empty [32]byte
	budget := maxItem
	var fits func(any, int) bool
	fits = func(v any, depth int) bool {
		budget -= 32
		if budget < 0 || depth > 64 {
			return false
		}
		switch x := v.(type) {
		case map[string]any:
			for key, value := range x {
				budget -= len(key) * 6
				if !fits(value, depth+1) {
					return false
				}
			}
		case []any:
			for _, value := range x {
				if !fits(value, depth+1) {
					return false
				}
			}
		case string:
			budget -= len(x) * 6
		case json.RawMessage:
			budget -= len(x)
		case bool, int, int32, int64, float64, nil, time.Time:
		default:
			return false
		}
		return budget >= 0
	}
	if !fits(row, 0) {
		return empty, false
	}
	raw, err := json.Marshal(row)
	if err != nil || len(raw) > maxItem {
		return empty, false
	}
	return sha256.Sum256(raw), true
}

func (r *Reader) enqueueShadow(ctx context.Context, id int64, row map[string]any, found bool) {
	begin := time.Now()
	select {
	case r.shadowSlots <- struct{}{}:
	default:
		r.observe(ctx, "shadow_dropped", begin)
		return
	}
	hash, ok := publicDigest(row)
	if !ok {
		<-r.shadowSlots
		r.observe(ctx, "shadow_dropped", begin)
		return
	}
	info, _ := operation.From(ctx)
	sample := shadowCheck{id: id, found: found, digest: hash, trace: operation.Info{CorrelationID: info.CorrelationID, TraceLink: info.TraceLink}}
	select {
	case <-r.stop:
		<-r.shadowSlots
	case r.shadows <- sample:
	}
}

func (r *Reader) shadowWorker(runtime context.Context) error {
	for {
		select {
		case <-runtime.Done():
			return nil
		case <-r.stop:
			return nil
		case item := <-r.shadows:
			begin := time.Now()
			info, _ := operation.From(runtime)
			if item.trace.CorrelationID != "" {
				info.CorrelationID = item.trace.CorrelationID
			}
			info.TraceLink = item.trace.TraceLink
			ctx := operation.With(runtime, info)
			row, found, err := r.versioned(ctx, item.id)
			digest, ok := publicDigest(row)
			outcome := "shadow_equal"
			if err != nil || !ok || found != item.found || digest != item.digest {
				outcome = "shadow_different"
			}
			r.observe(ctx, outcome, begin)
			<-r.shadowSlots
		}
	}
}

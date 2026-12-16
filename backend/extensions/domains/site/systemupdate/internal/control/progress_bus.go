package control

import (
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

const (
	maxBufferedEventsPerOperation = 256
	subscriberChannelCapacity     = 64
)

type operationChannelState struct {
	events      []OperationStreamEvent
	subscribers map[uint64]chan OperationStreamEvent
	closed      bool
}

// progressBus coordinates live SSE subscriptions, bounded Last-Event-ID replay,
// and immediate stream closure during daemon handover or host quiescence.
type progressBus struct {
	mu         sync.Mutex
	nextSubID  uint64
	shutdownCh chan struct{}
	stopping   bool
	ops        map[string]*operationChannelState
}

func newProgressBus() *progressBus {
	return &progressBus{
		shutdownCh: make(chan struct{}),
		ops:        make(map[string]*operationChannelState),
	}
}

func (b *progressBus) publishReceipt(op OperationRecord, receipt release.PhaseReceipt) {
	b.publish(OperationStreamEvent{
		Seq:       receipt.Seq,
		Type:      StreamEventPhaseReceipt,
		Operation: op,
		Receipt:   &receipt,
	}, false)
}

func (b *progressBus) publishHandover(op OperationRecord, receipt *release.PhaseReceipt) {
	b.publish(OperationStreamEvent{
		Seq:       op.LastReceiptSeq,
		Type:      StreamEventHandoverRestarting,
		Operation: op,
		Receipt:   receipt,
	}, true)
}

func (b *progressBus) publishCompleted(op OperationRecord) {
	b.publish(OperationStreamEvent{
		Seq:       op.LastReceiptSeq,
		Type:      StreamEventCompleted,
		Operation: op,
	}, true)
}

func (b *progressBus) publish(ev OperationStreamEvent, closeSubscribers bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopping {
		return
	}
	st, ok := b.ops[ev.Operation.OperationID]
	if !ok {
		if len(b.ops) >= 64 {
			for k, existing := range b.ops {
				if len(existing.subscribers) == 0 {
					delete(b.ops, k)
					break
				}
			}
		}
		st = &operationChannelState{
			subscribers: make(map[uint64]chan OperationStreamEvent),
		}
		b.ops[ev.Operation.OperationID] = st
	}
	st.events = append(st.events, ev)
	if len(st.events) > maxBufferedEventsPerOperation {
		st.events = st.events[len(st.events)-maxBufferedEventsPerOperation:]
	}
	for id, ch := range st.subscribers {
		select {
		case ch <- ev:
		default:
			// Drop oldest unread event when a slow SSE client falls behind so producers never block.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- ev:
			default:
			}
		}
		if closeSubscribers {
			close(ch)
			delete(st.subscribers, id)
		}
	}
	if closeSubscribers {
		st.closed = true
	}
}

// subscribe registers an SSE listener for operationID, replaying buffered events strictly after afterSeq.
// If the operation is already terminal or entering handover, closedImmediately is true after delivering buffered frames.
func (b *progressBus) subscribe(op OperationRecord, afterSeq uint64) (replay []OperationStreamEvent, ch <-chan OperationStreamEvent, shutdown <-chan struct{}, unsubscribe func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	st := b.ops[op.OperationID]
	if st != nil {
		for _, ev := range st.events {
			if ev.Seq > afterSeq {
				replay = append(replay, ev)
			}
		}
	} else if len(op.Receipts) > 0 {
		for i := range op.Receipts {
			rc := op.Receipts[i]
			if rc.Seq > afterSeq {
				rcCopy := rc
				replay = append(replay, OperationStreamEvent{
					Seq:       rcCopy.Seq,
					Type:      StreamEventPhaseReceipt,
					Operation: op,
					Receipt:   &rcCopy,
				})
			}
		}
	}

	subCh := make(chan OperationStreamEvent, subscriberChannelCapacity)
	if b.stopping || isTerminalOrHandoverStatus(op.Status) || (st != nil && st.closed) {
		close(subCh)
		return replay, subCh, b.shutdownCh, func() {}
	}

	if st == nil {
		st = &operationChannelState{
			subscribers: make(map[uint64]chan OperationStreamEvent),
		}
		b.ops[op.OperationID] = st
	}
	b.nextSubID++
	subID := b.nextSubID
	st.subscribers[subID] = subCh

	unsub := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if cur, exists := b.ops[op.OperationID]; exists {
			if existingCh, ok := cur.subscribers[subID]; ok {
				delete(cur.subscribers, subID)
				close(existingCh)
			}
		}
	}
	return replay, subCh, b.shutdownCh, unsub
}

func (b *progressBus) closeAllForShutdown() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopping {
		return
	}
	b.stopping = true
	close(b.shutdownCh)
	for _, st := range b.ops {
		for id, ch := range st.subscribers {
			close(ch)
			delete(st.subscribers, id)
		}
		st.closed = true
	}
}

func isTerminalOrHandoverStatus(status string) bool {
	switch status {
	case "succeeded", "rolled_back", "failed", "manual_intervention_required", "cancelled", "handover_restarting":
		return true
	default:
		return false
	}
}

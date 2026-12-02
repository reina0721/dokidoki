package host

import "context"

func (a *App) Done() <-chan struct{} { return a.done }

func (a *App) State() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

func (a *App) Ready() bool {
	state := a.State()
	return state == "Ready" || state == "Degraded"
}

// RuntimeContext is independent of startup deadlines and remains live while accepted work drains.
func (a *App) RuntimeContext() context.Context { return a.runCtx }

func (a *App) Snapshot() []Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	values := make([]Snapshot, 0, len(a.order))
	for _, n := range a.order {
		values = append(values, Snapshot{n.unit.ID, n.state, n.health})
	}
	return values
}

type ResourceRecord struct {
	Owner, Node, Phase, Name, Status string
	Sequence                         int
}

func (a *App) Resources() []ResourceRecord {
	a.mu.Lock()
	defer a.mu.Unlock()
	records := make([]ResourceRecord, 0, len(a.resources))
	for _, r := range a.resources {
		records = append(records, r.record)
	}
	return records
}

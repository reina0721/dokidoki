package maintenance

import "time"

// A retention contribution counts conditions over DBA-provisioned, redacted
// MongoDB views. The selected release never receives their underlying documents.
type Retention struct {
	ID    string
	Views []RetentionView
}

type RetentionView struct {
	Name string
	// Each fixed class is a MongoDB boolean expression over the redacted view.
	// The command puts these exclusively inside a group of document counts.
	Counts func(asOf time.Time) map[string]any
}

type RetentionSink interface{ AddReport(Retention) error }

func (r Retention) Valid() bool {
	if !collectionName.MatchString(r.ID) || len(r.ID) > 50 || len(r.Views) == 0 || len(r.Views) > 16 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range r.Views {
		if !collectionName.MatchString(v.Name) || len(v.Name) > 110 || v.Counts == nil || seen[v.Name] {
			return false
		}
		seen[v.Name] = true
	}
	return true
}

// Flags counts a document and the named, boolean presence flags in its view.
func Flags(names ...string) func(time.Time) map[string]any {
	return func(time.Time) map[string]any {
		counts := map[string]any{"records": true}
		for _, name := range names {
			counts[name] = "$" + name
		}
		return counts
	}
}

type Count struct {
	Owner string `json:"owner"`
	View  string `json:"view"`
	Class string `json:"class"`
	Count int64  `json:"count"`
}

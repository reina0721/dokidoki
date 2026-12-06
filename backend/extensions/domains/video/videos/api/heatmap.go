package api

import "context"

type HeatmapEvent struct {
	Bucket int
	Kind   string
}

type HeatmapSnapshot struct {
	VideoUUID    string
	PartID       int
	Buckets      []int64
	Curve        []float64
	PeakBuckets  []int
	TotalSamples int64
	UpdatedAt    int64
}

type HeatmapService interface {
	Record(videoUUID string, partID int, events []HeatmapEvent) int
	Get(ctx context.Context, videoUUID string, partID int) (HeatmapSnapshot, error)
}

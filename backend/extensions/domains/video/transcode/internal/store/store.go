package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
)

type Store struct {
	store datastore.Store
}

func New(st datastore.Store) *Store {
	return &Store{store: st}
}

func (s *Store) requireStore() (datastore.Store, error) {
	if s == nil || s.store == nil {
		return nil, api.ErrStoreUnavailable
	}
	return s.store, nil
}

type jobDoc struct {
	JobID             string   `store:"jobId"`
	VideoUUID         string   `store:"videoUuid"`
	PartID            string   `store:"partId"`
	SourceObjectKey   string   `store:"sourceObjectKey"`
	RequestedBy       string   `store:"requestedBy"`
	Codecs            []string `store:"codecs"`
	MaxHeight         int      `store:"maxHeight"`
	PreserveHDR       bool     `store:"preserveHdr"`
	NormalizeLoudness bool     `store:"normalizeLoudness"`
	EmitAudioOnly     bool     `store:"emitAudioOnly"`
	Status            string   `store:"status"`
	ProgressPct       int      `store:"progressPct"`
	Stage             string   `store:"stage"`
	ErrorCode         string   `store:"errorCode,omitempty"`
	CreatedAt         int64    `store:"createdAt"`
	UpdatedAt         int64    `store:"updatedAt"`
	CompletedAt       *int64   `store:"completedAt,omitempty"`
}

type audioTrackDoc struct {
	Index    int    `store:"index"`
	Language string `store:"language"`
	Title    string `store:"title"`
	Codec    string `store:"codec"`
	Channels int    `store:"channels"`
}

type renditionDoc struct {
	Name      string `store:"name"`
	Codec     string `store:"codec"`
	Width     int    `store:"width"`
	Height    int    `store:"height"`
	MaxFPS    int    `store:"maxFps"`
	VideoKbps int    `store:"videoKbps"`
	AudioKbps int    `store:"audioKbps"`
	HDR       bool   `store:"hdr"`
}

type candidateCoverDoc struct {
	Index    int    `store:"index"`
	AssetKey string `store:"assetKey"`
	BlurHash string `store:"blurhash"`
	Width    int    `store:"width"`
	Height   int    `store:"height"`
}

type spritesDoc struct {
	WebVTTKey   string   `store:"webvttKey"`
	SpriteKeys  []string `store:"spriteKeys"`
	ThumbWidth  int      `store:"thumbWidth"`
	ThumbHeight int      `store:"thumbHeight"`
	IntervalSec float64  `store:"intervalSec"`
	CueCount    int      `store:"cueCount"`
}

type videoRenditionsDoc struct {
	VideoUUID          string              `store:"videoUuid"`
	PartID             string              `store:"partId"`
	HLSMasterKey       string              `store:"hlsMasterKey,omitempty"`
	DASHManifestKey    string              `store:"dashManifestKey,omitempty"`
	AudioOnlyHLSKey    string              `store:"audioOnlyHlsKey,omitempty"`
	HDRPreserved       bool                `store:"hdrPreserved"`
	LoudnessNormalized bool                `store:"loudnessNormalized"`
	AudioTracks        []audioTrackDoc     `store:"audioTracks"`
	Renditions         []renditionDoc      `store:"renditions"`
	CandidateCovers    []candidateCoverDoc `store:"candidateCovers"`
	Sprites            spritesDoc          `store:"sprites"`
	DurationSeconds    float64             `store:"durationSeconds"`
	UpdatedAt          int64               `store:"updatedAt"`
}

func toJobAPI(d jobDoc) api.TranscodeJob {
	return api.TranscodeJob{
		JobID:             d.JobID,
		VideoUUID:         d.VideoUUID,
		PartID:            d.PartID,
		SourceObjectKey:   d.SourceObjectKey,
		RequestedBy:       d.RequestedBy,
		Codecs:            d.Codecs,
		MaxHeight:         d.MaxHeight,
		PreserveHDR:       d.PreserveHDR,
		NormalizeLoudness: d.NormalizeLoudness,
		EmitAudioOnly:     d.EmitAudioOnly,
		Status:            d.Status,
		ProgressPct:       d.ProgressPct,
		Stage:             d.Stage,
		ErrorCode:         d.ErrorCode,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		CompletedAt:       d.CompletedAt,
	}
}

func toRenditionsAPI(d videoRenditionsDoc) api.VideoRenditions {
	audio := make([]api.AudioTrackInfo, 0, len(d.AudioTracks))
	for _, a := range d.AudioTracks {
		audio = append(audio, api.AudioTrackInfo{
			Index:    a.Index,
			Language: a.Language,
			Title:    a.Title,
			Codec:    a.Codec,
			Channels: a.Channels,
		})
	}
	rends := make([]api.RenditionInfo, 0, len(d.Renditions))
	for _, r := range d.Renditions {
		rends = append(rends, api.RenditionInfo{
			Name:      r.Name,
			Codec:     r.Codec,
			Width:     r.Width,
			Height:    r.Height,
			MaxFPS:    r.MaxFPS,
			VideoKbps: r.VideoKbps,
			AudioKbps: r.AudioKbps,
			HDR:       r.HDR,
		})
	}
	covers := make([]api.CandidateCoverInfo, 0, len(d.CandidateCovers))
	for _, c := range d.CandidateCovers {
		covers = append(covers, api.CandidateCoverInfo{
			Index:    c.Index,
			AssetKey: c.AssetKey,
			BlurHash: c.BlurHash,
			Width:    c.Width,
			Height:   c.Height,
		})
	}
	spriteKeys := d.Sprites.SpriteKeys
	if spriteKeys == nil {
		spriteKeys = []string{}
	}
	return api.VideoRenditions{
		VideoUUID:          d.VideoUUID,
		PartID:             d.PartID,
		HLSMasterKey:       d.HLSMasterKey,
		DASHManifestKey:    d.DASHManifestKey,
		AudioOnlyHLSKey:    d.AudioOnlyHLSKey,
		HDRPreserved:       d.HDRPreserved,
		LoudnessNormalized: d.LoudnessNormalized,
		AudioTracks:        audio,
		Renditions:         rends,
		CandidateCovers:    covers,
		Sprites: api.SpritesInfo{
			WebVTTKey:   d.Sprites.WebVTTKey,
			SpriteKeys:  spriteKeys,
			ThumbWidth:  d.Sprites.ThumbWidth,
			ThumbHeight: d.Sprites.ThumbHeight,
			IntervalSec: d.Sprites.IntervalSec,
			CueCount:    d.Sprites.CueCount,
		},
		DurationSeconds: d.DurationSeconds,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s *Store) CreateJob(ctx context.Context, job api.TranscodeJob) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	codecs := job.Codecs
	if codecs == nil {
		codecs = []string{"h264"}
	}
	return st.Collection(collectionJobs).InsertOne(ctx, jobDoc{
		JobID:             job.JobID,
		VideoUUID:         job.VideoUUID,
		PartID:            job.PartID,
		SourceObjectKey:   job.SourceObjectKey,
		RequestedBy:       job.RequestedBy,
		Codecs:            codecs,
		MaxHeight:         job.MaxHeight,
		PreserveHDR:       job.PreserveHDR,
		NormalizeLoudness: job.NormalizeLoudness,
		EmitAudioOnly:     job.EmitAudioOnly,
		Status:            job.Status,
		ProgressPct:       job.ProgressPct,
		Stage:             job.Stage,
		ErrorCode:         job.ErrorCode,
		CreatedAt:         job.CreatedAt,
		UpdatedAt:         job.UpdatedAt,
		CompletedAt:       job.CompletedAt,
	})
}

func (s *Store) FindJobByID(ctx context.Context, jobID string) (api.TranscodeJob, bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.TranscodeJob{}, false, err
	}
	var doc jobDoc
	err = st.Collection(collectionJobs).FindOne(
		ctx,
		datastore.Eq("jobId", jobID),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.TranscodeJob{}, false, nil
	}
	if err != nil {
		return api.TranscodeJob{}, false, err
	}
	return toJobAPI(doc), true, nil
}

func (s *Store) ListJobsByVideo(ctx context.Context, videoUUID, partID string, page, pageSize int) ([]api.TranscodeJob, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("videoUuid", videoUUID)
	if partID != "" {
		filter = datastore.And(filter, datastore.Eq("partId", partID))
	}
	col := st.Collection(collectionJobs)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.TranscodeJob{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []jobDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("jobId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.TranscodeJob, 0, len(docs))
	for _, d := range docs {
		out = append(out, toJobAPI(d))
	}
	return out, total, nil
}

func (s *Store) MarkProcessing(ctx context.Context, jobID, stage string, nowMillis int64) (bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return false, err
	}
	res, err := st.Collection(collectionJobs).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("jobId", jobID),
			datastore.In("status", []string{api.StatusQueued, api.StatusProcessing, api.StatusFailed}),
		),
		datastore.NewMutation().
			Set("status", api.StatusProcessing).
			Set("stage", stage).
			Set("progressPct", 5).
			Set("errorCode", "").
			Set("updatedAt", nowMillis),
		false,
	)
	if err != nil {
		return false, err
	}
	return res.Matched > 0, nil
}

func (s *Store) UpdateProgress(ctx context.Context, jobID string, progressPct int, stage string, nowMillis int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	if progressPct < 0 {
		progressPct = 0
	}
	if progressPct > 100 {
		progressPct = 100
	}
	_, err = st.Collection(collectionJobs).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("jobId", jobID),
			datastore.Eq("status", api.StatusProcessing),
		),
		datastore.NewMutation().
			Set("progressPct", progressPct).
			Set("stage", stage).
			Set("updatedAt", nowMillis),
		false,
	)
	return err
}

func (s *Store) MarkReady(ctx context.Context, jobID string, nowMillis int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	_, err = st.Collection(collectionJobs).UpdateOne(
		ctx,
		datastore.Eq("jobId", jobID),
		datastore.NewMutation().
			Set("status", api.StatusReady).
			Set("progressPct", 100).
			Set("stage", "ready").
			Set("errorCode", "").
			Set("updatedAt", nowMillis).
			Set("completedAt", nowMillis),
		false,
	)
	return err
}

func (s *Store) MarkFailed(ctx context.Context, jobID, errorCode string, nowMillis int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	_, err = st.Collection(collectionJobs).UpdateOne(
		ctx,
		datastore.Eq("jobId", jobID),
		datastore.NewMutation().
			Set("status", api.StatusFailed).
			Set("errorCode", errorCode).
			Set("updatedAt", nowMillis),
		false,
	)
	return err
}

func (s *Store) UpsertRenditions(ctx context.Context, doc api.VideoRenditions) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	audio := make([]audioTrackDoc, 0, len(doc.AudioTracks))
	for _, a := range doc.AudioTracks {
		audio = append(audio, audioTrackDoc{
			Index:    a.Index,
			Language: a.Language,
			Title:    a.Title,
			Codec:    a.Codec,
			Channels: a.Channels,
		})
	}
	rends := make([]renditionDoc, 0, len(doc.Renditions))
	for _, r := range doc.Renditions {
		rends = append(rends, renditionDoc{
			Name:      r.Name,
			Codec:     r.Codec,
			Width:     r.Width,
			Height:    r.Height,
			MaxFPS:    r.MaxFPS,
			VideoKbps: r.VideoKbps,
			AudioKbps: r.AudioKbps,
			HDR:       r.HDR,
		})
	}
	covers := make([]candidateCoverDoc, 0, len(doc.CandidateCovers))
	for _, c := range doc.CandidateCovers {
		covers = append(covers, candidateCoverDoc{
			Index:    c.Index,
			AssetKey: c.AssetKey,
			BlurHash: c.BlurHash,
			Width:    c.Width,
			Height:   c.Height,
		})
	}
	spriteKeys := doc.Sprites.SpriteKeys
	if spriteKeys == nil {
		spriteKeys = []string{}
	}
	record := videoRenditionsDoc{
		VideoUUID:          doc.VideoUUID,
		PartID:             doc.PartID,
		HLSMasterKey:       doc.HLSMasterKey,
		DASHManifestKey:    doc.DASHManifestKey,
		AudioOnlyHLSKey:    doc.AudioOnlyHLSKey,
		HDRPreserved:       doc.HDRPreserved,
		LoudnessNormalized: doc.LoudnessNormalized,
		AudioTracks:        audio,
		Renditions:         rends,
		CandidateCovers:    covers,
		Sprites: spritesDoc{
			WebVTTKey:   doc.Sprites.WebVTTKey,
			SpriteKeys:  spriteKeys,
			ThumbWidth:  doc.Sprites.ThumbWidth,
			ThumbHeight: doc.Sprites.ThumbHeight,
			IntervalSec: doc.Sprites.IntervalSec,
			CueCount:    doc.Sprites.CueCount,
		},
		DurationSeconds: doc.DurationSeconds,
		UpdatedAt:       doc.UpdatedAt,
	}
	col := st.Collection(collectionRenditions)
	match := datastore.And(
		datastore.Eq("videoUuid", doc.VideoUUID),
		datastore.Eq("partId", doc.PartID),
	)
	_, err = col.ReplaceOne(ctx, match, record, true)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		_, err = col.ReplaceOne(ctx, match, record, false)
	}
	return err
}

func (s *Store) GetRenditions(ctx context.Context, videoUUID, partID string) (api.VideoRenditions, bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.VideoRenditions{}, false, err
	}
	var doc videoRenditionsDoc
	err = st.Collection(collectionRenditions).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("videoUuid", videoUUID),
			datastore.Eq("partId", partID),
		),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VideoRenditions{}, false, nil
	}
	if err != nil {
		return api.VideoRenditions{}, false, err
	}
	return toRenditionsAPI(doc), true, nil
}

func (s *Store) ListRenditionsByVideo(ctx context.Context, videoUUID string) ([]api.VideoRenditions, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var docs []videoRenditionsDoc
	if err := st.Collection(collectionRenditions).Find(
		ctx,
		datastore.Eq("videoUuid", videoUUID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("partId")}},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.VideoRenditions, 0, len(docs))
	for _, d := range docs {
		out = append(out, toRenditionsAPI(d))
	}
	return out, nil
}

// GetManifestSummary implements transcode.manifests@1.0.0.
func (s *Store) GetManifestSummary(ctx context.Context, videoUUID, partID string) (api.PlaybackManifestSummary, bool, error) {
	if partID != "" {
		rend, found, err := s.GetRenditions(ctx, videoUUID, partID)
		if err != nil {
			return api.PlaybackManifestSummary{}, false, err
		}
		if found {
			return api.PlaybackManifestSummary{
				VideoUUID:       rend.VideoUUID,
				PartID:          rend.PartID,
				Status:          api.StatusReady,
				AudioOnlyKey:    rend.AudioOnlyHLSKey,
				HLSMasterKey:    rend.HLSMasterKey,
				DASHManifestKey: rend.DASHManifestKey,
			}, true, nil
		}
	} else {
		list, err := s.ListRenditionsByVideo(ctx, videoUUID)
		if err != nil {
			return api.PlaybackManifestSummary{}, false, err
		}
		if len(list) > 0 {
			rend := list[0]
			return api.PlaybackManifestSummary{
				VideoUUID:       rend.VideoUUID,
				PartID:          rend.PartID,
				Status:          api.StatusReady,
				AudioOnlyKey:    rend.AudioOnlyHLSKey,
				HLSMasterKey:    rend.HLSMasterKey,
				DASHManifestKey: rend.DASHManifestKey,
			}, true, nil
		}
	}

	jobs, _, err := s.ListJobsByVideo(ctx, videoUUID, partID, 1, 1)
	if err != nil {
		return api.PlaybackManifestSummary{}, false, err
	}
	if len(jobs) == 0 {
		return api.PlaybackManifestSummary{}, false, nil
	}
	return api.PlaybackManifestSummary{
		VideoUUID: jobs[0].VideoUUID,
		PartID:    jobs[0].PartID,
		Status:    jobs[0].Status,
	}, true, nil
}

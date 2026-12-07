package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Store struct {
	conn docconn.Connection
}

func New(conn docconn.Connection) *Store {
	return &Store{conn: conn}
}

func (s *Store) db() (*mongo.Database, error) {
	if s == nil || s.conn == nil {
		return nil, api.ErrStoreUnavailable
	}
	db := docconn.Database(s.conn)
	if db == nil {
		return nil, api.ErrStoreUnavailable
	}
	return db, nil
}

type jobDoc struct {
	JobID             string   `bson:"jobId"`
	VideoUUID         string   `bson:"videoUuid"`
	PartID            string   `bson:"partId"`
	SourceObjectKey   string   `bson:"sourceObjectKey"`
	RequestedBy       string   `bson:"requestedBy"`
	Codecs            []string `bson:"codecs"`
	MaxHeight         int      `bson:"maxHeight"`
	PreserveHDR       bool     `bson:"preserveHdr"`
	NormalizeLoudness bool     `bson:"normalizeLoudness"`
	EmitAudioOnly     bool     `bson:"emitAudioOnly"`
	Status            string   `bson:"status"`
	ProgressPct       int      `bson:"progressPct"`
	Stage             string   `bson:"stage"`
	ErrorCode         string   `bson:"errorCode,omitempty"`
	CreatedAt         int64    `bson:"createdAt"`
	UpdatedAt         int64    `bson:"updatedAt"`
	CompletedAt       *int64   `bson:"completedAt,omitempty"`
}

type audioTrackDoc struct {
	Index    int    `bson:"index"`
	Language string `bson:"language"`
	Title    string `bson:"title"`
	Codec    string `bson:"codec"`
	Channels int    `bson:"channels"`
}

type renditionDoc struct {
	Name      string `bson:"name"`
	Codec     string `bson:"codec"`
	Width     int    `bson:"width"`
	Height    int    `bson:"height"`
	MaxFPS    int    `bson:"maxFps"`
	VideoKbps int    `bson:"videoKbps"`
	AudioKbps int    `bson:"audioKbps"`
	HDR       bool   `bson:"hdr"`
}

type candidateCoverDoc struct {
	Index    int    `bson:"index"`
	AssetKey string `bson:"assetKey"`
	BlurHash string `bson:"blurhash"`
	Width    int    `bson:"width"`
	Height   int    `bson:"height"`
}

type spritesDoc struct {
	WebVTTKey   string   `bson:"webvttKey"`
	SpriteKeys  []string `bson:"spriteKeys"`
	ThumbWidth  int      `bson:"thumbWidth"`
	ThumbHeight int      `bson:"thumbHeight"`
	IntervalSec float64  `bson:"intervalSec"`
	CueCount    int      `bson:"cueCount"`
}

type videoRenditionsDoc struct {
	VideoUUID          string              `bson:"videoUuid"`
	PartID             string              `bson:"partId"`
	HLSMasterKey       string              `bson:"hlsMasterKey,omitempty"`
	DASHManifestKey    string              `bson:"dashManifestKey,omitempty"`
	AudioOnlyHLSKey    string              `bson:"audioOnlyHlsKey,omitempty"`
	HDRPreserved       bool                `bson:"hdrPreserved"`
	LoudnessNormalized bool                `bson:"loudnessNormalized"`
	AudioTracks        []audioTrackDoc     `bson:"audioTracks"`
	Renditions         []renditionDoc      `bson:"renditions"`
	CandidateCovers    []candidateCoverDoc `bson:"candidateCovers"`
	Sprites            spritesDoc          `bson:"sprites"`
	DurationSeconds    float64             `bson:"durationSeconds"`
	UpdatedAt          int64               `bson:"updatedAt"`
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
	db, err := s.db()
	if err != nil {
		return err
	}
	codecs := job.Codecs
	if codecs == nil {
		codecs = []string{"h264"}
	}
	_, err = db.Collection(collectionJobs).InsertOne(ctx, jobDoc{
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
	return err
}

func (s *Store) FindJobByID(ctx context.Context, jobID string) (api.TranscodeJob, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.TranscodeJob{}, false, err
	}
	var doc jobDoc
	err = db.Collection(collectionJobs).FindOne(ctx, bson.M{"jobId": jobID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.TranscodeJob{}, false, nil
	}
	if err != nil {
		return api.TranscodeJob{}, false, err
	}
	return toJobAPI(doc), true, nil
}

func (s *Store) ListJobsByVideo(ctx context.Context, videoUUID, partID string, page, pageSize int) ([]api.TranscodeJob, int64, error) {
	db, err := s.db()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"videoUuid": videoUUID}
	if partID != "" {
		filter["partId"] = partID
	}
	col := db.Collection(collectionJobs)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.TranscodeJob{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "jobId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor already drained or errored; close failure does not change decoded jobs.
	}()
	var docs []jobDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.TranscodeJob, 0, len(docs))
	for _, d := range docs {
		out = append(out, toJobAPI(d))
	}
	return out, total, nil
}

func (s *Store) MarkProcessing(ctx context.Context, jobID, stage string, nowMillis int64) (bool, error) {
	db, err := s.db()
	if err != nil {
		return false, err
	}
	res, err := db.Collection(collectionJobs).UpdateOne(
		ctx,
		bson.M{"jobId": jobID, "status": bson.M{"$in": bson.A{api.StatusQueued, api.StatusProcessing, api.StatusFailed}}},
		bson.M{"$set": bson.M{
			"status":      api.StatusProcessing,
			"stage":       stage,
			"progressPct": 5,
			"errorCode":   "",
			"updatedAt":   nowMillis,
		}},
	)
	if err != nil {
		return false, err
	}
	return res.MatchedCount > 0, nil
}

func (s *Store) UpdateProgress(ctx context.Context, jobID string, progressPct int, stage string, nowMillis int64) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	if progressPct < 0 {
		progressPct = 0
	}
	if progressPct > 100 {
		progressPct = 100
	}
	_, err = db.Collection(collectionJobs).UpdateOne(
		ctx,
		bson.M{"jobId": jobID, "status": api.StatusProcessing},
		bson.M{"$set": bson.M{
			"progressPct": progressPct,
			"stage":       stage,
			"updatedAt":   nowMillis,
		}},
	)
	return err
}

func (s *Store) MarkReady(ctx context.Context, jobID string, nowMillis int64) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionJobs).UpdateOne(
		ctx,
		bson.M{"jobId": jobID},
		bson.M{"$set": bson.M{
			"status":      api.StatusReady,
			"progressPct": 100,
			"stage":       "ready",
			"errorCode":   "",
			"updatedAt":   nowMillis,
			"completedAt": nowMillis,
		}},
	)
	return err
}

func (s *Store) MarkFailed(ctx context.Context, jobID, errorCode string, nowMillis int64) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionJobs).UpdateOne(
		ctx,
		bson.M{"jobId": jobID},
		bson.M{"$set": bson.M{
			"status":    api.StatusFailed,
			"errorCode": errorCode,
			"updatedAt": nowMillis,
		}},
	)
	return err
}

func (s *Store) UpsertRenditions(ctx context.Context, doc api.VideoRenditions) error {
	db, err := s.db()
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
	col := db.Collection(collectionRenditions)
	match := bson.M{"videoUuid": doc.VideoUUID, "partId": doc.PartID}
	_, err = col.ReplaceOne(ctx, match, record, options.Replace().SetUpsert(true))
	if mongo.IsDuplicateKeyError(err) {
		_, err = col.ReplaceOne(ctx, match, record)
	}
	return err
}

func (s *Store) GetRenditions(ctx context.Context, videoUUID, partID string) (api.VideoRenditions, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.VideoRenditions{}, false, err
	}
	var doc videoRenditionsDoc
	err = db.Collection(collectionRenditions).FindOne(ctx, bson.M{"videoUuid": videoUUID, "partId": partID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.VideoRenditions{}, false, nil
	}
	if err != nil {
		return api.VideoRenditions{}, false, err
	}
	return toRenditionsAPI(doc), true, nil
}

func (s *Store) ListRenditionsByVideo(ctx context.Context, videoUUID string) ([]api.VideoRenditions, error) {
	db, err := s.db()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(collectionRenditions).Find(ctx, bson.M{"videoUuid": videoUUID}, options.Find().SetSort(bson.D{{Key: "partId", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor drained or failed; close error does not alter decoded renditions.
	}()
	var docs []videoRenditionsDoc
	if err := cur.All(ctx, &docs); err != nil {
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

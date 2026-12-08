package indexrepair

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
)

const checkpointCollection = "video-index-repair-inventory"
const pageSize = 64

type Page = indexstate.Page

type enroller interface {
	Enroll(context.Context, int64) error
}

type Inventory struct {
	Store datastore.Store
	Work  enroller
}

type checkpoint struct {
	ID         string    `store:"_id"`
	Source     int       `store:"source"`
	After      float64   `store:"after"`
	High       float64   `store:"high"`
	Revision   int64     `store:"revision"`
	AdvancedAt time.Time `store:"advancedAt"`
}

type Progress = indexstate.Progress

func sourceName(source int) string {
	return [...]string{"videos", "removed-videos", WorkCollection}[source]
}

func (i Inventory) requireStore() (datastore.Store, error) {
	if i.Store == nil {
		return nil, errors.New("video index inventory unavailable")
	}
	return i.Store, nil
}

func (i Inventory) Progress(ctx context.Context) (Progress, error) {
	st, err := i.requireStore()
	if err != nil {
		return Progress{}, err
	}
	p, err := loadCheckpoint(ctx, st.Collection(checkpointCollection))
	if err != nil {
		return Progress{}, err
	}
	v := Progress{Source: sourceName(p.Source), Revision: p.Revision}
	if !p.AdvancedAt.IsZero() {
		at := p.AdvancedAt.UTC()
		v.AdvancedAt = &at
	}
	return v, nil
}

func loadCheckpoint(ctx context.Context, coll datastore.Collection) (checkpoint, error) {
	var p checkpoint
	err := coll.FindOne(ctx, datastore.Eq("_id", "sweep"), datastore.FindOneOptions{}, &p)
	if errors.Is(err, datastore.ErrNotFound) {
		return checkpoint{}, nil
	}
	if err != nil {
		return checkpoint{}, err
	}
	if p.Source < 0 || p.Source > 2 || p.Revision < 1 || !(p.After >= 0 && p.After <= p.High && p.High <= float64(maxID)) {
		return checkpoint{}, errors.New("invalid video index inventory checkpoint")
	}
	return p, nil
}

func scalarNumeric(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0)
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case json.Number:
		f, err := x.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	default:
		return 0, false
	}
}

func (i Inventory) Page(ctx context.Context) (Page, error) {
	st, err := i.requireStore()
	if err != nil {
		return Page{}, err
	}
	checkpoints := st.Collection(checkpointCollection)
	p, err := loadCheckpoint(ctx, checkpoints)
	if err != nil {
		return Page{}, err
	}
	source := sourceName(p.Source)
	field := "videoId"
	isLedger := source == WorkCollection
	if isLedger {
		field = "_id"
	}
	result := Page{Source: source}
	coll := st.Collection(source)
	proj := []string{field}
	if isLedger {
		proj = append(proj, "state")
	}
	if p.High == 0 {
		var top []datastore.Document
		if err := coll.Find(
			ctx,
			datastore.And(datastore.Gt(field, float64(0)), datastore.Lte(field, float64(maxID))),
			datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Desc(field)},
				Projection: proj,
			},
			&top,
		); err != nil {
			return result, err
		}
		for _, doc := range top {
			if val, ok := scalarNumeric(doc[field]); ok && val > 0 && val <= float64(maxID) {
				if val > p.High {
					p.High = val
				}
			}
		}
	}
	if p.High > 0 {
		var rows []datastore.Document
		if err := coll.Find(
			ctx,
			datastore.And(datastore.Gt(field, p.After), datastore.Lte(field, p.High)),
			datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc(field)},
				Projection: proj,
			},
			&rows,
		); err != nil {
			return result, err
		}
		for _, doc := range rows {
			value, ok := scalarNumeric(doc[field])
			if !ok || value <= p.After || value > p.High {
				continue
			}
			result.Examined++
			p.After = value
			if math.Trunc(value) != value {
				result.Invalid++
			} else if !isLedger || doc["state"] == "clean" {
				if err := i.Work.Enroll(ctx, int64(value)); err != nil {
					return result, err
				}
				result.Submitted++
			}
			if result.Examined >= pageSize {
				break
			}
		}
	}
	end := result.Examined < pageSize || p.After >= p.High
	if end {
		p.Source = (p.Source + 1) % 3
		p.After = 0
		p.High = 0
	}
	now := time.Now().UTC()
	if p.Revision == 0 {
		err := checkpoints.InsertOne(ctx, checkpoint{
			ID:         "sweep",
			Source:     p.Source,
			After:      p.After,
			High:       p.High,
			Revision:   1,
			AdvancedAt: now,
		})
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return result, nil
		} // concurrent first page won
		if err != nil {
			return result, err
		}
		result.Advanced = true
		result.CycleComplete = end && p.Source == 0
		return result, nil
	}
	changed, err := checkpoints.UpdateOne(
		ctx,
		datastore.And(datastore.Eq("_id", "sweep"), datastore.Eq("revision", p.Revision)),
		datastore.NewMutation().
			Set("source", p.Source).
			Set("after", p.After).
			Set("high", p.High).
			Set("revision", p.Revision+1).
			Set("advancedAt", now),
		false,
	)
	if err != nil {
		return result, err
	}
	result.Advanced = changed.Matched+changed.Upserted == 1
	result.CycleComplete = result.Advanced && end && p.Source == 0
	return result, nil
}

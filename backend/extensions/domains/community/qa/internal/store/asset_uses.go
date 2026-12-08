package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans qa-image keys referenced by qa-questions and qa-answers for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.qa.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if r.Store == nil {
		return errors.New("qa datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanQuestions(ctx, emit); err != nil {
			return err
		}
		return r.scanAnswers(ctx, emit)
	})
}

func (r AssetReader) scanQuestions(ctx context.Context, emit func(media.Use) error) error {
	var rows []struct {
		QuestionID string   `store:"questionId"`
		ImageKeys  []string `store:"imageKeys"`
	}
	if err := r.Store.Collection(questionsCollection).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"questionId", "imageKeys"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if err := emitImageUses("question", row.QuestionID, row.ImageKeys, emit); err != nil {
			return err
		}
	}
	return nil
}

func (r AssetReader) scanAnswers(ctx context.Context, emit func(media.Use) error) error {
	var rows []struct {
		AnswerID  string   `store:"answerId"`
		ImageKeys []string `store:"imageKeys"`
	}
	if err := r.Store.Collection(answersCollection).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"answerId", "imageKeys"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if err := emitImageUses("answer", row.AnswerID, row.ImageKeys, emit); err != nil {
			return err
		}
	}
	return nil
}

func emitImageUses(prefix, entityID string, keys []string, emit func(media.Use) error) error {
	if entityID == "" || len(keys) == 0 {
		return nil
	}
	entity := prefix + "/" + entityID
	seen := make(map[string]struct{}, len(keys))
	idx := 0
	for _, key := range keys {
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if err := emit(media.Use{
			Entity:      entity,
			Slot:        "image/" + strconv.Itoa(idx),
			Fingerprint: media.Fingerprint(key),
		}); err != nil {
			return err
		}
		idx++
	}
	return nil
}

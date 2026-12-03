package store

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type SenderFacts struct{ Projection }

func (p SenderFacts) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	row, err := p.Projection.CommentSender(ctx, uid)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(row))
	for key := range row {
		out[key] = projectValue(row, key)
	}
	return out, nil
}

func (p SenderFacts) HasUploader(ctx context.Context, uuid string) (bool, error) {
	err := p.Projection.CheckUploader(ctx, uuid)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

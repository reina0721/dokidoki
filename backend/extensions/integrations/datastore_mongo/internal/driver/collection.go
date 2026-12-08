package driver

import (
	"context"
	"errors"
	"fmt"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mongoCollection struct {
	backend *Backend
	owner   string
	name    string
}

var _ datastore.Collection = (*mongoCollection)(nil)

func (c *mongoCollection) Name() string { return c.name }

func (c *mongoCollection) coll() *mongo.Collection {
	return c.backend.db.Collection(c.name)
}

func (c *mongoCollection) InsertOne(ctx context.Context, doc any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	encoded, err := encodeDocForInsert(doc)
	if err != nil {
		return err
	}
	_, err = c.coll().InsertOne(resolved, encoded)
	return mapMongoErr(err)
}

func (c *mongoCollection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}
	encoded := make([]any, 0, len(docs))
	for _, doc := range docs {
		bdoc, err := encodeDocForInsert(doc)
		if err != nil {
			return err
		}
		encoded = append(encoded, bdoc)
	}
	_, err = c.coll().InsertMany(resolved, encoded, options.InsertMany().SetOrdered(ordered))
	return mapMongoErr(err)
}

func (c *mongoCollection) FindOne(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return err
	}
	mopts := options.FindOne()
	if len(opts.Sort) > 0 {
		sortDoc, err := CompileSort(opts.Sort)
		if err != nil {
			return err
		}
		mopts.SetSort(sortDoc)
	}
	if len(opts.Projection) > 0 {
		projDoc, err := CompileProjection(opts.Projection)
		if err != nil {
			return err
		}
		mopts.SetProjection(projDoc)
	}
	var raw bson.D
	if err := c.coll().FindOne(resolved, f, mopts).Decode(&raw); err != nil {
		return mapMongoErr(err)
	}
	return datastore.DecodeDoc(BSONToDoc(raw), out)
}

func (c *mongoCollection) Find(ctx context.Context, filter datastore.Filter, opts datastore.FindOptions, outSlicePtr any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return err
	}
	mopts := options.Find()
	if len(opts.Sort) > 0 {
		sortDoc, err := CompileSort(opts.Sort)
		if err != nil {
			return err
		}
		mopts.SetSort(sortDoc)
	}
	if opts.Skip > 0 {
		mopts.SetSkip(opts.Skip)
	}
	if opts.Limit > 0 {
		mopts.SetLimit(opts.Limit)
	}
	if len(opts.Projection) > 0 {
		projDoc, err := CompileProjection(opts.Projection)
		if err != nil {
			return err
		}
		mopts.SetProjection(projDoc)
	}
	cur, err := c.coll().Find(resolved, f, mopts)
	if err != nil {
		return mapMongoErr(err)
	}
	docs, readErr := decodeCursorDocs(resolved, cur)
	if readErr != nil {
		return readErr
	}
	return datastore.DecodeSlice(docs, outSlicePtr)
}

func (c *mongoCollection) Count(ctx context.Context, filter datastore.Filter) (int64, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return 0, err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return 0, err
	}
	n, err := c.coll().CountDocuments(resolved, f)
	return n, mapMongoErr(err)
}

func (c *mongoCollection) UpdateOne(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, upsert bool) (datastore.UpdateResult, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	u, err := compileMutationForUpsert(filter, mutation, upsert)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	res, err := c.coll().UpdateOne(resolved, f, u, options.UpdateOne().SetUpsert(upsert))
	if err != nil {
		return datastore.UpdateResult{}, mapMongoErr(err)
	}
	return datastore.UpdateResult{
		Matched:  res.MatchedCount,
		Modified: res.ModifiedCount,
		Upserted: res.UpsertedCount,
	}, nil
}

func (c *mongoCollection) UpdateMany(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation) (datastore.UpdateResult, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	u, err := CompileMutation(mutation)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	res, err := c.coll().UpdateMany(resolved, f, u)
	if err != nil {
		return datastore.UpdateResult{}, mapMongoErr(err)
	}
	return datastore.UpdateResult{
		Matched:  res.MatchedCount,
		Modified: res.ModifiedCount,
		Upserted: res.UpsertedCount,
	}, nil
}

func (c *mongoCollection) ReplaceOne(ctx context.Context, filter datastore.Filter, doc any, upsert bool) (datastore.UpdateResult, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	replacement, err := encodeDocForReplace(doc)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	res, err := c.coll().ReplaceOne(resolved, f, replacement, options.Replace().SetUpsert(upsert))
	if err != nil {
		return datastore.UpdateResult{}, mapMongoErr(err)
	}
	return datastore.UpdateResult{
		Matched:  res.MatchedCount,
		Modified: res.ModifiedCount,
		Upserted: res.UpsertedCount,
	}, nil
}

func (c *mongoCollection) FindOneAndUpdate(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, opts datastore.FindOneAndUpdateOptions, out any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return err
	}
	u, err := compileMutationForUpsert(filter, mutation, opts.Upsert)
	if err != nil {
		return err
	}
	rd := options.Before
	if opts.ReturnAfter {
		rd = options.After
	}
	mopts := options.FindOneAndUpdate().SetUpsert(opts.Upsert).SetReturnDocument(rd)
	if len(opts.Sort) > 0 {
		sortDoc, err := CompileSort(opts.Sort)
		if err != nil {
			return err
		}
		mopts.SetSort(sortDoc)
	}
	if len(opts.Projection) > 0 {
		projDoc, err := CompileProjection(opts.Projection)
		if err != nil {
			return err
		}
		mopts.SetProjection(projDoc)
	}
	var raw bson.D
	if err := c.coll().FindOneAndUpdate(resolved, f, u, mopts).Decode(&raw); err != nil {
		return mapMongoErr(err)
	}
	return datastore.DecodeDoc(BSONToDoc(raw), out)
}

func (c *mongoCollection) FindOneAndReplace(ctx context.Context, filter datastore.Filter, doc any, opts datastore.FindOneAndUpdateOptions, out any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return err
	}
	replacement, err := encodeDocForReplace(doc)
	if err != nil {
		return err
	}
	rd := options.Before
	if opts.ReturnAfter {
		rd = options.After
	}
	mopts := options.FindOneAndReplace().SetUpsert(opts.Upsert).SetReturnDocument(rd)
	if len(opts.Sort) > 0 {
		sortDoc, err := CompileSort(opts.Sort)
		if err != nil {
			return err
		}
		mopts.SetSort(sortDoc)
	}
	if len(opts.Projection) > 0 {
		projDoc, err := CompileProjection(opts.Projection)
		if err != nil {
			return err
		}
		mopts.SetProjection(projDoc)
	}
	var raw bson.D
	if err := c.coll().FindOneAndReplace(resolved, f, replacement, mopts).Decode(&raw); err != nil {
		return mapMongoErr(err)
	}
	return datastore.DecodeDoc(BSONToDoc(raw), out)
}

func (c *mongoCollection) FindOneAndDelete(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return err
	}
	mopts := options.FindOneAndDelete()
	if len(opts.Sort) > 0 {
		sortDoc, err := CompileSort(opts.Sort)
		if err != nil {
			return err
		}
		mopts.SetSort(sortDoc)
	}
	if len(opts.Projection) > 0 {
		projDoc, err := CompileProjection(opts.Projection)
		if err != nil {
			return err
		}
		mopts.SetProjection(projDoc)
	}
	var raw bson.D
	if err := c.coll().FindOneAndDelete(resolved, f, mopts).Decode(&raw); err != nil {
		return mapMongoErr(err)
	}
	return datastore.DecodeDoc(BSONToDoc(raw), out)
}

func (c *mongoCollection) DeleteOne(ctx context.Context, filter datastore.Filter) (int64, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return 0, err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return 0, err
	}
	res, err := c.coll().DeleteOne(resolved, f)
	if err != nil {
		return 0, mapMongoErr(err)
	}
	return res.DeletedCount, nil
}

func (c *mongoCollection) DeleteMany(ctx context.Context, filter datastore.Filter) (int64, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return 0, err
	}
	f, err := CompileFilter(filter)
	if err != nil {
		return 0, err
	}
	res, err := c.coll().DeleteMany(resolved, f)
	if err != nil {
		return 0, mapMongoErr(err)
	}
	return res.DeletedCount, nil
}

func (c *mongoCollection) BulkWrite(ctx context.Context, ops []datastore.BulkOp, ordered bool) (datastore.BulkResult, error) {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return datastore.BulkResult{}, err
	}
	if len(ops) == 0 {
		return datastore.BulkResult{}, nil
	}

	models := make([]mongo.WriteModel, 0, len(ops))
	for _, op := range ops {
		switch op.Kind {
		case datastore.BulkInsert:
			encoded, err := encodeDocForInsert(op.Doc)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			models = append(models, mongo.NewInsertOneModel().SetDocument(encoded))

		case datastore.BulkUpdateOne:
			f, err := CompileFilter(op.Filter)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			u, err := compileMutationForUpsert(op.Filter, op.Mutation, op.Upsert)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			models = append(models, mongo.NewUpdateOneModel().SetFilter(f).SetUpdate(u).SetUpsert(op.Upsert))

		case datastore.BulkUpdateMany:
			f, err := CompileFilter(op.Filter)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			u, err := compileMutationForUpsert(op.Filter, op.Mutation, op.Upsert)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			models = append(models, mongo.NewUpdateManyModel().SetFilter(f).SetUpdate(u).SetUpsert(op.Upsert))

		case datastore.BulkReplaceOne:
			f, err := CompileFilter(op.Filter)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			replacement, err := encodeDocForReplace(op.Doc)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			models = append(models, mongo.NewReplaceOneModel().SetFilter(f).SetReplacement(replacement).SetUpsert(op.Upsert))

		case datastore.BulkDeleteOne:
			f, err := CompileFilter(op.Filter)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			models = append(models, mongo.NewDeleteOneModel().SetFilter(f))

		case datastore.BulkDeleteMany:
			f, err := CompileFilter(op.Filter)
			if err != nil {
				return datastore.BulkResult{}, err
			}
			models = append(models, mongo.NewDeleteManyModel().SetFilter(f))

		default:
			return datastore.BulkResult{}, fmt.Errorf("%w: unsupported bulk op kind %q", datastore.ErrInvalidQuery, op.Kind)
		}
	}

	res, err := c.coll().BulkWrite(resolved, models, options.BulkWrite().SetOrdered(ordered))
	var out datastore.BulkResult
	if res != nil {
		out = datastore.BulkResult{
			Inserted: res.InsertedCount,
			Matched:  res.MatchedCount,
			Modified: res.ModifiedCount,
			Upserted: res.UpsertedCount,
			Deleted:  res.DeletedCount,
		}
	}
	if err != nil {
		return out, mapMongoErr(err)
	}
	return out, nil
}

func (c *mongoCollection) AggregateGroup(ctx context.Context, req datastore.GroupQuery, outSlicePtr any) error {
	resolved, err := c.backend.resolveCtx(ctx, c.owner)
	if err != nil {
		return err
	}
	pipeline, err := CompileGroupPipeline(req)
	if err != nil {
		return err
	}
	cur, err := c.coll().Aggregate(resolved, pipeline)
	if err != nil {
		return mapMongoErr(err)
	}
	docs, readErr := decodeCursorDocs(resolved, cur)
	if readErr != nil {
		return readErr
	}
	return datastore.DecodeSlice(docs, outSlicePtr)
}

func decodeCursorDocs(ctx context.Context, cur *mongo.Cursor) ([]datastore.Document, error) {
	var docs []datastore.Document
	var readErr error
	for cur.Next(ctx) {
		var raw bson.D
		if err := cur.Decode(&raw); err != nil {
			readErr = mapMongoErr(err)
			break
		}
		docs = append(docs, BSONToDoc(raw))
	}
	if readErr == nil {
		if err := cur.Err(); err != nil {
			readErr = mapMongoErr(err)
		}
	}
	closeErr := cur.Close(ctx)
	if readErr != nil || closeErr != nil {
		return nil, errors.Join(readErr, mapMongoErr(closeErr))
	}
	return docs, nil
}

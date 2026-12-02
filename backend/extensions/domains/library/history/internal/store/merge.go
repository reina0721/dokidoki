package store

import "context"

func (w Writer) MergeBrowsingHistory(ctx context.Context, uuid string, uid int64, category, id string, anchor *string, now int64) (map[string]any, error) {
	return w.save(ctx, uuid, uid, category, id, anchor, true, now)
}

package relations

import "context"

// CountMembership resolves an edge as present only when the stored link is unique.
type CountMembership func(context.Context, string, string) (int64, error)

func (count CountMembership) IsFollowing(ctx context.Context, viewer, target string) (bool, error) {
	n, err := count(ctx, viewer, target)
	return n == 1, err
}

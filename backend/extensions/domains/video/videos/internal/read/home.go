package read

import (
	"context"
)

func (v Service) Home(ctx context.Context, viewer Viewer) Page {
	rows, err := v.Store.Home(ctx, viewer.UID, viewer.BootstrapHint)
	if err != nil {
		return Page{State: HomeFailed, Err: err}
	}
	return Page{State: HomeLoaded, Rows: rows}
}

type Existence struct {
	Found bool
	Err   error
}

func (v Service) Exists(ctx context.Context, id int64) Existence {
	if store, ok := v.Store.(interface {
		ExistsResult(context.Context, int64) (bool, error)
	}); ok {
		found, err := store.ExistsResult(ctx, id)
		return Existence{Found: found, Err: err}
	}
	return Existence{Found: v.Store.Exists(ctx, id)}
}

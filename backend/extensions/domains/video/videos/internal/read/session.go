package read

import (
	"context"
)

func (v Service) session(ctx context.Context, uuid, token string) (int64, bool, error) {
	if uuid == "" || token == "" {
		return 0, false, nil
	}
	_, uid, found, err := v.Accounts.LookupAccount(ctx, Subject{UUID: uuid}, token)
	return uid, found, err
}

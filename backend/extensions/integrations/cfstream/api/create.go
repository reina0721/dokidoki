package api

import (
	"context"
)

type Creator interface {
	Create(context.Context, string, string) (string, error)
}

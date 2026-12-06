package api

import (
	"context"
	"errors"
)

const (
	ModeScroll = "scroll"
	ModeTop    = "top"
	ModeBottom = "bottom"

	FontSmall  = "small"
	FontMedium = "medium"
	FontLarge  = "large"
)

var (
	ErrVideoNotFound = errors.New("video not found")
	ErrBlocked       = errors.New("danmaku blocked by video author")
	ErrNotFound      = errors.New("danmaku not found")
	ErrForbidden     = errors.New("danmaku action forbidden")
)

type Item struct {
	DanmakuID     string
	VideoUUID     string
	VideoID       int64
	AccountID     string
	TimeSeconds   float64
	Text          string
	Color         string
	Mode          string
	FontSize      string
	EnableRainbow bool
	CreatedAt     int64
}

type EmitInput struct {
	VideoRef      string
	AccountID     string
	UID           int64
	TimeSeconds   float64
	Text          string
	Color         string
	Mode          string
	FontSize      string
	EnableRainbow bool
	Now           int64
}

type RangeQuery struct {
	VideoRef        string
	ViewerAccountID string
	FromSeconds     *float64
	ToSeconds       *float64
	Limit           int
}

type Store interface {
	Emit(ctx context.Context, in EmitInput) (Item, error)
	List(ctx context.Context, q RangeQuery) ([]Item, error)
	Delete(ctx context.Context, danmakuID, actorAccountID string, isAdmin bool, now int64) error
}

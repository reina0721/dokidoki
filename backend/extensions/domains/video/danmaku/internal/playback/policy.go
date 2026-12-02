package playback

import (
	"context"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Videos interface {
	PostingAuthor(context.Context, float64) (string, error)
}
type Blocking interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}
type Store interface {
	InsertDanmaku(context.Context, string, int64, Input) error
}
type Reader interface {
	Danmaku(context.Context, int64, int64, string) ([]map[string]any, error)
}
type Service struct {
	Store    Store
	Read     Reader
	Accounts Accounts
	Videos   Videos
	Blocking Blocking
}

func (s Service) mayPost(ctx context.Context, id float64, actor string) (int64, string) {
	_, uid, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: actor}, "")
	if err != nil || uid <= 0 {
		return 0, "弹幕发送失败，用户ID不存在"
	}
	author, err := s.Videos.PostingAuthor(ctx, id)
	if err != nil {
		return 0, "弹幕发送失败，检查视频是否被屏蔽失败"
	}
	_, authorUID, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: author}, "")
	if err != nil || authorUID <= 0 {
		return 0, "弹幕发送失败，检查视频是否被屏蔽失败"
	}
	blocked, byOther, _, err := s.Blocking.BlockRelations(ctx, actor, author, authorUID)
	switch {
	case err != nil:
		return 0, "弹幕发送失败，检查视频是否被屏蔽失败"
	case byOther:
		return 0, "弹幕发送失败，用户被其他用户屏蔽"
	case blocked:
		return 0, "弹幕发送失败，用户已屏蔽上传者"
	}
	return uid, ""
}

type Input struct {
	VideoID  *float64
	Time     *float64
	Text     string
	Color    string
	FontSize string
	Mode     string
	Rainbow  *bool
}
type Result struct {
	Success bool
	Message string
	Danmaku any
}

package discussion

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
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
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Store interface {
	CreateComment(context.Context, string, int64, float64, string) (map[string]any, error)
	RemoveComment(context.Context, string, int64, float64, string, bool) error
	Vote(context.Context, int64, int64, string, string, bool, bool) (bool, error)
}
type Reader interface {
	Comments(context.Context, int64, int64, int64, string, string) ([]map[string]any, int64, error)
}
type Service struct {
	Admission  admission.Policy
	Store      Store
	Read       Reader
	Accounts   Accounts
	Videos     Videos
	Blocking   Blocking
	Validation Validator
}

func (s Service) mayPost(ctx context.Context, id float64, actor string) (int64, string) {
	_, uid, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: actor}, "")
	if err != nil || uid <= 0 {
		return 0, "评论发送失败，获取发送者 UID 失败。"
	}
	author, err := s.Videos.PostingAuthor(ctx, id)
	if err != nil {
		return 0, "评论发送失败，检查视频是否被屏蔽失败"
	}
	_, authorUID, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: author}, "")
	if err != nil || authorUID <= 0 {
		return 0, "评论发送失败，检查视频是否被屏蔽失败"
	}
	blocked, byOther, _, err := s.Blocking.BlockRelations(ctx, actor, author, authorUID)
	switch {
	case err != nil:
		return 0, "评论发送失败，检查视频是否被屏蔽失败"
	case byOther:
		return 0, "评论发送失败，用户被其他用户屏蔽"
	case blocked:
		return 0, "评论发送失败，用户已屏蔽上传者"
	}
	return uid, ""
}

type Validator interface{ ValidDTO(any, ...string) bool }
type Input struct {
	VideoID *float64 `validate:"required"`
	Text    string   `validate:"required"`
	ID      string
	Route   string `validate:"required"`
}
type Result struct {
	Success           bool
	Message           string
	VideoComment      map[string]any
	VideoCommentList  *[]map[string]any
	VideoCommentCount *int64
}

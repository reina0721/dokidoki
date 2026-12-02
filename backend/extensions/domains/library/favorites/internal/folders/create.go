package folders

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"go.mongodb.org/mongo-driver/v2/bson"
	"unicode/utf16"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Result  any    `json:"result,omitempty"`
}

type Accounts interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Folders interface {
	CreateFavorites(context.Context, bson.M) (bson.M, error)
	ListFavorites(context.Context, int64) ([]map[string]any, error)
}
type Service struct {
	Clock    clock.Source
	Policy   admission.Policy
	Store    Folders
	Accounts Accounts
}

func (s Service) signed(ctx context.Context, uid int64, token string) bool {
	ok, err := s.Accounts.ValidSession(ctx, Subject{UID: &uid}, token)
	return err == nil && ok
}
func (s Service) CreateFolder(ctx context.Context, uid int64, token string, fields map[string]any) Reply {
	title, _ := fields["favoritesTitle"].(string)
	if title == "" || len(utf16.Encode([]rune(title))) >= 200 {
		return Reply{Message: "创建收藏夹失败，数据校验失败"}
	}
	if !s.signed(ctx, uid, token) {
		return Reply{Message: "创建收藏夹失败，用户校验失败"}
	}
	now := clock.Now(s.Clock).UnixMilli()
	doc := bson.M{"_id": bson.NewObjectID(), "__v": 0, "creator": uid, "editor": bson.A{}, "favoritesTitle": title, "favoritesVisibility": -1, "favoritesCreateDateTime": now, "createDateTime": now, "editDateTime": now}
	for _, key := range []string{"favoritesCover", "favoritesBio"} {
		if v, ok := fields[key]; ok {
			if _, ok := v.(string); v != nil && !ok {
				return Reply{Message: "创建收藏夹失败，数据存储时出错"}
			}
			doc[key] = v
		}
	}
	if v := fields["favoritesVisibility"]; v != nil {
		n, ok := v.(float64)
		if !ok {
			return Reply{Message: "创建收藏夹失败，数据存储时出错"}
		}
		doc["favoritesVisibility"] = n
	}
	if !admission.AllowOrigin(ctx, s.Policy, admission.Guarded) {
		return Reply{Message: "创建收藏夹失败，用户校验失败"}
	}
	row, err := s.Store.CreateFavorites(ctx, doc)
	if err != nil {
		return Reply{Message: "创建收藏夹失败，数据存储时出错"}
	}
	return Reply{true, "创建收藏夹成功", row}
}

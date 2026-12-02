package httpapi

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type FeedGroupAction string

const (
	GroupCreate      FeedGroupAction = "createFeedGroup"
	GroupAdd         FeedGroupAction = "addNewUid2FeedGroup"
	GroupRemove      FeedGroupAction = "removeUidFromFeedGroup"
	GroupDelete      FeedGroupAction = "deleteFeedGroup"
	GroupCover       FeedGroupAction = "getFeedGroupCoverUploadSignedUrl"
	GroupEdit        FeedGroupAction = "createOrEditFeedGroupInfo"
	GroupApprove     FeedGroupAction = "administratorApproveFeedGroupInfoChange"
	GroupAdminDelete FeedGroupAction = "administratorDeleteFeedGroup"
	GroupList        FeedGroupAction = "getFeedGroupList"
)

func (a FeedGroupAction) text() string {
	switch a {
	case GroupCreate:
		return "创建动态分组"
	case GroupAdd:
		return "向一个动态分组中添加新的 UID"
	case GroupRemove:
		return "从一个动态分组中移除 UID"
	case GroupDelete:
		return "删除动态分组"
	case GroupCover:
		return "获取用于上传动态分组封面图的预签名 URL"
	case GroupEdit:
		return "创建或更新动态分组信息"
	case GroupApprove:
		return "管理员通过动态分组信息更新审核"
	case GroupAdminDelete:
		return "管理员删除动态分组"
	case GroupList:
		return "获取动态分组"
	}
	return ""
}

type FeedGroupReply struct {
	outcome  transport.Result
	Success  bool           `json:"success"`
	Message  string         `json:"message"`
	TooMany  *bool          `json:"tooManyUidInOnce,omitempty"`
	Overload *bool          `json:"isOverload,omitempty"`
	Group    map[string]any `json:"feedGroupResult,omitempty"`
	Result   any            `json:"result,omitempty"`
}

func (a FeedGroupAction) Reply(suffix string, ok bool) FeedGroupReply {
	r := FeedGroupReply{Success: ok, Message: a.text() + suffix, outcome: transport.BusinessFailure}
	if ok {
		r.outcome = transport.Succeeded
	}
	if a == GroupCreate || a == GroupAdd || a == GroupRemove {
		r.TooMany = new(bool)
	}
	if a == GroupAdd {
		r.Overload = new(bool)
	}
	return r
}

func (r FeedGroupReply) Completed() FeedGroupReply {
	r.outcome = transport.Succeeded
	return r
}

func (r FeedGroupReply) Failed(err error) FeedGroupReply {
	r.outcome = transport.Failure(err)
	return r
}

func (r FeedGroupReply) write(ctx context.Context, w http.ResponseWriter, codec JSON) {
	transport.ReportResult(ctx, r.outcome)
	codec.Write(w, r)
}
func (a FeedGroupAction) InvalidSession() FeedGroupReply {
	if a == GroupCover {
		return a.Reply(" 失败，用户校验未通过", false)
	}
	return a.Reply("失败，非法用户", false)
}

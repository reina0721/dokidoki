package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

type CreateGroupRequest struct {
	Name       string  `json:"name"`
	Cover      string  `json:"cover"`
	MemberUIDs []int64 `json:"memberUids"`
}

type UpdateGroupRequest struct {
	Name  transport.Optional[string] `json:"name"`
	Cover transport.Optional[string] `json:"cover"`
}

type AddMembersRequest struct {
	UIDs []int64 `json:"uids"`
}

type GroupData struct {
	GroupID        string   `json:"groupId"`
	OwnerAccountID string   `json:"ownerAccountId,omitempty"`
	Name           string   `json:"name"`
	Cover          string   `json:"cover,omitempty"`
	MemberIDs      []string `json:"memberIds"`
	PendingReview  bool     `json:"pendingReview,omitempty"`
	CreatedAt      string   `json:"createdAt,omitempty"`
	UpdatedAt      string   `json:"updatedAt,omitempty"`
}

type AdminRejectGroupRequest struct {
	ClearCover *bool  `json:"clearCover,omitempty"`
	ResetName  *bool  `json:"resetName,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type UploadGrantData struct {
	UploadURL string `json:"uploadUrl"`
	AssetKey  string `json:"assetKey"`
	ExpiresAt string `json:"expiresAt"`
}

type ApprovalData struct {
	GroupID  string `json:"groupId"`
	Approved bool   `json:"approved"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toGroupData(g api.Group) GroupData {
	members := g.MemberIDs
	if members == nil {
		members = []string{}
	}
	return GroupData{
		GroupID:        g.GroupID,
		OwnerAccountID: g.OwnerID,
		Name:           g.Name,
		Cover:          g.Cover,
		MemberIDs:      members,
		PendingReview:  g.PendingReview,
		CreatedAt:      formatMillis(g.CreatedAt),
		UpdatedAt:      formatMillis(g.UpdatedAt),
	}
}

package httpapi

type DTOValidator interface{ ValidDTO(any, ...string) bool }
type FeedGroupInput struct {
	ID           string    `json:"feedGroupUuid" validate:"required"`
	Name         string    `json:"feedGroupName" validate:"required"`
	InitialIDs   []float64 `json:"withUidList" validate:"dive,uid"`
	MemberIDs    []float64 `json:"uidList" validate:"dive,uid"`
	InitialCover string    `json:"withCustomCoverUrl"`
	Cover        string    `json:"feedGroupCustomCoverUrl"`
}

func (in FeedGroupInput) Valid(a FeedGroupAction, validation DTOValidator) bool {
	switch a {
	case GroupList, GroupCover:
		return true
	case GroupCreate:
		return validation.ValidDTO(in, "Name", "InitialIDs")
	case GroupAdd, GroupRemove:
		return validation.ValidDTO(in, "ID", "MemberIDs")
	default:
		return in.ID != ""
	}
}

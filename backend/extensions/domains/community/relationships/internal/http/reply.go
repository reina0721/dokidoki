package http

type FeedReply struct {
	Success        bool   `json:"success"`
	Message        string `json:"message"`
	FollowingCount *int64 `json:"followingCount,omitempty"`
	FollowerCount  *int64 `json:"followerCount,omitempty"`
	TotalCount     *int64 `json:"totalCount,omitempty"`
	Result         any    `json:"result,omitempty"`
}

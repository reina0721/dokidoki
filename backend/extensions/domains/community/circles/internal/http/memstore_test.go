package httpapi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
)

// memStore is a pure in-memory api.Store double used to test internal/http without storage driver imports.
type memStore struct {
	mu           sync.Mutex
	seq          int
	circles      map[string]api.Circle
	members      map[string]api.Member
	joinReqs     map[string]api.JoinRequest
	invites      map[string]api.Invite
	flairs       map[string]api.Flair
	posts        map[string]api.CirclePost
	removedPosts map[string]api.CirclePost
	bans         map[string]api.CircleBan
	modLogs      []api.ModLog
	checkins     map[string]api.CheckinRecord
}

func newMemStore() *memStore {
	return &memStore{
		circles:      map[string]api.Circle{},
		members:      map[string]api.Member{},
		joinReqs:     map[string]api.JoinRequest{},
		invites:      map[string]api.Invite{},
		flairs:       map[string]api.Flair{},
		posts:        map[string]api.CirclePost{},
		removedPosts: map[string]api.CirclePost{},
		bans:         map[string]api.CircleBan{},
		checkins:     map[string]api.CheckinRecord{},
	}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%04d", prefix, m.seq)
}

func (m *memStore) appendLogLocked(in api.ModLogInput) {
	m.modLogs = append(m.modLogs, api.ModLog{
		LogID:          m.nextID("log"),
		CircleID:       in.CircleID,
		ActorAccountID: in.ActorAccountID,
		ActorUID:       in.ActorUID,
		Action:         in.Action,
		TargetType:     in.TargetType,
		TargetID:       in.TargetID,
		TargetUID:      in.TargetUID,
		Reason:         in.Reason,
		Detail:         in.Detail,
		CreatedAt:      in.Now,
	})
}

func (m *memStore) CreateCircle(_ context.Context, in api.CreateCircleInput) (api.Circle, api.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var owned int
	for _, c := range m.circles {
		if c.Slug == in.Slug {
			return api.Circle{}, api.Member{}, api.ErrCircleSlugTaken
		}
		if c.OwnerAccountID == in.OwnerAccountID && (c.Status == api.CircleStatusActive || c.Status == api.CircleStatusPending) {
			owned++
		}
	}
	if in.MaxCirclesPerUser > 0 && owned >= in.MaxCirclesPerUser {
		return api.Circle{}, api.Member{}, api.ErrCircleLimitReached
	}
	id := m.nextID("cir")
	ladder := config.EffectiveLadder(in.RankLadder, nil)
	lvl, title := config.ResolveRank(0, ladder)
	c := api.Circle{
		CircleID:          id,
		Slug:              in.Slug,
		Name:              in.Name,
		Description:       in.Description,
		Category:          in.Category,
		Icon:              in.Icon,
		Banner:            in.Banner,
		Rules:             in.Rules,
		JoinMode:          in.JoinMode,
		QuizQuestions:     slices.Clone(in.QuizQuestions),
		QuizPassScore:     in.QuizPassScore,
		ApplicationPrompt: in.ApplicationPrompt,
		RankLadder:        ladder,
		Status:            in.Status,
		OwnerAccountID:    in.OwnerAccountID,
		OwnerUID:          in.OwnerUID,
		MemberCount:       1,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	mem := api.Member{
		CircleID:  id,
		AccountID: in.OwnerAccountID,
		UID:       in.OwnerUID,
		Role:      api.RoleOwner,
		RankLevel: lvl,
		RankTitle: title,
		JoinedAt:  in.Now,
		UpdatedAt: in.Now,
	}
	m.circles[id] = c
	m.members[id+":"+in.OwnerAccountID] = mem
	return c, mem, nil
}

func (m *memStore) GetCircle(_ context.Context, idOrSlug string) (api.Circle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.circles[idOrSlug]; ok {
		return c, nil
	}
	for _, c := range m.circles {
		if c.Slug == idOrSlug {
			return c, nil
		}
	}
	return api.Circle{}, api.ErrCircleNotFound
}

func (m *memStore) BatchGetCircles(_ context.Context, ids []string) (map[string]api.Circle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]api.Circle, len(ids))
	for _, id := range ids {
		if c, ok := m.circles[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (m *memStore) ListCircles(_ context.Context, q api.ListCirclesQuery) ([]api.Circle, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Circle
	ql := strings.ToLower(q.Query)
	for _, c := range m.circles {
		if c.Status != api.CircleStatusActive || c.JoinMode == api.JoinModeInvitePrivate {
			continue
		}
		if q.Category != "" && c.Category != q.Category {
			continue
		}
		if ql != "" && !strings.Contains(strings.ToLower(c.Name+" "+c.Description+" "+c.Slug), ql) {
			continue
		}
		rows = append(rows, c)
	}
	sort.Slice(rows, func(i, j int) bool {
		if q.Sort == api.CircleSortLatest {
			if rows[i].CreatedAt != rows[j].CreatedAt {
				return rows[i].CreatedAt > rows[j].CreatedAt
			}
			return rows[i].CircleID > rows[j].CircleID
		}
		if rows[i].MemberCount != rows[j].MemberCount {
			return rows[i].MemberCount > rows[j].MemberCount
		}
		return rows[i].CreatedAt > rows[j].CreatedAt
	})
	return paginateSlice(rows, q.Page, q.PageSize), int64(len(rows)), nil
}

func (m *memStore) UpdateCircle(_ context.Context, in api.UpdateCircleInput) (api.Circle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.circles[in.CircleID]
	if !ok {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if in.Name != nil {
		c.Name = *in.Name
	}
	if in.Description != nil {
		c.Description = *in.Description
	}
	if in.Category != nil {
		c.Category = *in.Category
	}
	if in.Icon != nil {
		c.Icon = *in.Icon
	}
	if in.Banner != nil {
		c.Banner = *in.Banner
	}
	if in.Rules != nil {
		c.Rules = *in.Rules
	}
	if in.JoinMode != nil {
		c.JoinMode = *in.JoinMode
	}
	if in.QuizQuestionsSet {
		c.QuizQuestions = slices.Clone(in.QuizQuestions)
	}
	if in.QuizPassScore != nil {
		c.QuizPassScore = *in.QuizPassScore
	}
	if in.ApplicationPrompt != nil {
		c.ApplicationPrompt = *in.ApplicationPrompt
	}
	c.UpdatedAt = in.Now
	m.circles[c.CircleID] = c
	return c, nil
}

func (m *memStore) ListPendingCircles(_ context.Context, page, pageSize int) ([]api.Circle, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Circle
	for _, c := range m.circles {
		if c.Status == api.CircleStatusPending {
			rows = append(rows, c)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CreatedAt < rows[j].CreatedAt })
	return paginateSlice(rows, page, pageSize), int64(len(rows)), nil
}

func (m *memStore) ListAdminCircles(_ context.Context, q api.AdminListCirclesQuery) ([]api.Circle, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Circle
	ql := strings.ToLower(q.Query)
	for _, c := range m.circles {
		if q.Status != "" && q.Status != "all" && c.Status != q.Status {
			continue
		}
		if q.Category != "" && c.Category != q.Category {
			continue
		}
		if ql != "" && !strings.Contains(strings.ToLower(c.Name+" "+c.Description+" "+c.Slug), ql) {
			continue
		}
		rows = append(rows, c)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CreatedAt != rows[j].CreatedAt {
			return rows[i].CreatedAt > rows[j].CreatedAt
		}
		return rows[i].CircleID > rows[j].CircleID
	})
	return paginateSlice(rows, q.Page, q.PageSize), int64(len(rows)), nil
}

func (m *memStore) AdminUpdateCircle(_ context.Context, in api.AdminUpdateCircleInput) (api.Circle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.circles[in.CircleID]
	if !ok {
		for _, cand := range m.circles {
			if cand.Slug == in.CircleID {
				c = cand
				ok = true
				break
			}
		}
	}
	if !ok {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if in.Status != nil {
		c.Status = *in.Status
		if c.Status == api.CircleStatusActive && in.RejectReason == nil {
			c.RejectReason = ""
		}
	}
	if in.RejectReason != nil {
		c.RejectReason = *in.RejectReason
	}
	if in.OwnerAccountID != nil && *in.OwnerAccountID != "" && *in.OwnerAccountID != c.OwnerAccountID {
		oldKey := c.CircleID + ":" + c.OwnerAccountID
		if oldMem, exists := m.members[oldKey]; exists {
			oldMem.Role = api.RoleAdmin
			m.members[oldKey] = oldMem
		}
		newKey := c.CircleID + ":" + *in.OwnerAccountID
		var newUID int64
		if in.OwnerUID != nil {
			newUID = *in.OwnerUID
		}
		if newMem, exists := m.members[newKey]; exists {
			newMem.Role = api.RoleOwner
			newMem.UID = newUID
			m.members[newKey] = newMem
		} else {
			m.members[newKey] = api.Member{
				CircleID: c.CircleID, AccountID: *in.OwnerAccountID, UID: newUID, Role: api.RoleOwner, JoinedAt: in.Now, UpdatedAt: in.Now,
			}
			c.MemberCount++
		}
		c.OwnerAccountID = *in.OwnerAccountID
		c.OwnerUID = newUID
	}
	c.UpdatedAt = in.Now
	m.circles[c.CircleID] = c
	return c, nil
}

func (m *memStore) ApproveCircle(_ context.Context, circleID string, now int64) (api.Circle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.circles[circleID]
	if !ok {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if c.Status == api.CircleStatusActive {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	c.Status = api.CircleStatusActive
	c.RejectReason = ""
	c.UpdatedAt = now
	m.circles[circleID] = c
	return c, nil
}

func (m *memStore) RejectCircle(_ context.Context, circleID, reason string, now int64) (api.Circle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.circles[circleID]
	if !ok {
		return api.Circle{}, api.ErrCircleNotFound
	}
	if c.Status != api.CircleStatusPending {
		return api.Circle{}, api.ErrAlreadyReviewed
	}
	c.Status = api.CircleStatusRejected
	c.RejectReason = reason
	c.UpdatedAt = now
	m.circles[circleID] = c
	return c, nil
}

func (m *memStore) GetMember(_ context.Context, circleID, accountID string) (api.Member, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.members[circleID+":"+accountID]
	return mem, ok, nil
}

func (m *memStore) GetMemberByUID(_ context.Context, circleID string, uid int64) (api.Member, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, mem := range m.members {
		if mem.CircleID == circleID && mem.UID == uid {
			return mem, true, nil
		}
	}
	return api.Member{}, false, nil
}

func (m *memStore) ListMyCircles(_ context.Context, accountID string, page, pageSize int) ([]api.MyCircleItem, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.MyCircleItem
	for _, mem := range m.members {
		if mem.AccountID == accountID {
			if c, ok := m.circles[mem.CircleID]; ok {
				rows = append(rows, api.MyCircleItem{Circle: c, Membership: mem})
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Membership.JoinedAt > rows[j].Membership.JoinedAt })
	return paginateSlice(rows, page, pageSize), int64(len(rows)), nil
}

func (m *memStore) JoinDirect(_ context.Context, circleID, accountID string, uid int64, ladder []api.RankTier, now int64) (api.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := circleID + ":" + accountID
	if _, exists := m.members[k]; exists {
		return api.Member{}, api.ErrAlreadyMember
	}
	lvl, title := config.ResolveRank(0, ladder)
	mem := api.Member{
		CircleID: circleID, AccountID: accountID, UID: uid, Role: api.RoleMember,
		RankLevel: lvl, RankTitle: title, JoinedAt: now, UpdatedAt: now,
	}
	m.members[k] = mem
	c := m.circles[circleID]
	c.MemberCount++
	m.circles[circleID] = c
	return mem, nil
}

func (m *memStore) RedeemInviteAndJoin(_ context.Context, circleID, code, accountID string, uid int64, ladder []api.RankTier, now int64) (api.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := circleID + ":" + accountID
	if _, exists := m.members[k]; exists {
		return api.Member{}, api.ErrAlreadyMember
	}
	var matchedKey string
	var inv api.Invite
	for ik, candidate := range m.invites {
		if candidate.CircleID == circleID && candidate.Code == code {
			matchedKey = ik
			inv = candidate
			break
		}
	}
	if matchedKey == "" || inv.Revoked || (inv.ExpiresAt > 0 && inv.ExpiresAt <= now) || (inv.MaxUses > 0 && inv.UsedCount >= inv.MaxUses) {
		return api.Member{}, api.ErrInvalidInvite
	}
	inv.UsedCount++
	m.invites[matchedKey] = inv
	lvl, title := config.ResolveRank(0, ladder)
	mem := api.Member{
		CircleID: circleID, AccountID: accountID, UID: uid, Role: api.RoleMember,
		RankLevel: lvl, RankTitle: title, JoinedAt: now, UpdatedAt: now,
	}
	m.members[k] = mem
	c := m.circles[circleID]
	c.MemberCount++
	m.circles[circleID] = c
	return mem, nil
}

func (m *memStore) LeaveCircle(_ context.Context, circleID, accountID string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := circleID + ":" + accountID
	mem, ok := m.members[k]
	if !ok {
		return api.ErrNotMember
	}
	if mem.Role == api.RoleOwner {
		return api.ErrOwnerCannotLeave
	}
	delete(m.members, k)
	c := m.circles[circleID]
	if c.MemberCount > 0 {
		c.MemberCount--
	}
	c.UpdatedAt = now
	m.circles[circleID] = c
	return nil
}

func (m *memStore) CreateJoinRequest(_ context.Context, in api.CreateJoinRequestInput) (api.JoinRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.joinReqs {
		if r.CircleID == in.CircleID && r.AccountID == in.AccountID && r.Status == api.JoinRequestPending {
			return api.JoinRequest{}, api.ErrJoinRequestPending
		}
	}
	req := api.JoinRequest{
		RequestID: m.nextID("req"),
		CircleID:  in.CircleID,
		AccountID: in.AccountID,
		UID:       in.UID,
		Message:   in.Message,
		Status:    api.JoinRequestPending,
		CreatedAt: in.Now,
	}
	m.joinReqs[req.RequestID] = req
	return req, nil
}

func (m *memStore) ListJoinRequests(_ context.Context, circleID, status string, page, pageSize int) ([]api.JoinRequest, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.JoinRequest
	for _, r := range m.joinReqs {
		if r.CircleID != circleID {
			continue
		}
		if status != "" && status != "all" && r.Status != status {
			continue
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CreatedAt > rows[j].CreatedAt })
	return paginateSlice(rows, page, pageSize), int64(len(rows)), nil
}

func (m *memStore) ApproveJoinRequest(_ context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, ladder []api.RankTier, now int64) (api.JoinRequest, api.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	req, ok := m.joinReqs[requestID]
	if !ok || req.CircleID != circleID {
		return api.JoinRequest{}, api.Member{}, api.ErrJoinRequestNotFound
	}
	if req.Status != api.JoinRequestPending {
		return api.JoinRequest{}, api.Member{}, api.ErrJoinRequestReviewed
	}
	req.Status = api.JoinRequestApproved
	req.ReviewNote = note
	req.ReviewerAccountID = reviewerAccountID
	req.ReviewedAt = now
	m.joinReqs[requestID] = req
	lvl, title := config.ResolveRank(0, ladder)
	mem := api.Member{
		CircleID: circleID, AccountID: req.AccountID, UID: req.UID, Role: api.RoleMember,
		RankLevel: lvl, RankTitle: title, JoinedAt: now, UpdatedAt: now,
	}
	k := circleID + ":" + req.AccountID
	if _, exists := m.members[k]; !exists {
		m.members[k] = mem
		c := m.circles[circleID]
		c.MemberCount++
		m.circles[circleID] = c
	} else {
		mem = m.members[k]
	}
	m.appendLogLocked(api.ModLogInput{
		CircleID: circleID, ActorAccountID: reviewerAccountID, ActorUID: reviewerUID,
		Action: api.ModActionJoinApprove, TargetType: "join_request", TargetID: requestID, TargetUID: req.UID, Reason: note, Now: now,
	})
	return req, mem, nil
}

func (m *memStore) RejectJoinRequest(_ context.Context, circleID, requestID, reviewerAccountID string, reviewerUID int64, note string, now int64) (api.JoinRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	req, ok := m.joinReqs[requestID]
	if !ok || req.CircleID != circleID {
		return api.JoinRequest{}, api.ErrJoinRequestNotFound
	}
	if req.Status != api.JoinRequestPending {
		return api.JoinRequest{}, api.ErrJoinRequestReviewed
	}
	req.Status = api.JoinRequestRejected
	req.ReviewNote = note
	req.ReviewerAccountID = reviewerAccountID
	req.ReviewedAt = now
	m.joinReqs[requestID] = req
	m.appendLogLocked(api.ModLogInput{
		CircleID: circleID, ActorAccountID: reviewerAccountID, ActorUID: reviewerUID,
		Action: api.ModActionJoinReject, TargetType: "join_request", TargetID: requestID, TargetUID: req.UID, Reason: note, Now: now,
	})
	return req, nil
}

func (m *memStore) CreateInvite(_ context.Context, in api.CreateInviteInput) (api.Invite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID("inv")
	inv := api.Invite{
		InviteID: id, CircleID: in.CircleID, Code: strings.ToUpper("CODE" + id[4:]),
		CreatorAccountID: in.CreatorAccountID, CreatorUID: in.CreatorUID,
		Note: in.Note, MaxUses: in.MaxUses, ExpiresAt: in.ExpiresAt, CreatedAt: in.Now,
	}
	m.invites[id] = inv
	return inv, nil
}

func (m *memStore) UpdateMemberRole(_ context.Context, circleID string, targetUID int64, newRole, actorAccountID string, actorUID int64, reason string, now int64) (api.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var targetKey string
	var target api.Member
	for k, mem := range m.members {
		if mem.CircleID == circleID && mem.UID == targetUID {
			targetKey = k
			target = mem
			break
		}
	}
	if targetKey == "" {
		return api.Member{}, api.ErrNotMember
	}
	oldRole := target.Role
	if newRole == api.RoleOwner {
		actorKey := circleID + ":" + actorAccountID
		actor := m.members[actorKey]
		actor.Role = api.RoleAdmin
		m.members[actorKey] = actor
		c := m.circles[circleID]
		c.OwnerAccountID = target.AccountID
		c.OwnerUID = target.UID
		m.circles[circleID] = c
	}
	target.Role = newRole
	target.UpdatedAt = now
	m.members[targetKey] = target
	m.appendLogLocked(api.ModLogInput{
		CircleID: circleID, ActorAccountID: actorAccountID, ActorUID: actorUID,
		Action: api.ModActionRoleChange, TargetType: "member", TargetID: target.AccountID, TargetUID: target.UID,
		Reason: reason, Detail: oldRole + " -> " + newRole, Now: now,
	})
	return target, nil
}

func (m *memStore) CreateFlair(_ context.Context, in api.CreateFlairInput) (api.Flair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cnt := 0
	for _, f := range m.flairs {
		if f.CircleID == in.CircleID {
			cnt++
		}
	}
	if in.MaxFlairsPerCircle > 0 && cnt >= in.MaxFlairsPerCircle {
		return api.Flair{}, api.ErrFlairLimitReached
	}
	f := api.Flair{
		FlairID: m.nextID("flr"), CircleID: in.CircleID, Name: in.Name,
		Description: in.Description, Color: in.Color, SortOrder: in.SortOrder,
		TemplateFields: slices.Clone(in.TemplateFields), CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.flairs[f.FlairID] = f
	return f, nil
}

func (m *memStore) GetFlair(_ context.Context, circleID, flairID string) (api.Flair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.flairs[flairID]
	if !ok || f.CircleID != circleID {
		return api.Flair{}, api.ErrFlairNotFound
	}
	return f, nil
}

func (m *memStore) ListFlairs(_ context.Context, circleID string) ([]api.Flair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Flair
	for _, f := range m.flairs {
		if f.CircleID == circleID {
			rows = append(rows, f)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SortOrder != rows[j].SortOrder {
			return rows[i].SortOrder < rows[j].SortOrder
		}
		return rows[i].CreatedAt < rows[j].CreatedAt
	})
	return rows, nil
}

func (m *memStore) UpdateFlair(_ context.Context, in api.UpdateFlairInput) (api.Flair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.flairs[in.FlairID]
	if !ok || f.CircleID != in.CircleID {
		return api.Flair{}, api.ErrFlairNotFound
	}
	if in.Name != nil {
		f.Name = *in.Name
	}
	if in.Description != nil {
		f.Description = *in.Description
	}
	if in.Color != nil {
		f.Color = *in.Color
	}
	if in.SortOrder != nil {
		f.SortOrder = *in.SortOrder
	}
	if in.TemplateFieldsSet {
		f.TemplateFields = slices.Clone(in.TemplateFields)
	}
	f.UpdatedAt = in.Now
	m.flairs[f.FlairID] = f
	return f, nil
}

func (m *memStore) DeleteFlair(_ context.Context, circleID, flairID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.flairs[flairID]
	if !ok || f.CircleID != circleID {
		return api.ErrFlairNotFound
	}
	delete(m.flairs, flairID)
	return nil
}

func (m *memStore) CreatePost(_ context.Context, in api.CreatePostInput) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	status := in.Status
	if status == "" {
		status = api.PostStatusActive
	}
	p := api.CirclePost{
		PostID: m.nextID("pst"), CircleID: in.CircleID, FlairID: in.FlairID,
		AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID,
		Title: in.Title, Body: in.Body, TemplateValues: maps.Clone(in.TemplateValues),
		MediaKeys: slices.Clone(in.MediaKeys), TagIDs: slices.Clone(in.TagIDs), Status: status, Flagged: in.Flagged,
		HotScore: in.HotScore, IPRegion: in.IPRegion,
		LastRepliedAt: in.Now, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	if p.TemplateValues == nil {
		p.TemplateValues = map[string]string{}
	}
	if p.MediaKeys == nil {
		p.MediaKeys = []string{}
	}
	if p.TagIDs == nil {
		p.TagIDs = []int64{}
	}
	m.posts[p.PostID] = p
	if status == api.PostStatusActive {
		c := m.circles[in.CircleID]
		c.PostCount++
		m.circles[in.CircleID] = c
	}
	return p, nil
}

func (m *memStore) GetPost(_ context.Context, postID string) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	return p, nil
}

func (m *memStore) BatchGetPosts(_ context.Context, ids []string) (map[string]api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]api.CirclePost, len(ids))
	for _, id := range ids {
		if p, ok := m.posts[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (m *memStore) ListPosts(_ context.Context, q api.ListPostsQuery) ([]api.CirclePost, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.CirclePost
	ql := strings.ToLower(q.Query)
	for _, p := range m.posts {
		if p.CircleID != q.CircleID || p.Status != api.PostStatusActive {
			continue
		}
		if q.FlairID != "" && p.FlairID != q.FlairID {
			continue
		}
		if q.EssenceOnly && !p.Essence {
			continue
		}
		if q.EssenceCategory != "" && p.EssenceCategory != q.EssenceCategory {
			continue
		}
		if ql != "" && !strings.Contains(strings.ToLower(p.Title+" "+p.Body), ql) {
			continue
		}
		if len(q.ExcludedAuthors) > 0 && slices.Contains(q.ExcludedAuthors, p.AuthorAccountID) {
			continue
		}
		if len(q.ExcludedTagIDs) > 0 && slices.ContainsFunc(p.TagIDs, func(id int64) bool { return slices.Contains(q.ExcludedTagIDs, id) }) {
			continue
		}
		rows = append(rows, p)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Pinned != rows[j].Pinned {
			return rows[i].Pinned
		}
		switch q.Sort {
		case api.PostSortLatest:
			if rows[i].CreatedAt != rows[j].CreatedAt {
				return rows[i].CreatedAt > rows[j].CreatedAt
			}
		case api.PostSortHot:
			if rows[i].HotScore != rows[j].HotScore {
				return rows[i].HotScore > rows[j].HotScore
			}
		default:
			if rows[i].LastRepliedAt != rows[j].LastRepliedAt {
				return rows[i].LastRepliedAt > rows[j].LastRepliedAt
			}
		}
		return rows[i].PostID > rows[j].PostID
	})
	return paginateSlice(rows, q.Page, q.PageSize), int64(len(rows)), nil
}

func (m *memStore) ListEssence(ctx context.Context, q api.ListPostsQuery) (api.EssenceListing, error) {
	q.EssenceOnly = true
	if q.Sort == "" {
		q.Sort = api.PostSortLatest
	}
	posts, total, err := m.ListPosts(ctx, q)
	if err != nil {
		return api.EssenceListing{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	catSet := map[string]struct{}{}
	for _, p := range m.posts {
		if p.CircleID == q.CircleID && p.Status == api.PostStatusActive && p.Essence && p.EssenceCategory != "" {
			catSet[p.EssenceCategory] = struct{}{}
		}
	}
	cats := make([]string, 0, len(catSet))
	for c := range catSet {
		cats = append(cats, c)
	}
	slices.Sort(cats)
	return api.EssenceListing{Posts: posts, Total: total, Categories: cats}, nil
}

func (m *memStore) UpdatePost(_ context.Context, in api.UpdatePostInput) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[in.PostID]
	if !ok {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	if p.AuthorAccountID != in.ActorAccountID {
		return api.CirclePost{}, api.ErrForbidden
	}
	if in.FlairID != nil {
		p.FlairID = *in.FlairID
	}
	if in.Title != nil {
		p.Title = *in.Title
	}
	if in.Body != nil {
		p.Body = *in.Body
	}
	if in.TemplateValuesSet {
		p.TemplateValues = maps.Clone(in.TemplateValues)
	}
	if in.MediaKeysSet {
		p.MediaKeys = slices.Clone(in.MediaKeys)
	}
	if in.TagIDsSet {
		p.TagIDs = slices.Clone(in.TagIDs)
	}
	if in.Flagged != nil {
		p.Flagged = *in.Flagged
	}
	p.UpdatedAt = in.Now
	m.posts[p.PostID] = p
	return p, nil
}

func (m *memStore) DeletePostByAuthor(_ context.Context, postID, actorAccountID string, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok {
		return api.ErrPostNotFound
	}
	if p.AuthorAccountID != actorAccountID {
		return api.ErrForbidden
	}
	m.removedPosts[postID] = p
	delete(m.posts, postID)
	c := m.circles[p.CircleID]
	if c.PostCount > 0 {
		c.PostCount--
	}
	m.circles[p.CircleID] = c
	return nil
}

func (m *memStore) BumpLastReplied(_ context.Context, postID string, replyDelta int64, repliedAt int64, hotGravity float64) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok || p.Status != api.PostStatusActive {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	if p.Locked {
		return api.CirclePost{}, api.ErrPostLocked
	}
	p.ReplyCount = max(int64(0), p.ReplyCount+replyDelta)
	p.LastRepliedAt = max(p.LastRepliedAt, repliedAt)
	p.HotScore = template.ComputeHotScore(p.ReplyCount, p.LikeCount, p.CreatedAt, hotGravity)
	p.UpdatedAt = repliedAt
	m.posts[postID] = p
	return p, nil
}

func (m *memStore) SetPostPinned(_ context.Context, postID string, pinned bool, actorAccountID string, actorUID int64, reason string, now int64) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	p.Pinned = pinned
	p.UpdatedAt = now
	m.posts[postID] = p
	act := api.ModActionPin
	if !pinned {
		act = api.ModActionUnpin
	}
	m.appendLogLocked(api.ModLogInput{
		CircleID: p.CircleID, ActorAccountID: actorAccountID, ActorUID: actorUID,
		Action: act, TargetType: "post", TargetID: p.PostID, TargetUID: p.AuthorUID, Reason: reason, Now: now,
	})
	return p, nil
}

func (m *memStore) SetPostEssence(_ context.Context, postID string, essence bool, category, actorAccountID string, actorUID int64, reason string, now int64) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	p.Essence = essence
	if essence {
		p.EssenceCategory = category
	} else {
		p.EssenceCategory = ""
	}
	p.UpdatedAt = now
	m.posts[postID] = p
	act := api.ModActionEssence
	if !essence {
		act = api.ModActionUnessence
	}
	m.appendLogLocked(api.ModLogInput{
		CircleID: p.CircleID, ActorAccountID: actorAccountID, ActorUID: actorUID,
		Action: act, TargetType: "post", TargetID: p.PostID, TargetUID: p.AuthorUID, Reason: reason, Detail: p.EssenceCategory, Now: now,
	})
	return p, nil
}

func (m *memStore) SetPostLocked(_ context.Context, postID string, locked bool, actorAccountID string, actorUID int64, reason string, now int64) (api.CirclePost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	p.Locked = locked
	p.UpdatedAt = now
	m.posts[postID] = p
	act := api.ModActionLock
	if !locked {
		act = api.ModActionUnlock
	}
	m.appendLogLocked(api.ModLogInput{
		CircleID: p.CircleID, ActorAccountID: actorAccountID, ActorUID: actorUID,
		Action: act, TargetType: "post", TargetID: p.PostID, TargetUID: p.AuthorUID, Reason: reason, Now: now,
	})
	return p, nil
}

func (m *memStore) RemovePostByModerator(_ context.Context, postID, actorAccountID string, actorUID int64, reason string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[postID]
	if !ok {
		return api.ErrPostNotFound
	}
	m.removedPosts[postID] = p
	delete(m.posts, postID)
	c := m.circles[p.CircleID]
	if c.PostCount > 0 {
		c.PostCount--
	}
	m.circles[p.CircleID] = c
	m.appendLogLocked(api.ModLogInput{
		CircleID: p.CircleID, ActorAccountID: actorAccountID, ActorUID: actorUID,
		Action: api.ModActionRemovePost, TargetType: "post", TargetID: p.PostID, TargetUID: p.AuthorUID, Reason: reason, Now: now,
	})
	return nil
}

func (m *memStore) UpsertBan(_ context.Context, in api.BanInput) (api.CircleBan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := api.CircleBan{
		BanID: m.nextID("ban"), CircleID: in.CircleID, AccountID: in.TargetAccount, UID: in.TargetUID,
		Kind: in.Kind, Reason: in.Reason, ActorAccountID: in.ActorAccountID, ActorUID: in.ActorUID,
		ExpiresAt: in.ExpiresAt, CreatedAt: in.Now,
	}
	m.bans[in.CircleID+":"+in.TargetAccount] = b
	if in.Kind == api.BanKindBan {
		if _, existed := m.members[in.CircleID+":"+in.TargetAccount]; existed {
			delete(m.members, in.CircleID+":"+in.TargetAccount)
			c := m.circles[in.CircleID]
			if c.MemberCount > 0 {
				c.MemberCount--
			}
			m.circles[in.CircleID] = c
		}
	}
	act := api.ModActionMute
	if in.Kind == api.BanKindBan {
		act = api.ModActionBan
	}
	m.appendLogLocked(api.ModLogInput{
		CircleID: in.CircleID, ActorAccountID: in.ActorAccountID, ActorUID: in.ActorUID,
		Action: act, TargetType: "member", TargetID: in.TargetAccount, TargetUID: in.TargetUID, Reason: in.Reason, Now: in.Now,
	})
	return b, nil
}

func (m *memStore) LiftBan(_ context.Context, circleID string, targetUID int64, actorAccountID string, actorUID int64, reason string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, b := range m.bans {
		if b.CircleID == circleID && b.UID == targetUID {
			delete(m.bans, k)
			m.appendLogLocked(api.ModLogInput{
				CircleID: circleID, ActorAccountID: actorAccountID, ActorUID: actorUID,
				Action: api.ModActionUnban, TargetType: "member", TargetID: b.AccountID, TargetUID: b.UID,
				Reason: reason, Detail: b.Kind, Now: now,
			})
			return nil
		}
	}
	return api.ErrBanNotFound
}

func (m *memStore) ListBans(_ context.Context, circleID string, now int64, page, pageSize int) ([]api.CircleBan, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.CircleBan
	for _, b := range m.bans {
		if b.CircleID != circleID {
			continue
		}
		if b.ExpiresAt > 0 && b.ExpiresAt <= now {
			continue
		}
		rows = append(rows, b)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CreatedAt > rows[j].CreatedAt })
	return paginateSlice(rows, page, pageSize), int64(len(rows)), nil
}

func (m *memStore) ActiveBan(_ context.Context, circleID, accountID string, now int64) (api.CircleBan, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.bans[circleID+":"+accountID]
	if !ok || (b.ExpiresAt > 0 && b.ExpiresAt <= now) {
		return api.CircleBan{}, false, nil
	}
	return b, true, nil
}

func (m *memStore) ListModLogs(_ context.Context, circleID string, page, pageSize int) ([]api.ModLog, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.ModLog
	for _, l := range m.modLogs {
		if l.CircleID == circleID {
			rows = append(rows, l)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CreatedAt != rows[j].CreatedAt {
			return rows[i].CreatedAt > rows[j].CreatedAt
		}
		return rows[i].LogID > rows[j].LogID
	})
	return paginateSlice(rows, page, pageSize), int64(len(rows)), nil
}

func (m *memStore) CheckIn(_ context.Context, in api.CheckinInput) (api.CheckinOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.circles[in.CircleID]
	if !ok {
		return api.CheckinOutcome{}, api.ErrCircleNotFound
	}
	mk := in.CircleID + ":" + in.AccountID
	mem, ok := m.members[mk]
	if !ok {
		return api.CheckinOutcome{}, api.ErrNotMember
	}
	ladder := config.EffectiveLadder(c.RankLadder, in.DefaultLadder)
	ck := mk + ":" + in.DayKey
	if _, done := m.checkins[ck]; done || mem.LastCheckinDay == in.DayKey {
		lvl, title := config.ResolveRank(mem.Exp, ladder)
		return api.CheckinOutcome{
			CircleID: in.CircleID, AccountID: in.AccountID, DayKey: in.DayKey,
			AlreadyCheckedIn: true, ExpAwarded: 0, TotalExp: mem.Exp,
			StreakDays: mem.StreakDays, TotalCheckins: mem.TotalCheckins,
			RankLevel: lvl, RankTitle: title, Promoted: false, CheckedInAt: mem.UpdatedAt,
		}, nil
	}
	newStreak := 1
	if mem.LastCheckinDay == in.YesterdayKey && mem.StreakDays > 0 {
		newStreak = mem.StreakDays + 1
	}
	bonusDays := min(max(0, newStreak-1), max(0, in.MaxStreakBonusDays))
	awarded := max(int64(1), in.BaseExp) + int64(bonusDays)*max(int64(0), in.StreakBonusExp)
	oldLevel, _ := config.ResolveRank(mem.Exp, ladder)
	mem.Exp += awarded
	mem.StreakDays = newStreak
	mem.TotalCheckins++
	mem.LastCheckinDay = in.DayKey
	mem.RankLevel, mem.RankTitle = config.ResolveRank(mem.Exp, ladder)
	mem.UpdatedAt = in.Now
	m.members[mk] = mem
	m.checkins[ck] = api.CheckinRecord{
		CircleID: in.CircleID, AccountID: in.AccountID, UID: in.UID,
		DayKey: in.DayKey, ExpAwarded: awarded, StreakDays: newStreak, CreatedAt: in.Now,
	}
	return api.CheckinOutcome{
		CircleID: in.CircleID, AccountID: in.AccountID, DayKey: in.DayKey,
		AlreadyCheckedIn: false, ExpAwarded: awarded, TotalExp: mem.Exp,
		StreakDays: mem.StreakDays, TotalCheckins: mem.TotalCheckins,
		RankLevel: mem.RankLevel, RankTitle: mem.RankTitle,
		Promoted: mem.RankLevel > oldLevel, CheckedInAt: in.Now,
	}, nil
}

func (m *memStore) SetRankLadder(_ context.Context, circleID string, ladder []api.RankTier, now int64) ([]api.RankTier, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.circles[circleID]
	if !ok {
		return nil, api.ErrCircleNotFound
	}
	norm := config.NormalizeRankLadder(ladder)
	c.RankLadder = norm
	c.UpdatedAt = now
	m.circles[circleID] = c
	for k, mem := range m.members {
		if mem.CircleID == circleID {
			mem.RankLevel, mem.RankTitle = config.ResolveRank(mem.Exp, norm)
			m.members[k] = mem
		}
	}
	return norm, nil
}

func (m *memStore) ListSpacePosts(_ context.Context, _ api.SpacePostsQuery) ([]api.CirclePost, bool, error) {
	return nil, false, nil
}
func (m *memStore) CountSpacePosts(_ context.Context, _ api.SpacePostsQuery) (int64, error) {
	return 0, nil
}
func (m *memStore) ListPostsByTagIDs(_ context.Context, q content.TagContentQuery) ([]api.CirclePost, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.CirclePost
	for _, p := range m.posts {
		if p.Status != api.PostStatusActive {
			continue
		}
		c := m.circles[p.CircleID]
		if c.Status != api.CircleStatusActive || c.JoinMode == api.JoinModeInvitePrivate {
			continue
		}
		if slices.ContainsFunc(p.TagIDs, func(id int64) bool { return slices.Contains(q.TagIDs, id) }) {
			rows = append(rows, p)
		}
	}
	return rows, false, nil
}
func (m *memStore) CountPostsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	rows, _, err := m.ListPostsByTagIDs(ctx, content.TagContentQuery{TagIDs: tagIDs})
	return int64(len(rows)), err
}
func (m *memStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (m *memStore) CleanupAccountData(_ context.Context, _ string) error { return nil }
func (m *memStore) ListFeedPosts(_ context.Context, _ content.FeedQuery) ([]content.FeedItem, bool, error) {
	return nil, false, nil
}
func (m *memStore) SearchLocalPosts(_ context.Context, _ content.SearchFallbackQuery) ([]content.SearchItem, error) {
	return nil, nil
}
func (m *memStore) ModerationSnapshot(_ context.Context, postID string) (content.ModerationSnapshot, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.posts[postID]; ok {
		return content.ModerationSnapshot{TargetType: "circle_post", TargetID: p.PostID, Title: p.Title, Status: p.Status}, true, nil
	}
	if p, ok := m.removedPosts[postID]; ok {
		return content.ModerationSnapshot{TargetType: "circle_post", TargetID: p.PostID, Title: p.Title, Status: api.PostStatusRemoved}, true, nil
	}
	return content.ModerationSnapshot{}, false, nil
}
func (m *memStore) ModerationRemove(ctx context.Context, postID, moderatorID, reason string) error {
	return m.RemovePostByModerator(ctx, postID, moderatorID, 0, reason, 1)
}
func (m *memStore) ModerationRestore(_ context.Context, postID, moderatorID, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.removedPosts[postID]
	if !ok {
		return api.ErrPostNotRemoved
	}
	p.Status = api.PostStatusActive
	m.posts[postID] = p
	delete(m.removedPosts, postID)
	m.appendLogLocked(api.ModLogInput{
		CircleID: p.CircleID, ActorAccountID: moderatorID, Action: api.ModActionRestorePost,
		TargetType: "post", TargetID: p.PostID, Reason: reason, Now: 1,
	})
	return nil
}
func (m *memStore) FetchSyndication(_ context.Context, _ string, _ int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error) {
	return content.SyndicationFeedMeta{}, nil, false, nil
}

func paginateSlice[T any](items []T, page, pageSize int) []T {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []T{}
	}
	end := min(len(items), start+pageSize)
	return items[start:end]
}

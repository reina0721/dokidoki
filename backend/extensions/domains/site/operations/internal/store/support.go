package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type supportTicketDoc struct {
	ID           string `store:"id"`
	AccountID    string `store:"accountId"`
	UID          int64  `store:"uid"`
	Category     string `store:"category"`
	Subject      string `store:"subject"`
	Status       string `store:"status"`
	Priority     string `store:"priority"`
	Assignee     string `store:"assignee"`
	MessageCount int    `store:"messageCount"`
	LastReplyAt  int64  `store:"lastReplyAt"`
	CreatedAt    int64  `store:"createdAt"`
	UpdatedAt    int64  `store:"updatedAt"`
	ClosedAt     int64  `store:"closedAt"`
}

type supportTicketMessageDoc struct {
	ID              string `store:"id"`
	TicketID        string `store:"ticketId"`
	AuthorAccountID string `store:"authorAccountId"`
	AuthorUID       int64  `store:"authorUid"`
	AuthorRole      string `store:"authorRole"`
	Body            string `store:"body"`
	InternalNote    bool   `store:"internalNote"`
	CreatedAt       int64  `store:"createdAt"`
}

func toSupportTicketModel(d supportTicketDoc) api.SupportTicket {
	return api.SupportTicket{
		ID:           d.ID,
		AccountID:    d.AccountID,
		UID:          d.UID,
		Category:     d.Category,
		Subject:      d.Subject,
		Status:       d.Status,
		Priority:     d.Priority,
		Assignee:     d.Assignee,
		MessageCount: d.MessageCount,
		LastReplyAt:  d.LastReplyAt,
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
		ClosedAt:     d.ClosedAt,
	}
}

func toSupportTicketMessageModel(d supportTicketMessageDoc) api.SupportTicketMessage {
	return api.SupportTicketMessage{
		ID:              d.ID,
		TicketID:        d.TicketID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		AuthorRole:      d.AuthorRole,
		Body:            d.Body,
		InternalNote:    d.InternalNote,
		CreatedAt:       d.CreatedAt,
	}
}

func (s *OperationsStore) CreateSupportTicket(ctx context.Context, in api.CreateSupportTicketInput) (api.SupportTicket, api.SupportTicketMessage, error) {
	accountID := strings.TrimSpace(in.AccountID)
	category := api.NormalizeSlug(in.Category)
	subject := strings.TrimSpace(in.Subject)
	body := strings.TrimSpace(in.Body)
	priority := api.NormalizeSlug(in.Priority)
	if priority == "" {
		priority = api.TicketPriorityNormal
	}
	if accountID == "" || !api.ValidTicketCategory(category) || !api.ValidTicketPriority(priority) {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
	}
	if subject == "" || utf8.RuneCountInString(subject) > api.MaxTitleRunes {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
	}
	if body == "" || utf8.RuneCountInString(body) > api.MaxTicketBodyRunes {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
	}

	now := s.nowMilli(in.Now)
	cfg := s.settings(ctx)
	dayStart := utcDayStartMillis(now)

	var createdTicket api.SupportTicket
	var createdMsg api.SupportTicketMessage

	err := s.withTx(ctx, func(txCtx context.Context) error {
		ticketCol, err := s.col(colSupportTickets)
		if err != nil {
			return err
		}
		msgCol, err := s.col(colSupportTicketMsgs)
		if err != nil {
			return err
		}

		todayCount, err := ticketCol.Count(txCtx, datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Gte("createdAt", dayStart),
		))
		if err != nil {
			return err
		}
		if int(todayCount) >= cfg.MaxSupportTicketsPerDay {
			return api.ErrSupportDailyLimit
		}

		ticketID, err := newID(now)
		if err != nil {
			return err
		}
		msgID, err := newID(now)
		if err != nil {
			return err
		}

		tDoc := supportTicketDoc{
			ID:           ticketID,
			AccountID:    accountID,
			UID:          in.UID,
			Category:     category,
			Subject:      subject,
			Status:       api.TicketStatusOpen,
			Priority:     priority,
			MessageCount: 1,
			LastReplyAt:  now,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		mDoc := supportTicketMessageDoc{
			ID:              msgID,
			TicketID:        ticketID,
			AuthorAccountID: accountID,
			AuthorUID:       in.UID,
			AuthorRole:      api.TicketAuthorUser,
			Body:            body,
			InternalNote:    false,
			CreatedAt:       now,
		}
		if err := ticketCol.InsertOne(txCtx, tDoc); err != nil {
			return err
		}
		if err := msgCol.InsertOne(txCtx, mDoc); err != nil {
			return err
		}
		createdTicket = toSupportTicketModel(tDoc)
		createdMsg = toSupportTicketMessageModel(mDoc)
		return nil
	})
	if err != nil {
		return api.SupportTicket{}, api.SupportTicketMessage{}, err
	}
	return createdTicket, createdMsg, nil
}

func (s *OperationsStore) ListSupportTickets(ctx context.Context, q api.ListSupportTicketsQuery) ([]api.SupportTicket, int64, error) {
	col, err := s.col(colSupportTickets)
	if err != nil {
		return nil, 0, err
	}
	var conds []datastore.Filter
	if aid := strings.TrimSpace(q.AccountID); aid != "" {
		conds = append(conds, datastore.Eq("accountId", aid))
	}
	if q.UID != nil && *q.UID > 0 {
		conds = append(conds, datastore.Eq("uid", *q.UID))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("subject", kw, true),
			datastore.Contains("id", kw, true),
			datastore.Contains("assignee", kw, true),
		))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		conds = append(conds, datastore.Eq("status", st))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		conds = append(conds, datastore.Eq("category", cat))
	}
	if pri := strings.TrimSpace(q.Priority); pri != "" {
		conds = append(conds, datastore.Eq("priority", pri))
	}
	if asgn := strings.TrimSpace(q.Assignee); asgn != "" {
		conds = append(conds, datastore.Eq("assignee", asgn))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	var docs []supportTicketDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("updatedAt"),
			datastore.Desc("id"),
		},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.SupportTicket, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSupportTicketModel(d))
	}
	return out, total, nil
}

func (s *OperationsStore) GetSupportTicket(ctx context.Context, ticketID string, includeInternal bool) (api.SupportTicket, []api.SupportTicketMessage, error) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return api.SupportTicket{}, nil, api.ErrTicketNotFound
	}
	ticketCol, err := s.col(colSupportTickets)
	if err != nil {
		return api.SupportTicket{}, nil, err
	}
	var tDoc supportTicketDoc
	if err := ticketCol.FindOne(ctx, datastore.Eq("id", ticketID), datastore.FindOneOptions{}, &tDoc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.SupportTicket{}, nil, api.ErrTicketNotFound
		}
		return api.SupportTicket{}, nil, err
	}

	msgCol, err := s.col(colSupportTicketMsgs)
	if err != nil {
		return api.SupportTicket{}, nil, err
	}
	msgFilter := datastore.Eq("ticketId", ticketID)
	if !includeInternal {
		msgFilter = datastore.And(msgFilter, datastore.Ne("internalNote", true))
	}
	var mDocs []supportTicketMessageDoc
	err = msgCol.Find(ctx, msgFilter, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Asc("createdAt"),
			datastore.Asc("id"),
		},
	}, &mDocs)
	if err != nil {
		return api.SupportTicket{}, nil, err
	}
	msgs := make([]api.SupportTicketMessage, 0, len(mDocs))
	for _, m := range mDocs {
		msgs = append(msgs, toSupportTicketMessageModel(m))
	}
	return toSupportTicketModel(tDoc), msgs, nil
}

func (s *OperationsStore) UpdateSupportTicket(ctx context.Context, ticketID string, patch api.UpdateSupportTicketPatch) (api.SupportTicket, error) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return api.SupportTicket{}, api.ErrTicketNotFound
	}
	col, err := s.col(colSupportTickets)
	if err != nil {
		return api.SupportTicket{}, err
	}
	var existing supportTicketDoc
	if err := col.FindOne(ctx, datastore.Eq("id", ticketID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.SupportTicket{}, api.ErrTicketNotFound
		}
		return api.SupportTicket{}, err
	}

	merged := toSupportTicketModel(existing)
	if patch.Assignee != nil {
		merged.Assignee = strings.TrimSpace(*patch.Assignee)
	}
	if patch.Status != nil {
		st := api.NormalizeSlug(*patch.Status)
		if !api.ValidTicketStatus(st) {
			return api.SupportTicket{}, api.ErrInvalidInput
		}
		merged.Status = st
	}
	if patch.Priority != nil {
		pri := api.NormalizeSlug(*patch.Priority)
		if !api.ValidTicketPriority(pri) {
			return api.SupportTicket{}, api.ErrInvalidInput
		}
		merged.Priority = pri
	}
	now := s.nowMilli(patch.UpdatedAt)
	merged.UpdatedAt = now
	if merged.Status == api.TicketStatusClosed {
		if merged.ClosedAt <= 0 {
			merged.ClosedAt = now
		}
	} else {
		merged.ClosedAt = 0
	}

	_, err = col.UpdateOne(
		ctx,
		datastore.Eq("id", ticketID),
		datastore.NewMutation().
			Set("assignee", merged.Assignee).
			Set("status", merged.Status).
			Set("priority", merged.Priority).
			Set("updatedAt", merged.UpdatedAt).
			Set("closedAt", merged.ClosedAt),
		false,
	)
	if err != nil {
		return api.SupportTicket{}, err
	}
	return merged, nil
}

func (s *OperationsStore) AddSupportTicketMessage(ctx context.Context, in api.AddTicketMessageInput) (api.SupportTicket, api.SupportTicketMessage, error) {
	ticketID := strings.TrimSpace(in.TicketID)
	body := strings.TrimSpace(in.Body)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	role := api.NormalizeSlug(in.AuthorRole)
	if ticketID == "" {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrTicketNotFound
	}
	if authorID == "" || body == "" || utf8.RuneCountInString(body) > api.MaxTicketBodyRunes {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
	}
	if role != api.TicketAuthorUser && role != api.TicketAuthorStaff {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
	}
	internalNote := in.InternalNote
	if role == api.TicketAuthorUser {
		internalNote = false
	}
	if in.NewStatus != nil {
		norm := api.NormalizeSlug(*in.NewStatus)
		if !api.ValidTicketStatus(norm) {
			return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
		}
		in.NewStatus = &norm
	}
	now := s.nowMilli(in.Now)

	var updatedTicket api.SupportTicket
	var createdMsg api.SupportTicketMessage

	err := s.withTx(ctx, func(txCtx context.Context) error {
		ticketCol, err := s.col(colSupportTickets)
		if err != nil {
			return err
		}
		msgCol, err := s.col(colSupportTicketMsgs)
		if err != nil {
			return err
		}

		var tDoc supportTicketDoc
		if err := ticketCol.FindOne(txCtx, datastore.Eq("id", ticketID), datastore.FindOneOptions{}, &tDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrTicketNotFound
			}
			return err
		}
		if role == api.TicketAuthorUser {
			if tDoc.AccountID != authorID {
				return api.ErrTicketForbidden
			}
			if tDoc.Status == api.TicketStatusClosed {
				return api.ErrTicketClosed
			}
		}

		msgID, err := newID(now)
		if err != nil {
			return err
		}
		mDoc := supportTicketMessageDoc{
			ID:              msgID,
			TicketID:        ticketID,
			AuthorAccountID: authorID,
			AuthorUID:       in.AuthorUID,
			AuthorRole:      role,
			Body:            body,
			InternalNote:    internalNote,
			CreatedAt:       now,
		}
		if err := msgCol.InsertOne(txCtx, mDoc); err != nil {
			return err
		}

		newStatus := tDoc.Status
		if role == api.TicketAuthorUser && tDoc.Status == api.TicketStatusWaitingUser {
			newStatus = api.TicketStatusOpen
		} else if role == api.TicketAuthorStaff && in.NewStatus != nil {
			newStatus = *in.NewStatus
		}
		closedAt := tDoc.ClosedAt
		if newStatus == api.TicketStatusClosed {
			if closedAt <= 0 {
				closedAt = now
			}
		} else {
			closedAt = 0
		}

		tDoc.Status = newStatus
		tDoc.MessageCount++
		tDoc.LastReplyAt = now
		tDoc.UpdatedAt = now
		tDoc.ClosedAt = closedAt

		if _, err := ticketCol.UpdateOne(
			txCtx,
			datastore.Eq("id", ticketID),
			datastore.NewMutation().
				Set("status", tDoc.Status).
				Set("messageCount", tDoc.MessageCount).
				Set("lastReplyAt", tDoc.LastReplyAt).
				Set("updatedAt", tDoc.UpdatedAt).
				Set("closedAt", tDoc.ClosedAt),
			false,
		); err != nil {
			return err
		}
		updatedTicket = toSupportTicketModel(tDoc)
		createdMsg = toSupportTicketMessageModel(mDoc)
		return nil
	})
	if err != nil {
		return api.SupportTicket{}, api.SupportTicketMessage{}, err
	}
	return updatedTicket, createdMsg, nil
}

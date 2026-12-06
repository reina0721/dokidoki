package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type supportTicketDoc struct {
	ID           string `bson:"id"`
	AccountID    string `bson:"accountId"`
	UID          int64  `bson:"uid"`
	Category     string `bson:"category"`
	Subject      string `bson:"subject"`
	Status       string `bson:"status"`
	Priority     string `bson:"priority"`
	Assignee     string `bson:"assignee"`
	MessageCount int    `bson:"messageCount"`
	LastReplyAt  int64  `bson:"lastReplyAt"`
	CreatedAt    int64  `bson:"createdAt"`
	UpdatedAt    int64  `bson:"updatedAt"`
	ClosedAt     int64  `bson:"closedAt"`
}

type supportTicketMessageDoc struct {
	ID              string `bson:"id"`
	TicketID        string `bson:"ticketId"`
	AuthorAccountID string `bson:"authorAccountId"`
	AuthorUID       int64  `bson:"authorUid"`
	AuthorRole      string `bson:"authorRole"`
	Body            string `bson:"body"`
	InternalNote    bool   `bson:"internalNote"`
	CreatedAt       int64  `bson:"createdAt"`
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
		ticketCol, err := s.colPrimary(colSupportTickets)
		if err != nil {
			return err
		}
		msgCol, err := s.colPrimary(colSupportTicketMsgs)
		if err != nil {
			return err
		}

		todayCount, err := ticketCol.CountDocuments(txCtx, bson.M{
			"accountId": accountID,
			"createdAt": bson.M{"$gte": dayStart},
		})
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
		if _, err := ticketCol.InsertOne(txCtx, tDoc); err != nil {
			return err
		}
		if _, err := msgCol.InsertOne(txCtx, mDoc); err != nil {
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
	col, err := s.colPrimary(colSupportTickets)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if aid := strings.TrimSpace(q.AccountID); aid != "" {
		filter["accountId"] = aid
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		filter["status"] = st
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		filter["category"] = cat
	}
	if pri := strings.TrimSpace(q.Priority); pri != "" {
		filter["priority"] = pri
	}
	if asgn := strings.TrimSpace(q.Assignee); asgn != "" {
		filter["assignee"] = asgn
	}

	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "updatedAt", Value: -1},
			{Key: "id", Value: -1},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves support tickets slice.
	}()

	var docs []supportTicketDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	ticketCol, err := s.colPrimary(colSupportTickets)
	if err != nil {
		return api.SupportTicket{}, nil, err
	}
	var tDoc supportTicketDoc
	if err := ticketCol.FindOne(ctx, bson.M{"id": ticketID}).Decode(&tDoc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.SupportTicket{}, nil, api.ErrTicketNotFound
		}
		return api.SupportTicket{}, nil, err
	}

	msgCol, err := s.colPrimary(colSupportTicketMsgs)
	if err != nil {
		return api.SupportTicket{}, nil, err
	}
	msgFilter := bson.M{"ticketId": ticketID}
	if !includeInternal {
		msgFilter["internalNote"] = bson.M{"$ne": true}
	}
	cur, err := msgCol.Find(ctx, msgFilter, options.Find().SetSort(bson.D{
		{Key: "createdAt", Value: 1},
		{Key: "id", Value: 1},
	}))
	if err != nil {
		return api.SupportTicket{}, nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves ticket messages slice.
	}()

	var mDocs []supportTicketMessageDoc
	if err := cur.All(ctx, &mDocs); err != nil {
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
	col, err := s.colPrimary(colSupportTickets)
	if err != nil {
		return api.SupportTicket{}, err
	}
	var existing supportTicketDoc
	if err := col.FindOne(ctx, bson.M{"id": ticketID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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

	_, err = col.UpdateOne(ctx, bson.M{"id": ticketID}, bson.M{
		"$set": bson.M{
			"assignee":  merged.Assignee,
			"status":    merged.Status,
			"priority":  merged.Priority,
			"updatedAt": merged.UpdatedAt,
			"closedAt":  merged.ClosedAt,
		},
	})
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
		ticketCol, err := s.colPrimary(colSupportTickets)
		if err != nil {
			return err
		}
		msgCol, err := s.colPrimary(colSupportTicketMsgs)
		if err != nil {
			return err
		}

		var tDoc supportTicketDoc
		if err := ticketCol.FindOne(txCtx, bson.M{"id": ticketID}).Decode(&tDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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
		if _, err := msgCol.InsertOne(txCtx, mDoc); err != nil {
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

		if _, err := ticketCol.UpdateOne(txCtx, bson.M{"id": ticketID}, bson.M{
			"$set": bson.M{
				"status":       tDoc.Status,
				"messageCount": tDoc.MessageCount,
				"lastReplyAt":  tDoc.LastReplyAt,
				"updatedAt":    tDoc.UpdatedAt,
				"closedAt":     tDoc.ClosedAt,
			},
		}); err != nil {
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

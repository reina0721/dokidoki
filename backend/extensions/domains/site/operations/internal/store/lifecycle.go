package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

const anonymizedAccountMarker = "deleted"

// ExportAccountData exports the user's support tickets, non-internal ticket messages,
// and contest entries for dataexport.sources@1.
func (s *OperationsStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.ExportBundle{}, nil
	}
	bundle := api.ExportBundle{
		Tickets:        []api.SupportTicket{},
		TicketMessages: []api.SupportTicketMessage{},
		ContestEntries: []api.ContestEntry{},
	}

	ticketCol, err := s.col(colSupportTickets)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var tDocs []supportTicketDoc
	if err := ticketCol.Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&tDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	ticketIDs := make([]string, 0, len(tDocs))
	for _, d := range tDocs {
		bundle.Tickets = append(bundle.Tickets, toSupportTicketModel(d))
		ticketIDs = append(ticketIDs, d.ID)
	}

	if len(ticketIDs) > 0 {
		msgCol, err := s.col(colSupportTicketMsgs)
		if err != nil {
			return api.ExportBundle{}, err
		}
		// Strictly exclude staff internal notes from user data export.
		var mDocs []supportTicketMessageDoc
		if err := msgCol.Find(
			ctx,
			datastore.And(datastore.In("ticketId", ticketIDs), datastore.Ne("internalNote", true)),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("createdAt")}},
			&mDocs,
		); err != nil {
			return api.ExportBundle{}, err
		}
		for _, m := range mDocs {
			bundle.TicketMessages = append(bundle.TicketMessages, toSupportTicketMessageModel(m))
		}
	}

	entryCol, err := s.col(colContestEntries)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var eDocs []contestEntryDoc
	if err := entryCol.Find(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("submittedAt")}},
		&eDocs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	for _, e := range eDocs {
		bundle.ContestEntries = append(bundle.ContestEntries, toContestEntryModel(e))
	}

	return bundle, nil
}

// CleanupAccountData anonymizes a deleted account's support tickets, messages,
// and contest entries without breaking contest leaderboard/reward ledger integrity.
func (s *OperationsStore) CleanupAccountData(ctx context.Context, accountID string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil
	}
	return s.withTx(ctx, func(txCtx context.Context) error {
		ticketCol, err := s.col(colSupportTickets)
		if err != nil {
			return err
		}
		if _, err := ticketCol.UpdateMany(
			txCtx,
			datastore.Eq("accountId", accountID),
			datastore.NewMutation().
				Set("accountId", anonymizedAccountMarker).
				Set("uid", int64(0)),
		); err != nil {
			return err
		}

		msgCol, err := s.col(colSupportTicketMsgs)
		if err != nil {
			return err
		}
		if _, err := msgCol.UpdateMany(
			txCtx,
			datastore.And(datastore.Eq("authorAccountId", accountID), datastore.Eq("authorRole", api.TicketAuthorUser)),
			datastore.NewMutation().
				Set("authorAccountId", anonymizedAccountMarker).
				Set("authorUid", int64(0)).
				Set("body", "[deleted]"),
		); err != nil {
			return err
		}

		entryCol, err := s.col(colContestEntries)
		if err != nil {
			return err
		}
		if _, err := entryCol.UpdateMany(
			txCtx,
			datastore.Eq("authorAccountId", accountID),
			datastore.NewMutation().
				Set("authorAccountId", anonymizedAccountMarker).
				Set("authorUid", int64(0)),
		); err != nil {
			return err
		}
		return nil
	})
}

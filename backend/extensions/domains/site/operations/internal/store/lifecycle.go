package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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

	ticketCol, err := s.colRead(colSupportTickets)
	if err != nil {
		return api.ExportBundle{}, err
	}
	tCur, err := ticketCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		_ = tCur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves export bundle.
	}()
	var tDocs []supportTicketDoc
	if err := tCur.All(ctx, &tDocs); err != nil {
		return api.ExportBundle{}, err
	}
	ticketIDs := make([]string, 0, len(tDocs))
	for _, d := range tDocs {
		bundle.Tickets = append(bundle.Tickets, toSupportTicketModel(d))
		ticketIDs = append(ticketIDs, d.ID)
	}

	if len(ticketIDs) > 0 {
		msgCol, err := s.colRead(colSupportTicketMsgs)
		if err != nil {
			return api.ExportBundle{}, err
		}
		// Strictly exclude staff internal notes from user data export.
		mCur, err := msgCol.Find(ctx, bson.M{
			"ticketId":     bson.M{"$in": ticketIDs},
			"internalNote": bson.M{"$ne": true},
		}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}))
		if err != nil {
			return api.ExportBundle{}, err
		}
		defer func() {
			_ = mCur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves exported messages.
		}()
		var mDocs []supportTicketMessageDoc
		if err := mCur.All(ctx, &mDocs); err != nil {
			return api.ExportBundle{}, err
		}
		for _, m := range mDocs {
			bundle.TicketMessages = append(bundle.TicketMessages, toSupportTicketMessageModel(m))
		}
	}

	entryCol, err := s.colRead(colContestEntries)
	if err != nil {
		return api.ExportBundle{}, err
	}
	eCur, err := entryCol.Find(ctx, bson.M{"authorAccountId": accountID}, options.Find().SetSort(bson.D{{Key: "submittedAt", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		_ = eCur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves exported entries.
	}()
	var eDocs []contestEntryDoc
	if err := eCur.All(ctx, &eDocs); err != nil {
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
		ticketCol, err := s.colPrimary(colSupportTickets)
		if err != nil {
			return err
		}
		if _, err := ticketCol.UpdateMany(txCtx, bson.M{"accountId": accountID}, bson.M{
			"$set": bson.M{
				"accountId": anonymizedAccountMarker,
				"uid":       int64(0),
			},
		}); err != nil {
			return err
		}

		msgCol, err := s.colPrimary(colSupportTicketMsgs)
		if err != nil {
			return err
		}
		if _, err := msgCol.UpdateMany(txCtx, bson.M{
			"authorAccountId": accountID,
			"authorRole":      api.TicketAuthorUser,
		}, bson.M{
			"$set": bson.M{
				"authorAccountId": anonymizedAccountMarker,
				"authorUid":       int64(0),
				"body":            "[deleted]",
			},
		}); err != nil {
			return err
		}

		entryCol, err := s.colPrimary(colContestEntries)
		if err != nil {
			return err
		}
		if _, err := entryCol.UpdateMany(txCtx, bson.M{"authorAccountId": accountID}, bson.M{
			"$set": bson.M{
				"authorAccountId": anonymizedAccountMarker,
				"authorUid":       int64(0),
			},
		}); err != nil {
			return err
		}
		return nil
	})
}

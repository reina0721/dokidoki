package store

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type mockCoinLedger struct {
	credits []CoinTransferInput
}

func (m *mockCoinLedger) Credit(_ context.Context, in CoinTransferInput) (CoinTransferResult, error) {
	m.credits = append(m.credits, in)
	return CoinTransferResult{EntryID: "e-1", TxID: "tx-1", BalanceAfter: in.Amount}, nil
}

func (m *mockCoinLedger) Debit(_ context.Context, in CoinTransferInput) (CoinTransferResult, error) {
	return CoinTransferResult{EntryID: "e-2", TxID: "tx-2", BalanceAfter: 0}, nil
}

func (m *mockCoinLedger) GetBalance(_ context.Context, accountID string) (CoinBalance, error) {
	return CoinBalance{AccountID: accountID}, nil
}

func TestStoreConstructionAndSchemaMetadata(t *testing.T) {
	schema := Schema()
	if schema.ID != "operations" || len(schema.Collections) != 9 {
		t.Fatalf("unexpected schema: %+v", schema)
	}

	coins := &mockCoinLedger{}
	st := New(nil, Dependencies{Coins: coins})
	var _ api.Store = st
	if _, err := st.ListEnabledPlacements(t.Context()); err != api.ErrStorageUnavailable {
		t.Fatalf("expected ErrStorageUnavailable with nil store, got %v", err)
	}
	if _, err := st.PingDatabase(t.Context()); err != api.ErrStorageUnavailable {
		t.Fatalf("expected ErrStorageUnavailable on PingDatabase with nil store, got %v", err)
	}
}

func TestOperationsStoreEndToEnd(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.operations", Schema())
	coins := &mockCoinLedger{}
	st := New(ds, Dependencies{Coins: coins})
	ctx := t.Context()
	now := time.Now().UTC().UnixMilli()

	if _, err := st.PingDatabase(ctx); err != nil {
		t.Fatalf("PingDatabase: %v", err)
	}

	// Placements
	pl, err := st.CreatePlacement(ctx, api.Placement{
		Kind:     api.PlacementKindBanner,
		Title:    "Welcome Banner",
		Enabled:  true,
		Priority: 10,
	})
	if err != nil {
		t.Fatalf("CreatePlacement: %v", err)
	}
	enabled, err := st.ListEnabledPlacements(ctx)
	if err != nil || len(enabled) != 1 || enabled[0].ID != pl.ID {
		t.Fatalf("ListEnabledPlacements=%+v err=%v", enabled, err)
	}

	// Editorial docs with partial unique slug & case-insensitive search
	doc, err := st.CreateEditorialDoc(ctx, api.EditorialDoc{
		DocType:      api.DocTypeHelpDoc,
		Slug:         "getting-started",
		Title:        "Getting Started Guide",
		BodyMarkdown: "Hello **DokiDoki**!",
		Published:    true,
		Locale:       "en",
	})
	if err != nil {
		t.Fatalf("CreateEditorialDoc: %v", err)
	}
	if _, err := st.CreateEditorialDoc(ctx, api.EditorialDoc{
		DocType:      api.DocTypeHelpDoc,
		Slug:         "getting-started",
		Title:        "Duplicate Slug",
		BodyMarkdown: "Dup",
		Published:    true,
		Locale:       "en",
	}); err != api.ErrDocSlugTaken {
		t.Fatalf("expected ErrDocSlugTaken, got %v", err)
	}
	foundDocs, total, err := st.ListEditorialDocs(ctx, api.ListEditorialDocsQuery{Query: "dokidoki", PublishedOnly: true})
	if err != nil || total != 1 || len(foundDocs) != 1 || foundDocs[0].ID != doc.ID {
		t.Fatalf("ListEditorialDocs=%+v total=%d err=%v", foundDocs, total, err)
	}

	// Contests + entry + settle
	contest, err := st.CreateContest(ctx, api.Contest{
		Slug:               "winter-jam",
		Title:              "Winter Jam",
		Status:             api.ContestStatusOpen,
		JudgeWeightPercent: 50,
		RewardTiers:        []api.RewardTier{{RankFrom: 1, RankTo: 1, Coins: 500, Title: "Gold"}},
	})
	if err != nil {
		t.Fatalf("CreateContest: %v", err)
	}
	entry, err := st.SubmitContestEntry(ctx, api.SubmitContestEntryInput{
		ContestID:       contest.ID,
		WorkType:        "video",
		WorkRef:         "vid-1",
		AuthorAccountID: "acct-1",
		AuthorUID:       101,
		PopularityScore: 80,
		Now:             now,
	})
	if err != nil {
		t.Fatalf("SubmitContestEntry: %v", err)
	}
	if _, err := st.ScoreContestEntry(ctx, api.ScoreContestEntryInput{
		ContestID:      contest.ID,
		EntryID:        entry.ID,
		JudgeScore:     90,
		JudgeAccountID: "admin-1",
		Now:            now,
	}); err != nil {
		t.Fatalf("ScoreContestEntry: %v", err)
	}
	settled, err := st.SettleContest(ctx, contest.ID, "admin-1", now)
	if err != nil || settled.NewlyIssued != 1 || settled.TotalCoinsIssued != 500 || len(coins.credits) != 1 {
		t.Fatalf("SettleContest=%+v credits=%d err=%v", settled, len(coins.credits), err)
	}

	// Support tickets + internal note redaction + export + cleanup
	ticket, _, err := st.CreateSupportTicket(ctx, api.CreateSupportTicketInput{
		AccountID: "acct-1",
		UID:       101,
		Category:  api.TicketCategoryBug,
		Subject:   "Need help",
		Body:      "Initial body",
		Now:       now,
	})
	if err != nil {
		t.Fatalf("CreateSupportTicket: %v", err)
	}
	if _, _, err := st.AddSupportTicketMessage(ctx, api.AddTicketMessageInput{
		TicketID:        ticket.ID,
		AuthorAccountID: "staff-1",
		AuthorRole:      api.TicketAuthorStaff,
		Body:            "Internal staff memo",
		InternalNote:    true,
		Now:             now + 1000,
	}); err != nil {
		t.Fatalf("AddSupportTicketMessage: %v", err)
	}
	bundle, err := st.ExportAccountData(ctx, "acct-1")
	if err != nil || len(bundle.Tickets) != 1 || len(bundle.TicketMessages) != 1 || len(bundle.ContestEntries) != 1 {
		t.Fatalf("ExportAccountData=%+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "acct-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}

	// Status samples + incident updates
	if err := st.RecordHealthSamples(ctx, []api.HealthSample{{Component: api.ComponentDatabase, Status: api.HealthOperational, LatencyMs: 5, SampledAt: now}}); err != nil {
		t.Fatalf("RecordHealthSamples: %v", err)
	}
	inc, err := st.CreateIncident(ctx, api.CreateIncidentInput{
		Title:              "Latency spike",
		Severity:           api.IncidentSeverityMinor,
		AffectedComponents: []string{api.ComponentDatabase},
		Message:            "Investigating",
		Now:                now,
	})
	if err != nil {
		t.Fatalf("CreateIncident: %v", err)
	}
	updatedInc, err := st.AddIncidentUpdate(ctx, api.AddIncidentUpdateInput{
		IncidentID: inc.ID,
		Status:     api.IncidentStatusResolved,
		Message:    "Mitigated",
		Now:        now + 1000,
	})
	if err != nil || len(updatedInc.Updates) != 2 || updatedInc.Status != api.IncidentStatusResolved {
		t.Fatalf("AddIncidentUpdate=%+v err=%v", updatedInc, err)
	}
}

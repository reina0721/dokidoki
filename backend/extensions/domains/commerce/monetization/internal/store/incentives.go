package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

const maxTelemetryBatchSize = 500

// UpsertWorkTelemetry ingests period-scoped work completion and interaction metrics for incentive settlement.
func (s *MonetizationStore) UpsertWorkTelemetry(ctx context.Context, periodKey, mode string, items []api.WorkTelemetryItem, now int64) (int, error) {
	pk := strings.TrimSpace(periodKey)
	if !ledger.ValidMonthKey(pk) {
		return 0, api.ErrInvalidPeriodKey
	}
	if len(items) == 0 || len(items) > maxTelemetryBatchSize {
		return 0, api.ErrInvalidInput
	}
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = api.TelemetryModeReplace
	}
	if m != api.TelemetryModeReplace && m != api.TelemetryModeIncrement {
		return 0, api.ErrInvalidInput
	}

	winStartDefault, winEndDefault, _ := ledger.MonthWindowMillis(pk)
	ts := s.nowMilli(now)

	type cleanItem struct {
		docID       string
		workKind    string
		workID      string
		creatorID   string
		compSecs    float64
		interact    float64
		windowStart int64
		windowEnd   int64
	}
	clean := make([]cleanItem, 0, len(items))
	for _, it := range items {
		wk := api.NormalizeWorkKind(it.WorkKind)
		wid := strings.TrimSpace(it.WorkID)
		cid := strings.TrimSpace(it.CreatorAccountID)
		if !api.ValidWorkKind(wk) || wid == "" || cid == "" {
			return 0, api.ErrInvalidInput
		}
		if it.EffectiveCompletionSeconds < 0 || math.IsNaN(it.EffectiveCompletionSeconds) || math.IsInf(it.EffectiveCompletionSeconds, 0) {
			return 0, api.ErrInvalidInput
		}
		if it.WeightedInteractions < 0 || math.IsNaN(it.WeightedInteractions) || math.IsInf(it.WeightedInteractions, 0) {
			return 0, api.ErrInvalidInput
		}
		ws, we := it.WindowStart, it.WindowEnd
		if ws <= 0 {
			ws = winStartDefault
		}
		if we <= ws {
			we = winEndDefault
		}
		clean = append(clean, cleanItem{
			docID:       pk + ":" + wk + ":" + wid,
			workKind:    wk,
			workID:      wid,
			creatorID:   cid,
			compSecs:    it.EffectiveCompletionSeconds,
			interact:    it.WeightedInteractions,
			windowStart: ws,
			windowEnd:   we,
		})
	}

	col, err := s.col(colWorkTelemetry)
	if err != nil {
		return 0, err
	}
	upserted := 0
	for _, it := range clean {
		var mut datastore.Mutation
		if m == api.TelemetryModeIncrement {
			mut = datastore.NewMutation().
				SetOnInsert("periodKey", pk).
				SetOnInsert("workKind", it.workKind).
				SetOnInsert("workId", it.workID).
				Set("creatorAccountId", it.creatorID).
				Set("windowStart", it.windowStart).
				Set("windowEnd", it.windowEnd).
				Set("updatedAt", ts).
				Inc("effectiveCompletionSeconds", it.compSecs).
				Inc("weightedInteractions", it.interact)
		} else {
			mut = datastore.NewMutation().
				Set("periodKey", pk).
				Set("workKind", it.workKind).
				Set("workId", it.workID).
				Set("creatorAccountId", it.creatorID).
				Set("effectiveCompletionSeconds", it.compSecs).
				Set("weightedInteractions", it.interact).
				Set("windowStart", it.windowStart).
				Set("windowEnd", it.windowEnd).
				Set("updatedAt", ts)
		}
		if _, err := col.UpdateOne(ctx, datastore.Eq("_id", it.docID), mut, true); err != nil {
			return upserted, err
		}
		upserted++
	}
	return upserted, nil
}

// RunIncentiveSettlement executes periodic traffic-sharing creator incentive settlement for periodKey.
// It applies riskcontrol anti-fraud trust factors, allocates the fixed pool using exact largest-remainder
// integer math, routes co-authored work payouts through active split agreements, credits creator earnings,
// and persists immutable per-creator statements idempotently.
func (s *MonetizationStore) RunIncentiveSettlement(ctx context.Context, periodKey, triggeredBy string, now int64) (api.IncentiveRun, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.IncentiveRun{}, api.ErrFeatureDisabled
	}
	pk := strings.TrimSpace(periodKey)
	if !ledger.ValidMonthKey(pk) {
		return api.IncentiveRun{}, api.ErrInvalidPeriodKey
	}
	trig := strings.TrimSpace(triggeredBy)
	if trig == "" {
		trig = "scheduler"
	}

	runCol, err := s.col(colIncentiveRuns)
	if err != nil {
		return api.IncentiveRun{}, err
	}
	var existingRun incentiveRunDoc
	if err := runCol.FindOne(ctx, datastore.Eq("_id", pk), datastore.FindOneOptions{}, &existingRun); err == nil {
		if existingRun.Status == api.IncentiveRunCompleted {
			return toIncentiveRun(existingRun, true), nil
		}
	} else if !errors.Is(err, datastore.ErrNotFound) {
		return api.IncentiveRun{}, err
	}

	telCol, err := s.col(colWorkTelemetry)
	if err != nil {
		return api.IncentiveRun{}, err
	}
	var telemetryRows []workTelemetryDoc
	if err := telCol.Find(
		ctx,
		datastore.Eq("periodKey", pk),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("workKind"), datastore.Asc("workId")},
		},
		&telemetryRows,
	); err != nil {
		return api.IncentiveRun{}, err
	}

	winStartDefault, winEndDefault, _ := ledger.MonthWindowMillis(pk)

	type evaluatedWork struct {
		doc           workTelemetryDoc
		rawScore      float64
		fraudFactor   float64
		adjustedScore float64
	}
	eligible := make([]evaluatedWork, 0, len(telemetryRows))
	candidates := make([]ledger.ScoreCandidate, 0, len(telemetryRows))
	excludedCount := 0
	totalQualityScore := 0.0

	detachedCtx := s.detachTx(ctx)
	for _, row := range telemetryRows {
		rawScore := row.EffectiveCompletionSeconds*cfg.IncentiveWatchWeight + row.WeightedInteractions*cfg.IncentiveInteractionWeight
		fraudFactor := 1.0
		if s.TrustSignals != nil {
			ws, we := row.WindowStart, row.WindowEnd
			if ws <= 0 {
				ws = winStartDefault
			}
			if we <= ws {
				we = winEndDefault
			}
			sig, trustErr := s.TrustSignals.EvaluateWorkTrust(detachedCtx, row.WorkKind, row.WorkID, row.CreatorAccountID, ws, we)
			if trustErr != nil {
				return api.IncentiveRun{}, trustErr
			}
			fraudFactor = ledger.ClampFraudFactor(sig.FraudFactor)
		}
		adjusted := rawScore * fraudFactor
		if adjusted < cfg.IncentiveMinQualityScore || adjusted <= 0 {
			excludedCount++
			continue
		}
		totalQualityScore += adjusted
		eligible = append(eligible, evaluatedWork{
			doc:           row,
			rawScore:      rawScore,
			fraudFactor:   fraudFactor,
			adjustedScore: adjusted,
		})
		candidates = append(candidates, ledger.ScoreCandidate{
			WorkKind:      row.WorkKind,
			WorkID:        row.WorkID,
			AdjustedScore: adjusted,
		})
	}

	allocs := ledger.AllocatePoolByScore(cfg.IncentivePoolCentsPerPeriod, candidates)
	allocByKey := make(map[string]int64, len(allocs))
	for _, a := range allocs {
		allocByKey[a.WorkKind+":"+a.WorkID] = a.AmountCents
	}

	ts := s.nowMilli(now)
	currency := cfg.DefaultCurrency

	var outRun api.IncentiveRun
	var settledCreators []string
	creatorPayoutMap := map[string]int64{}

	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		outRun = api.IncentiveRun{}
		settledCreators = nil
		creatorPayoutMap = map[string]int64{}

		rCol, colErr := s.col(colIncentiveRuns)
		if colErr != nil {
			return colErr
		}
		stmtCol, colErr := s.col(colIncentiveStatements)
		if colErr != nil {
			return colErr
		}
		walletCol, colErr := s.col(colWallets)
		if colErr != nil {
			return colErr
		}
		ledgerCol, colErr := s.col(colLedgerEntries)
		if colErr != nil {
			return colErr
		}
		splitAgreeCol, colErr := s.col(colSplitAgreements)
		if colErr != nil {
			return colErr
		}
		splitLedgerCol, colErr := s.col(colSplitLedger)
		if colErr != nil {
			return colErr
		}

		// Re-verify idempotency inside transaction.
		var existing incentiveRunDoc
		if findErr := rCol.FindOne(txCtx, datastore.Eq("_id", pk), datastore.FindOneOptions{}, &existing); findErr == nil {
			if existing.Status == api.IncentiveRunCompleted {
				outRun = toIncentiveRun(existing, true)
				return nil
			}
		} else if !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}

		runID, idErr := newID(ts)
		if idErr != nil {
			return idErr
		}

		type creatorAcc struct {
			totalCents int64
			totalScore float64
			lines      []incentiveWorkLineDoc
			txIDs      []string
		}
		byCreator := map[string]*creatorAcc{}
		getCreator := func(acct string) *creatorAcc {
			c, ok := byCreator[acct]
			if !ok {
				c = &creatorAcc{}
				byCreator[acct] = c
			}
			return c
		}

		var distributedCents int64
		for _, ew := range eligible {
			workCents := allocByKey[ew.doc.WorkKind+":"+ew.doc.WorkID]
			if workCents <= 0 {
				continue
			}
			distributedCents += workCents

			legs, splitApplied, agreementID, legErr := resolvePayoutLegsTx(
				txCtx,
				splitAgreeCol,
				workCents,
				ew.doc.CreatorAccountID,
				ew.doc.WorkKind,
				ew.doc.WorkID,
				nil,
			)
			if legErr != nil {
				return legErr
			}

			workTxID, txErr := newID(ts)
			if txErr != nil {
				return txErr
			}

			var splitEventLegs []splitLegEventPayload
			for _, leg := range legs {
				if leg.amountCents <= 0 {
					continue
				}
				c := getCreator(leg.recipientAccountID)
				c.totalCents += leg.amountCents
				shareRatio := float64(leg.shareBps) / float64(billing.BasisPointsFull)
				if shareRatio <= 0 {
					shareRatio = 1.0
				}
				c.totalScore += ew.adjustedScore * shareRatio
				c.lines = append(c.lines, incentiveWorkLineDoc{
					WorkKind:          ew.doc.WorkKind,
					WorkID:            ew.doc.WorkID,
					RawScore:          ew.rawScore,
					FraudFactor:       ew.fraudFactor,
					AdjustedScore:     ew.adjustedScore,
					GrossWorkCents:    workCents,
					CreatorShareCents: leg.amountCents,
					SplitApplied:      splitApplied,
					Role:              leg.role,
				})
				if !slices.Contains(c.txIDs, workTxID) {
					c.txIDs = append(c.txIDs, workTxID)
				}

				if splitApplied && !isSystemAccount(leg.recipientAccountID) {
					splitEntryID, seErr := newID(ts)
					if seErr != nil {
						return seErr
					}
					if insErr := splitLedgerCol.InsertOne(txCtx, splitLedgerDoc{
						ID:                 splitEntryID,
						SplitEntryID:       splitEntryID,
						TxID:               workTxID,
						OrderID:            runID,
						AgreementID:        agreementID,
						WorkKind:           ew.doc.WorkKind,
						WorkID:             ew.doc.WorkID,
						Category:           api.CategoryCreatorIncentive,
						RecipientAccountID: leg.recipientAccountID,
						Role:               leg.role,
						ShareBps:           leg.shareBps,
						GrossNetCents:      workCents,
						AmountCents:        leg.amountCents,
						Currency:           currency,
						CreatedAt:          ts,
					}); insErr != nil {
						return insErr
					}
					splitEventLegs = append(splitEventLegs, splitLegEventPayload{
						RecipientAccountID: leg.recipientAccountID,
						Role:               leg.role,
						ShareBps:           leg.shareBps,
						AmountCents:        leg.amountCents,
					})
				}
			}
			if splitApplied && len(splitEventLegs) > 0 {
				if err := s.publishEvent(txCtx, topicSplitDistributed, runID, ts, splitDistributedEventPayload{
					TxID:        workTxID,
					OrderID:     runID,
					AgreementID: agreementID,
					WorkKind:    ew.doc.WorkKind,
					WorkID:      ew.doc.WorkID,
					Category:    api.CategoryCreatorIncentive,
					NetCents:    workCents,
					Currency:    currency,
					Legs:        splitEventLegs,
				}); err != nil {
					return err
				}
			}
		}

		// Credit each creator in deterministic account order and write immutable statements.
		creatorIDs := make([]string, 0, len(byCreator))
		for cid := range byCreator {
			creatorIDs = append(creatorIDs, cid)
		}
		slices.Sort(creatorIDs)

		for _, cid := range creatorIDs {
			acc := byCreator[cid]
			if acc.totalCents <= 0 {
				continue
			}
			payoutTxID, txErr := newID(ts)
			if txErr != nil {
				return txErr
			}
			if !isSystemAccount(cid) {
				if err := creditCreatorEarningsTx(txCtx, walletCol, cid, currency, acc.totalCents, ts); err != nil {
					return err
				}
			}
			if err := appendLedgerTx(txCtx, ledgerCol, payoutTxID, api.SystemAccountIncentivePool, cid, acc.totalCents, currency, api.CategoryCreatorIncentive, runID, "", "", ts); err != nil {
				return err
			}
			txIDs := append([]string{payoutTxID}, acc.txIDs...)

			stmtID, stErr := newID(ts)
			if stErr != nil {
				return stErr
			}
			stmtDoc := incentiveStatementDoc{
				ID:                 pk + ":" + cid,
				StatementID:        stmtID,
				RunID:              runID,
				PeriodKey:          pk,
				CreatorAccountID:   cid,
				Currency:           currency,
				TotalPayoutCents:   acc.totalCents,
				TotalAdjustedScore: acc.totalScore,
				WorkBreakdown:      acc.lines,
				TxIDs:              txIDs,
				SettledAt:          ts,
				CreatedAt:          ts,
			}
			if insErr := stmtCol.InsertOne(txCtx, stmtDoc); insErr != nil {
				return insErr
			}
			settledCreators = append(settledCreators, cid)
			creatorPayoutMap[cid] = acc.totalCents
		}

		runDoc := incentiveRunDoc{
			ID:                  pk,
			RunID:               runID,
			PeriodKey:           pk,
			PoolBudgetCents:     cfg.IncentivePoolCentsPerPeriod,
			Currency:            currency,
			DistributedCents:    distributedCents,
			TotalQualityScore:   totalQualityScore,
			EligibleWorkCount:   len(eligible),
			ExcludedWorkCount:   excludedCount,
			SettledCreatorCount: len(settledCreators),
			Status:              api.IncentiveRunCompleted,
			TriggeredBy:         trig,
			StartedAt:           ts,
			CompletedAt:         ts,
			UpdatedAt:           ts,
		}
		if insErr := rCol.InsertOne(txCtx, runDoc); insErr != nil {
			return insErr
		}
		outRun = toIncentiveRun(runDoc, false)
		return nil
	})
	if err != nil {
		return api.IncentiveRun{}, err
	}

	if !outRun.Idempotent {
		for _, cid := range settledCreators {
			s.notifyBestEffort(ctx, NoticeEvent{
				RecipientAccountID: cid,
				Category:           "system",
				EventType:          "system_notice",
				TargetKind:         "incentive_statement",
				TargetID:           pk,
				Title:              "Creator incentive statement settled",
				Summary:            fmt.Sprintf("%s: %d %s", pk, creatorPayoutMap[cid], currency),
				LinkPath:           "/creator/incentives",
				Priority:           "normal",
			})
		}
	}
	return outRun, nil
}

// ListIncentiveRuns lists periodic incentive settlement runs ordered newest-first.
func (s *MonetizationStore) ListIncentiveRuns(ctx context.Context, page, pageSize int) ([]api.IncentiveRun, int64, error) {
	page, pageSize = normalizePagination(page, pageSize)
	col, err := s.col(colIncentiveRuns)
	if err != nil {
		return nil, 0, err
	}
	total, err := col.Count(ctx, datastore.All())
	if err != nil {
		return nil, 0, err
	}
	var docs []incentiveRunDoc
	if err := col.Find(ctx, datastore.All(), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("startedAt"), datastore.Desc("periodKey")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.IncentiveRun, 0, len(docs))
	for _, d := range docs {
		out = append(out, toIncentiveRun(d, false))
	}
	return out, total, nil
}

// ListCreatorIncentiveStatements lists paginated incentive payout statements for one creator.
func (s *MonetizationStore) ListCreatorIncentiveStatements(ctx context.Context, creatorAccountID string, page, pageSize int) ([]api.IncentiveStatement, int64, error) {
	cid := strings.TrimSpace(creatorAccountID)
	if cid == "" {
		return nil, 0, api.ErrInvalidInput
	}
	page, pageSize = normalizePagination(page, pageSize)
	col, err := s.col(colIncentiveStatements)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("creatorAccountId", cid)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []incentiveStatementDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("periodKey")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.IncentiveStatement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toIncentiveStatement(d))
	}
	return out, total, nil
}

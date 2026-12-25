package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

// AdminDebitWallet atomically reverses / debits prepaid buyer funds with zero-overdraft
// protection, mandatory reference order & reason, and strict idempotency.
func (s *MonetizationStore) AdminDebitWallet(ctx context.Context, in api.AdminDebitInput) (api.AdminDebitOutcome, error) {
	acct := strings.TrimSpace(in.TargetAccountID)
	refOrderID := strings.TrimSpace(in.ReferenceOrderID)
	reason := strings.TrimSpace(in.Reason)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if acct == "" || refOrderID == "" || reason == "" {
		return api.AdminDebitOutcome{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(refOrderID) > maxKeyRunes || utf8.RuneCountInString(reason) > 500 {
		return api.AdminDebitOutcome{}, api.ErrInvalidInput
	}
	if in.AmountCents <= 0 {
		return api.AdminDebitOutcome{}, api.ErrInvalidAmount
	}
	if idemKey == "" || utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.AdminDebitOutcome{}, api.ErrInvalidIdempotencyKey
	}
	cur, err := s.resolveCurrency(ctx, in.Currency)
	if err != nil {
		return api.AdminDebitOutcome{}, err
	}

	var out api.AdminDebitOutcome
	err = s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.AdminDebitOutcome{}
		orderCol, colErr := s.col(colPaymentOrders)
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

		replayDebit := func(existing paymentOrderDoc) error {
			if existing.BuyerAccountID != acct || existing.RecipientAccountID != api.SystemAccountTopup ||
				existing.GrossCents != in.AmountCents || existing.Currency != cur ||
				existing.PayMode != api.PayModeAdminDebit || existing.ProviderTxID != refOrderID {
				return api.ErrIdempotencyConflict
			}
			out = api.AdminDebitOutcome{
				TxID:             existing.TxID,
				OrderID:          existing.OrderID,
				ReferenceOrderID: existing.ProviderTxID,
				AccountID:        existing.BuyerAccountID,
				Currency:         existing.Currency,
				AmountCents:      existing.GrossCents,
				BalanceAfter:     existing.BuyerBalanceAfter,
				Idempotent:       true,
				CreatedAt:        existing.CreatedAt,
			}
			return nil
		}

		var existing paymentOrderDoc
		findErr := orderCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("buyerAccountId", acct), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&existing,
		)
		if findErr == nil {
			return replayDebit(existing)
		}
		if !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}

		now := s.nowMilli(in.Now)
		orderID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		txID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}

		var updatedWallet walletDoc
		debErr := walletCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("_id", walletKey(acct, cur)),
				datastore.Eq("accountId", acct),
				datastore.Eq("currency", cur),
				datastore.Gte("balanceCents", in.AmountCents),
			),
			datastore.NewMutation().
				Inc("balanceCents", -in.AmountCents).
				Inc("totalDebitedCents", in.AmountCents).
				Inc("version", int64(1)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedWallet,
		)
		if errors.Is(debErr, datastore.ErrNotFound) {
			var recheck paymentOrderDoc
			if rErr := orderCol.FindOne(
				txCtx,
				datastore.And(datastore.Eq("buyerAccountId", acct), datastore.Eq("idempotencyKey", idemKey)),
				datastore.FindOneOptions{},
				&recheck,
			); rErr == nil {
				return replayDebit(recheck)
			}
			return api.ErrInsufficientFunds
		}
		if debErr != nil {
			return debErr
		}

		orderDoc := paymentOrderDoc{
			ID:                 orderID,
			OrderID:            orderID,
			IdempotencyKey:     idemKey,
			TxID:               txID,
			BuyerAccountID:     acct,
			RecipientAccountID: api.SystemAccountTopup,
			Category:           api.CategoryAdminDebit,
			PayMode:            api.PayModeAdminDebit,
			Status:             api.OrderStatusSettled,
			GrossCents:         in.AmountCents,
			PlatformFeeCents:   0,
			NetCents:           in.AmountCents,
			Currency:           cur,
			CommissionBps:      0,
			Provider:           "admin_reversal",
			ProviderTxID:       refOrderID,
			DisputeReason:      reason,
			BuyerBalanceAfter:  updatedWallet.BalanceCents,
			CreatedAt:          now,
			SettledAt:          now,
			UpdatedAt:          now,
		}
		if insErr := orderCol.InsertOne(txCtx, orderDoc); insErr != nil {
			return insErr
		}
		if err := appendLedgerTx(txCtx, ledgerCol, txID, acct, api.SystemAccountTopup, in.AmountCents, cur, api.CategoryAdminDebit, orderID, "", "", now); err != nil {
			return err
		}

		out = api.AdminDebitOutcome{
			TxID:             txID,
			OrderID:          orderID,
			ReferenceOrderID: refOrderID,
			AccountID:        acct,
			Currency:         cur,
			AmountCents:      in.AmountCents,
			BalanceAfter:     updatedWallet.BalanceCents,
			Idempotent:       false,
			CreatedAt:        now,
		}
		return nil
	})
	if err != nil {
		return api.AdminDebitOutcome{}, err
	}
	return out, nil
}

// AdminListLedger searches global double-entry commerce ledger entries newest-first.
func (s *MonetizationStore) AdminListLedger(ctx context.Context, q api.AdminLedgerQuery) ([]api.LedgerEntry, int64, error) {
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.col(colLedgerEntries)
	if err != nil {
		return nil, 0, err
	}
	var conds []datastore.Filter
	if acct := strings.TrimSpace(q.AccountID); acct != "" {
		conds = append(conds, datastore.Or(
			datastore.Eq("debitAccount", acct),
			datastore.Eq("creditAccount", acct),
		))
	}
	if cur := strings.TrimSpace(q.Currency); cur != "" {
		normCur, err := s.resolveCurrency(ctx, cur)
		if err != nil {
			return nil, 0, err
		}
		conds = append(conds, datastore.Eq("currency", normCur))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		conds = append(conds, datastore.Eq("category", cat))
	}
	if oid := strings.TrimSpace(q.OrderID); oid != "" {
		conds = append(conds, datastore.Eq("orderId", oid))
	}
	if txID := strings.TrimSpace(q.TxID); txID != "" {
		conds = append(conds, datastore.Eq("txId", txID))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []ledgerEntryDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("entryId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.LedgerEntry, 0, len(docs))
	for _, d := range docs {
		out = append(out, toLedgerEntry(d))
	}
	return out, total, nil
}

// AdminListOrders searches global payment and wallet adjustment orders newest-first.
func (s *MonetizationStore) AdminListOrders(ctx context.Context, q api.AdminOrderQuery) ([]api.PaymentOrder, int64, error) {
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.col(colPaymentOrders)
	if err != nil {
		return nil, 0, err
	}
	var conds []datastore.Filter
	if acct := strings.TrimSpace(q.AccountID); acct != "" {
		conds = append(conds, datastore.Or(
			datastore.Eq("buyerAccountId", acct),
			datastore.Eq("recipientAccountId", acct),
		))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		conds = append(conds, datastore.Eq("status", st))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		conds = append(conds, datastore.Eq("category", cat))
	}
	if pm := strings.TrimSpace(q.PayMode); pm != "" {
		conds = append(conds, datastore.Eq("payMode", pm))
	}
	if oid := strings.TrimSpace(q.OrderID); oid != "" {
		conds = append(conds, datastore.Eq("orderId", oid))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []paymentOrderDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("orderId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.PaymentOrder, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.PaymentOrder{
			OrderID:            d.OrderID,
			TxID:               d.TxID,
			BuyerAccountID:     d.BuyerAccountID,
			RecipientAccountID: d.RecipientAccountID,
			WorkKind:           d.WorkKind,
			WorkID:             d.WorkID,
			Category:           d.Category,
			PayMode:            d.PayMode,
			Status:             d.Status,
			GrossCents:         d.GrossCents,
			PlatformFeeCents:   d.PlatformFeeCents,
			NetCents:           d.NetCents,
			Currency:           d.Currency,
			SplitApplied:       d.SplitApplied,
			Provider:           d.Provider,
			ProviderTxID:       d.ProviderTxID,
			DisputeReason:      d.DisputeReason,
			BuyerBalanceAfter:  d.BuyerBalanceAfter,
			CreatedAt:          d.CreatedAt,
			SettledAt:          d.SettledAt,
			UpdatedAt:          d.UpdatedAt,
		})
	}
	return out, total, nil
}

// PreviewIncentiveSettlement performs a read-only dry-run simulation of periodic creator
// incentive settlement without mutating wallets, ledgers, runs, or sending notifications.
func (s *MonetizationStore) PreviewIncentiveSettlement(ctx context.Context, periodKey, triggeredBy string, now int64) (api.IncentiveRun, []api.IncentiveStatement, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.IncentiveRun{}, nil, api.ErrFeatureDisabled
	}
	pk := strings.TrimSpace(periodKey)
	if !ledger.ValidMonthKey(pk) {
		return api.IncentiveRun{}, nil, api.ErrInvalidPeriodKey
	}
	trig := strings.TrimSpace(triggeredBy)
	if trig == "" {
		trig = "dry_run"
	}

	telCol, err := s.col(colWorkTelemetry)
	if err != nil {
		return api.IncentiveRun{}, nil, err
	}
	splitAgreeCol, err := s.col(colSplitAgreements)
	if err != nil {
		return api.IncentiveRun{}, nil, err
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
		return api.IncentiveRun{}, nil, err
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
				return api.IncentiveRun{}, nil, trustErr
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
	type creatorAcc struct {
		totalCents int64
		totalScore float64
		lines      []api.IncentiveWorkLine
	}
	byCreator := map[string]*creatorAcc{}
	var distributedCents int64
	for _, ew := range eligible {
		workCents := allocByKey[ew.doc.WorkKind+":"+ew.doc.WorkID]
		if workCents <= 0 {
			continue
		}
		distributedCents += workCents
		legs, splitApplied, _, legErr := resolvePayoutLegsTx(
			detachedCtx,
			splitAgreeCol,
			workCents,
			ew.doc.CreatorAccountID,
			ew.doc.WorkKind,
			ew.doc.WorkID,
			nil,
		)
		if legErr != nil {
			return api.IncentiveRun{}, nil, legErr
		}
		for _, leg := range legs {
			if leg.amountCents <= 0 {
				continue
			}
			c, ok := byCreator[leg.recipientAccountID]
			if !ok {
				c = &creatorAcc{}
				byCreator[leg.recipientAccountID] = c
			}
			c.totalCents += leg.amountCents
			shareRatio := float64(leg.shareBps) / float64(billing.BasisPointsFull)
			if shareRatio <= 0 {
				shareRatio = 1.0
			}
			c.totalScore += ew.adjustedScore * shareRatio
			c.lines = append(c.lines, api.IncentiveWorkLine{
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
		}
	}

	creatorIDs := make([]string, 0, len(byCreator))
	for cid := range byCreator {
		if byCreator[cid].totalCents > 0 {
			creatorIDs = append(creatorIDs, cid)
		}
	}
	slices.Sort(creatorIDs)
	previewRunID := "preview:" + pk
	statements := make([]api.IncentiveStatement, 0, len(creatorIDs))
	for _, cid := range creatorIDs {
		acc := byCreator[cid]
		statements = append(statements, api.IncentiveStatement{
			StatementID:        "preview:" + pk + ":" + cid,
			RunID:              previewRunID,
			PeriodKey:          pk,
			CreatorAccountID:   cid,
			Currency:           currency,
			TotalPayoutCents:   acc.totalCents,
			TotalAdjustedScore: acc.totalScore,
			WorkBreakdown:      acc.lines,
			TxIDs:              []string{},
			SettledAt:          ts,
			CreatedAt:          ts,
		})
	}
	run := api.IncentiveRun{
		RunID:               previewRunID,
		PeriodKey:           pk,
		PoolBudgetCents:     cfg.IncentivePoolCentsPerPeriod,
		Currency:            currency,
		DistributedCents:    distributedCents,
		TotalQualityScore:   totalQualityScore,
		EligibleWorkCount:   len(eligible),
		ExcludedWorkCount:   excludedCount,
		SettledCreatorCount: len(statements),
		Status:              api.IncentiveRunPreview,
		TriggeredBy:         trig,
		Idempotent:          false,
		StartedAt:           ts,
		CompletedAt:         ts,
	}
	return run, statements, nil
}

// ListRunIncentiveStatements lists all creator statements belonging to one runId or periodKey.
func (s *MonetizationStore) ListRunIncentiveStatements(ctx context.Context, runOrPeriod string, page, pageSize int) ([]api.IncentiveStatement, int64, error) {
	key := strings.TrimSpace(runOrPeriod)
	if key == "" {
		return nil, 0, api.ErrInvalidInput
	}
	page, pageSize = normalizePagination(page, pageSize)
	col, err := s.col(colIncentiveStatements)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Or(datastore.Eq("runId", key), datastore.Eq("periodKey", key))
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []incentiveStatementDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("totalPayoutCents"), datastore.Asc("creatorAccountId")},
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

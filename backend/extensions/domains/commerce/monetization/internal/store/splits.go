package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

// ProposeSplitAgreement validates multi-creator revenue split rules (sum == 10000 bps),
// checks video co-creator membership via videos.access@1 when available, and creates a
// pending (or immediately active if sole participant) split agreement.
func (s *MonetizationStore) ProposeSplitAgreement(ctx context.Context, in api.ProposeSplitInput) (api.SplitAgreement, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.SplitAgreement{}, api.ErrFeatureDisabled
	}
	wk := api.NormalizeWorkKind(in.WorkKind)
	wid := strings.TrimSpace(in.WorkID)
	proposer := strings.TrimSpace(in.ProposerAccountID)
	if !api.ValidWorkKind(wk) || wid == "" || proposer == "" {
		return api.SplitAgreement{}, api.ErrInvalidInput
	}

	billingRules := make([]billing.SplitRule, 0, len(in.Rules))
	for _, r := range in.Rules {
		billingRules = append(billingRules, billing.SplitRule{
			RecipientAccountID: strings.TrimSpace(r.AccountID),
			Role:               strings.TrimSpace(r.Role),
			ShareBps:           r.ShareBps,
		})
	}
	if err := billing.ValidateSplitRules(billingRules); err != nil {
		return api.SplitAgreement{}, api.ErrInvalidSplitRules
	}

	// Validate participants against videos.access@1 for video works when wired.
	if wk == "video" && s.Videos != nil {
		info, found, err := s.Videos.ResolveAccess(s.detachTx(ctx), wid)
		if err != nil {
			return api.SplitAgreement{}, err
		}
		if !found {
			return api.SplitAgreement{}, api.ErrWorkNotFound
		}
		allowed := map[string]bool{}
		if a := strings.TrimSpace(info.AuthorAccountID); a != "" {
			allowed[a] = true
		}
		for _, cc := range info.CoCreatorIDs {
			if c := strings.TrimSpace(cc); c != "" {
				allowed[c] = true
			}
		}
		if !allowed[proposer] {
			return api.SplitAgreement{}, api.ErrForbidden
		}
		for _, r := range billingRules {
			if !allowed[r.RecipientAccountID] {
				return api.SplitAgreement{}, api.ErrInvalidSplitParty
			}
		}
	} else {
		proposerIncluded := false
		for _, r := range billingRules {
			if r.RecipientAccountID == proposer {
				proposerIncluded = true
				break
			}
		}
		if !proposerIncluded {
			return api.SplitAgreement{}, api.ErrForbidden
		}
	}

	ts := s.nowMilli(in.Now)
	ruleDocs := make([]splitRuleDoc, 0, len(in.Rules))
	participants := make([]string, 0, len(in.Rules))
	allAccepted := true
	var pendingNotify []string

	for _, r := range in.Rules {
		acct := strings.TrimSpace(r.AccountID)
		accepted := acct == proposer
		var acceptedAt int64
		if accepted {
			acceptedAt = ts
		} else {
			allAccepted = false
			pendingNotify = append(pendingNotify, acct)
		}
		ruleDocs = append(ruleDocs, splitRuleDoc{
			AccountID:  acct,
			UID:        r.UID,
			Role:       strings.TrimSpace(r.Role),
			ShareBps:   r.ShareBps,
			Accepted:   accepted,
			AcceptedAt: acceptedAt,
		})
		participants = append(participants, acct)
	}
	slices.Sort(participants)

	var out api.SplitAgreement
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SplitAgreement{}
		col, colErr := s.col(colSplitAgreements)
		if colErr != nil {
			return colErr
		}

		// Supersede any existing pending proposal for this work.
		if _, upErr := col.UpdateMany(
			txCtx,
			datastore.And(
				datastore.Eq("workKind", wk),
				datastore.Eq("workId", wid),
				datastore.Eq("status", api.SplitStatusPendingAcceptance),
			),
			datastore.NewMutation().Set("status", api.SplitStatusSuperseded).Set("updatedAt", ts),
		); upErr != nil {
			return upErr
		}

		status := api.SplitStatusPendingAcceptance
		var activatedAt int64
		if allAccepted {
			status = api.SplitStatusActive
			activatedAt = ts
			if _, upErr := col.UpdateMany(
				txCtx,
				datastore.And(
					datastore.Eq("workKind", wk),
					datastore.Eq("workId", wid),
					datastore.Eq("status", api.SplitStatusActive),
				),
				datastore.NewMutation().Set("status", api.SplitStatusSuperseded).Set("updatedAt", ts),
			); upErr != nil {
				return upErr
			}
		}

		agreementID, idErr := newID(ts)
		if idErr != nil {
			return idErr
		}
		doc := splitAgreementDoc{
			ID:                    agreementID,
			AgreementID:           agreementID,
			WorkKind:              wk,
			WorkID:                wid,
			ProposerAccountID:     proposer,
			ParticipantAccountIDs: participants,
			Status:                status,
			Rules:                 ruleDocs,
			CreatedAt:             ts,
			UpdatedAt:             ts,
			ActivatedAt:           activatedAt,
		}
		if insErr := col.InsertOne(txCtx, doc); insErr != nil {
			return insErr
		}
		out = toSplitAgreement(doc)
		return nil
	})
	if err != nil {
		return api.SplitAgreement{}, err
	}

	for _, recipient := range pendingNotify {
		s.notifyBestEffort(ctx, NoticeEvent{
			RecipientAccountID: recipient,
			Category:           "system",
			EventType:          "system_notice",
			ActorAccountID:     proposer,
			TargetKind:         wk,
			TargetID:           wid,
			Title:              "Co-creator revenue split proposal",
			Summary:            fmt.Sprintf("%s/%s awaiting acceptance", wk, wid),
			LinkPath:           "/creator/split-agreements",
			Priority:           "normal",
		})
	}
	return out, nil
}

// GetWorkSplitAgreement returns the active, pending, and latest split agreements for (workKind, workId).
func (s *MonetizationStore) GetWorkSplitAgreement(ctx context.Context, workKind, workID string) (api.WorkSplitView, error) {
	wk := api.NormalizeWorkKind(workKind)
	wid := strings.TrimSpace(workID)
	if !api.ValidWorkKind(wk) || wid == "" {
		return api.WorkSplitView{}, api.ErrInvalidInput
	}
	col, err := s.col(colSplitAgreements)
	if err != nil {
		return api.WorkSplitView{}, err
	}
	var docs []splitAgreementDoc
	if err := col.Find(
		ctx,
		datastore.And(datastore.Eq("workKind", wk), datastore.Eq("workId", wid)),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
			Limit: 10,
		},
		&docs,
	); err != nil {
		return api.WorkSplitView{}, err
	}
	if len(docs) == 0 {
		return api.WorkSplitView{}, api.ErrSplitNotFound
	}
	view := api.WorkSplitView{
		WorkKind: wk,
		WorkID:   wid,
	}
	latest := toSplitAgreement(docs[0])
	view.Latest = &latest
	for _, d := range docs {
		switch d.Status {
		case api.SplitStatusActive:
			if view.Active == nil {
				a := toSplitAgreement(d)
				view.Active = &a
			}
		case api.SplitStatusPendingAcceptance:
			if view.Pending == nil {
				p := toSplitAgreement(d)
				view.Pending = &p
			}
		}
	}
	return view, nil
}

// RespondSplitAgreement records a participant's accept or reject decision.
// The agreement activates ONLY once every listed participant has accepted.
func (s *MonetizationStore) RespondSplitAgreement(ctx context.Context, agreementID, actorAccountID string, accept bool, now int64) (api.SplitAgreement, error) {
	aid := strings.TrimSpace(agreementID)
	actor := strings.TrimSpace(actorAccountID)
	if aid == "" || actor == "" {
		return api.SplitAgreement{}, api.ErrInvalidInput
	}

	var out api.SplitAgreement
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SplitAgreement{}
		col, colErr := s.col(colSplitAgreements)
		if colErr != nil {
			return colErr
		}
		var doc splitAgreementDoc
		findErr := col.FindOne(txCtx, datastore.Eq("_id", aid), datastore.FindOneOptions{}, &doc)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrSplitNotFound
		}
		if findErr != nil {
			return findErr
		}
		if doc.Status != api.SplitStatusPendingAcceptance {
			return api.ErrInvalidSplitState
		}

		partyIdx := -1
		for i, r := range doc.Rules {
			if r.AccountID == actor {
				partyIdx = i
				break
			}
		}
		if partyIdx < 0 {
			return api.ErrForbidden
		}

		ts := s.nowMilli(now)
		if !accept {
			var updated splitAgreementDoc
			upErr := col.FindOneAndUpdate(
				txCtx,
				datastore.And(datastore.Eq("_id", aid), datastore.Eq("status", api.SplitStatusPendingAcceptance)),
				datastore.NewMutation().Set("status", api.SplitStatusRejected).Set("updatedAt", ts),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(upErr, datastore.ErrNotFound) {
				return api.ErrInvalidSplitState
			}
			if upErr != nil {
				return upErr
			}
			out = toSplitAgreement(updated)
			return nil
		}

		// Mark actor accepted.
		updatedRules := slices.Clone(doc.Rules)
		if !updatedRules[partyIdx].Accepted {
			updatedRules[partyIdx].Accepted = true
			updatedRules[partyIdx].AcceptedAt = ts
		}
		allAccepted := true
		for _, r := range updatedRules {
			if !r.Accepted {
				allAccepted = false
				break
			}
		}

		mut := datastore.NewMutation().Set("rules", updatedRules).Set("updatedAt", ts)
		if allAccepted {
			// Supersede prior active agreement on the same work inside the same transaction.
			if _, supErr := col.UpdateMany(
				txCtx,
				datastore.And(
					datastore.Eq("workKind", doc.WorkKind),
					datastore.Eq("workId", doc.WorkID),
					datastore.Eq("status", api.SplitStatusActive),
					datastore.Ne("_id", aid),
				),
				datastore.NewMutation().Set("status", api.SplitStatusSuperseded).Set("updatedAt", ts),
			); supErr != nil {
				return supErr
			}
			mut = mut.Set("status", api.SplitStatusActive).Set("activatedAt", ts)
		}

		var updated splitAgreementDoc
		upErr := col.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("_id", aid), datastore.Eq("status", api.SplitStatusPendingAcceptance)),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(upErr, datastore.ErrNotFound) {
			return api.ErrInvalidSplitState
		}
		if upErr != nil {
			return upErr
		}
		out = toSplitAgreement(updated)
		return nil
	})
	if err != nil {
		return api.SplitAgreement{}, err
	}
	return out, nil
}

// ListAccountSplitAgreements lists paginated split agreements in which accountID participates.
func (s *MonetizationStore) ListAccountSplitAgreements(ctx context.Context, accountID, status string, page, pageSize int) ([]api.SplitAgreement, int64, error) {
	acct := strings.TrimSpace(accountID)
	if acct == "" {
		return nil, 0, api.ErrInvalidInput
	}
	page, pageSize = normalizePagination(page, pageSize)
	col, err := s.col(colSplitAgreements)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("participantAccountIds", acct)
	if st := strings.TrimSpace(status); st != "" {
		filter = datastore.And(filter, datastore.Eq("status", st))
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []splitAgreementDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SplitAgreement, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSplitAgreement(d))
	}
	return out, total, nil
}

// ListCreatorSplitLedger lists paginated co-authored split payout items for a creator.
func (s *MonetizationStore) ListCreatorSplitLedger(ctx context.Context, q api.SplitLedgerQuery) ([]api.SplitLedgerEntry, int64, error) {
	acct := strings.TrimSpace(q.RecipientAccountID)
	if acct == "" {
		return nil, 0, api.ErrInvalidInput
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.col(colSplitLedger)
	if err != nil {
		return nil, 0, err
	}
	filters := []datastore.Filter{datastore.Eq("recipientAccountId", acct)}
	if wk := api.NormalizeWorkKind(q.WorkKind); wk != "" {
		filters = append(filters, datastore.Eq("workKind", wk))
	}
	if wid := strings.TrimSpace(q.WorkID); wid != "" {
		filters = append(filters, datastore.Eq("workId", wid))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		filters = append(filters, datastore.Eq("category", cat))
	}
	filter := datastore.And(filters...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []splitLedgerDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("splitEntryId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SplitLedgerEntry, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSplitLedgerEntry(d))
	}
	return out, total, nil
}

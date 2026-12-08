package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
)

// BlockRelations checks outgoing rules for the viewer and incoming block rules
// from the target using both UUID and legacy numeric UID owner keys.
func BlockRelations(ctx context.Context, ds datastore.Store, viewer, target string, targetUID int64) (visibility.ProfileBlockState, error) {
	var state visibility.ProfileBlockState
	if ds == nil || viewer == "" || (target == "" && targetUID <= 0) {
		return state, nil
	}
	var branches []datastore.Filter
	if target != "" {
		branches = append(branches,
			datastore.And(
				datastore.Eq("operatorUUID", viewer),
				datastore.In("type", []string{"block", "hide"}),
				datastore.Eq("value", target),
			),
			datastore.And(
				datastore.Eq("operatorUUID", target),
				datastore.Eq("type", "block"),
				datastore.Eq("value", viewer),
			),
		)
	}
	if targetUID > 0 {
		branches = append(branches, datastore.And(
			datastore.Eq("operatorUid", targetUID),
			datastore.Eq("value", viewer),
			datastore.Eq("type", "block"),
		))
	}
	type ruleRow struct {
		Type  string `store:"type"`
		Owner string `store:"operatorUUID"`
		UID   *int64 `store:"operatorUid"`
		Value string `store:"value"`
	}
	var rules []ruleRow
	if err := ds.Collection("blocklists").Find(
		ctx,
		datastore.Or(branches...),
		datastore.FindOptions{Projection: []string{"type", "operatorUUID", "operatorUid", "value"}},
		&rules,
	); err != nil {
		return state, err
	}
	for _, rule := range rules {
		if target != "" && rule.Owner == viewer && rule.Value == target {
			if rule.Type == "hide" {
				state.Hidden = true
			} else {
				state.Blocked = true
			}
		}
		if rule.Type == "block" && rule.Value == viewer {
			if (target != "" && rule.Owner == target) || (targetUID > 0 && rule.UID != nil && *rule.UID == targetUID) {
				state.ByOther = true
			}
		}
	}
	return state, nil
}

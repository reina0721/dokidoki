package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

type vaultDoc struct {
	EntryID           string `bson:"entryId"`
	Kind              string `bson:"kind"`
	Number            int64  `bson:"number"`
	Status            string `bson:"status"`
	Tier              string `bson:"tier"`
	AssignedAccountID string `bson:"assignedAccountId,omitempty"`
	Note              string `bson:"note,omitempty"`
	CreatedBy         string `bson:"createdBy,omitempty"`
	CreatedAt         int64  `bson:"createdAt"`
	UpdatedAt         int64  `bson:"updatedAt"`
	ClaimedAt         *int64 `bson:"claimedAt,omitempty"`
}

func (d vaultDoc) toAPI() api.VaultEntry {
	return api.VaultEntry{
		EntryID:           d.EntryID,
		Kind:              d.Kind,
		Number:            d.Number,
		Status:            d.Status,
		Tier:              d.Tier,
		AssignedAccountID: d.AssignedAccountID,
		Note:              d.Note,
		CreatedBy:         d.CreatedBy,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		ClaimedAt:         d.ClaimedAt,
	}
}

type skipRuleDoc struct {
	RuleID      string  `bson:"ruleId"`
	Kind        string  `bson:"kind"`
	PatternType string  `bson:"patternType"`
	Start       int64   `bson:"start,omitempty"`
	End         int64   `bson:"end,omitempty"`
	Suffix      string  `bson:"suffix,omitempty"`
	MinDigits   int     `bson:"minDigits,omitempty"`
	Numbers     []int64 `bson:"numbers,omitempty"`
	Enabled     bool    `bson:"enabled"`
	Note        string  `bson:"note,omitempty"`
	UpdatedBy   string  `bson:"updatedBy,omitempty"`
	UpdatedAt   int64   `bson:"updatedAt"`
}

func (d skipRuleDoc) toAPI() api.SkipRule {
	return api.SkipRule{
		RuleID:      d.RuleID,
		Kind:        d.Kind,
		PatternType: d.PatternType,
		Start:       d.Start,
		End:         d.End,
		Suffix:      d.Suffix,
		MinDigits:   d.MinDigits,
		Numbers:     slices.Clone(d.Numbers),
		Enabled:     d.Enabled,
		Note:        d.Note,
		UpdatedBy:   d.UpdatedBy,
		UpdatedAt:   d.UpdatedAt,
	}
}

type voucherDoc struct {
	VoucherID           string   `bson:"voucherId"`
	VoucherCode         string   `bson:"voucherCode"`
	TargetUID           *int64   `bson:"targetUid,omitempty"`
	AllowedTiers        []string `bson:"allowedTiers,omitempty"`
	OwnerAccountID      string   `bson:"ownerAccountId,omitempty"`
	Status              string   `bson:"status"`
	RedeemedByAccountID string   `bson:"redeemedByAccountId,omitempty"`
	RedeemedUID         *int64   `bson:"redeemedUid,omitempty"`
	PreviousUID         *int64   `bson:"previousUid,omitempty"`
	Note                string   `bson:"note,omitempty"`
	IssuedBy            string   `bson:"issuedBy,omitempty"`
	ExpiresAt           *int64   `bson:"expiresAt,omitempty"`
	CreatedAt           int64    `bson:"createdAt"`
	RedeemedAt          *int64   `bson:"redeemedAt,omitempty"`
}

func (d voucherDoc) toAPI() api.Voucher {
	return api.Voucher{
		VoucherID:           d.VoucherID,
		VoucherCode:         d.VoucherCode,
		TargetUID:           d.TargetUID,
		AllowedTiers:        slices.Clone(d.AllowedTiers),
		OwnerAccountID:      d.OwnerAccountID,
		Status:              d.Status,
		RedeemedByAccountID: d.RedeemedByAccountID,
		RedeemedUID:         d.RedeemedUID,
		PreviousUID:         d.PreviousUID,
		Note:                d.Note,
		IssuedBy:            d.IssuedBy,
		ExpiresAt:           d.ExpiresAt,
		CreatedAt:           d.CreatedAt,
		RedeemedAt:          d.RedeemedAt,
	}
}

type handleDoc struct {
	AccountID        string `bson:"accountId"`
	UID              int64  `bson:"uid"`
	Handle           string `bson:"handle"`
	NormalizedHandle string `bson:"normalizedHandle"`
	CreatedAt        int64  `bson:"createdAt"`
	UpdatedAt        int64  `bson:"updatedAt"`
}

func (d handleDoc) toAPI() api.HandleRecord {
	return api.HandleRecord{
		AccountID:        d.AccountID,
		UID:              d.UID,
		Handle:           d.Handle,
		NormalizedHandle: d.NormalizedHandle,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
)

// OptionalTimestamp decodes an optional expiry timestamp supplied as either an
// RFC3339 string or positive Unix millisecond integer (null, empty string, or 0 means permanent).
type OptionalTimestamp struct {
	Set   bool
	Value int64
}

func (t *OptionalTimestamp) UnmarshalJSON(data []byte) error {
	t.Set = true
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		t.Value = 0
		return nil
	}
	if trimmed[0] == '"' {
		var raw string
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return err
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			t.Value = 0
			return nil
		}
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, raw)
		}
		if err != nil {
			return errors.New("invalid timestamp format")
		}
		t.Value = parsed.UTC().UnixMilli()
		return nil
	}
	n, err := strconv.ParseInt(string(trimmed), 10, 64)
	if err != nil || n < 0 {
		return errors.New("invalid unix millisecond timestamp")
	}
	t.Value = n
	return nil
}

type SubmitApplicationRequest struct {
	Tier              string   `json:"tier"`
	Title             string   `json:"title"`
	Category          string   `json:"category"`
	EvidenceNote      string   `json:"evidenceNote"`
	EvidenceAssetKeys []string `json:"evidenceAssetKeys"`
}

type ApproveApplicationRequest struct {
	ReviewNote string            `json:"reviewNote"`
	ExpiresAt  OptionalTimestamp `json:"expiresAt"`
}

type RejectApplicationRequest struct {
	ReviewNote string `json:"reviewNote"`
}

type GrantVerificationRequest struct {
	Tier      string            `json:"tier"`
	Title     string            `json:"title"`
	Category  string            `json:"category"`
	ExpiresAt OptionalTimestamp `json:"expiresAt"`
}

type VerificationData struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid"`
	Tier      string `json:"tier"`
	Title     string `json:"title"`
	Category  string `json:"category,omitempty"`
	GrantedBy string `json:"grantedBy,omitempty"`
	GrantedAt string `json:"grantedAt"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

type ApplicationData struct {
	ApplicationID     string   `json:"applicationId"`
	AccountID         string   `json:"accountId"`
	UID               int64    `json:"uid"`
	Tier              string   `json:"tier"`
	Title             string   `json:"title"`
	Category          string   `json:"category,omitempty"`
	EvidenceNote      string   `json:"evidenceNote"`
	EvidenceAssetKeys []string `json:"evidenceAssetKeys"`
	Status            string   `json:"status"`
	ReviewNote        string   `json:"reviewNote,omitempty"`
	ReviewerAccountID string   `json:"reviewerAccountId,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	ReviewedAt        string   `json:"reviewedAt,omitempty"`
}

type MyVerificationData struct {
	Active       *VerificationData `json:"active"`
	Applications []ApplicationData `json:"applications"`
}

type ApprovalResultData struct {
	Application  ApplicationData  `json:"application"`
	Verification VerificationData `json:"verification"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toVerificationData(v api.Verification) VerificationData {
	return VerificationData{
		AccountID: v.AccountID,
		UID:       v.UID,
		Tier:      v.Tier,
		Title:     v.Title,
		Category:  v.Category,
		GrantedBy: v.GrantedBy,
		GrantedAt: formatMillis(v.GrantedAt),
		ExpiresAt: formatMillis(v.ExpiresAt),
	}
}

func toApplicationData(a api.Application) ApplicationData {
	keys := a.EvidenceAssetKeys
	if keys == nil {
		keys = []string{}
	}
	return ApplicationData{
		ApplicationID:     a.ApplicationID,
		AccountID:         a.AccountID,
		UID:               a.UID,
		Tier:              a.Tier,
		Title:             a.Title,
		Category:          a.Category,
		EvidenceNote:      a.EvidenceNote,
		EvidenceAssetKeys: keys,
		Status:            a.Status,
		ReviewNote:        a.ReviewNote,
		ReviewerAccountID: a.ReviewerAccountID,
		CreatedAt:         formatMillis(a.CreatedAt),
		ReviewedAt:        formatMillis(a.ReviewedAt),
	}
}

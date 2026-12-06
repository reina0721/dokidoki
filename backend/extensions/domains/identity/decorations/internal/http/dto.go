package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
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

type UpdateEquippedRequest struct {
	AvatarFrameItemID   string `json:"avatarFrameItemId"`
	SpaceBgItemID       string `json:"spaceBgItemId"`
	CommentBubbleItemID string `json:"commentBubbleItemId"`
	NicknameColorItemID string `json:"nicknameColorItemId"`
	FanBadgeItemID      string `json:"fanBadgeItemId"`
}

type UpsertCatalogRequest struct {
	ItemID      string `json:"itemId"`
	Slot        string `json:"slot"`
	Name        string `json:"name"`
	Description string `json:"description"`
	AssetKey    string `json:"assetKey"`
	ColorHex    string `json:"colorHex"`
	FreeForAll  bool   `json:"freeForAll"`
	Active      *bool  `json:"active"`
}

type GrantDecorationRequest struct {
	ItemID    string            `json:"itemId"`
	ExpiresAt OptionalTimestamp `json:"expiresAt"`
	Source    string            `json:"source"`
}

type CatalogItemData struct {
	ItemID      string `json:"itemId"`
	Slot        string `json:"slot"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	AssetKey    string `json:"assetKey,omitempty"`
	ColorHex    string `json:"colorHex,omitempty"`
	FreeForAll  bool   `json:"freeForAll"`
	Active      bool   `json:"active"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

type UserDecorationData struct {
	ItemID      string `json:"itemId"`
	Slot        string `json:"slot"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	AssetKey    string `json:"assetKey,omitempty"`
	ColorHex    string `json:"colorHex,omitempty"`
	GrantedAt   string `json:"grantedAt"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	Expired     bool   `json:"expired"`
	Source      string `json:"source,omitempty"`
}

type EquippedData struct {
	AvatarFrameItemID   string `json:"avatarFrameItemId,omitempty"`
	SpaceBgItemID       string `json:"spaceBgItemId,omitempty"`
	CommentBubbleItemID string `json:"commentBubbleItemId,omitempty"`
	NicknameColorItemID string `json:"nicknameColorItemId,omitempty"`
	FanBadgeItemID      string `json:"fanBadgeItemId,omitempty"`
	UpdatedAt           string `json:"updatedAt,omitempty"`
}

type MyDecorationsData struct {
	Items    []UserDecorationData `json:"items"`
	Equipped EquippedData         `json:"equipped"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toCatalogItemData(c api.CatalogItem) CatalogItemData {
	return CatalogItemData{
		ItemID:      c.ItemID,
		Slot:        c.Slot,
		Name:        c.Name,
		Description: c.Description,
		AssetKey:    c.AssetKey,
		ColorHex:    c.ColorHex,
		FreeForAll:  c.FreeForAll,
		Active:      c.Active,
		CreatedAt:   formatMillis(c.CreatedAt),
		UpdatedAt:   formatMillis(c.UpdatedAt),
	}
}

func toUserDecorationData(u api.UserDecoration) UserDecorationData {
	return UserDecorationData{
		ItemID:      u.ItemID,
		Slot:        u.Slot,
		Name:        u.Name,
		Description: u.Description,
		AssetKey:    u.AssetKey,
		ColorHex:    u.ColorHex,
		GrantedAt:   formatMillis(u.GrantedAt),
		ExpiresAt:   formatMillis(u.ExpiresAt),
		Expired:     u.Expired,
		Source:      u.Source,
	}
}

func toEquippedData(e api.EquippedState) EquippedData {
	return EquippedData{
		AvatarFrameItemID:   e.AvatarFrameItemID,
		SpaceBgItemID:       e.SpaceBgItemID,
		CommentBubbleItemID: e.CommentBubbleItemID,
		NicknameColorItemID: e.NicknameColorItemID,
		FanBadgeItemID:      e.FanBadgeItemID,
		UpdatedAt:           formatMillis(e.UpdatedAt),
	}
}

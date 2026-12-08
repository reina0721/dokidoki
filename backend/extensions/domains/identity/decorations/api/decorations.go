// Package api defines the storage-neutral domain contracts for digital decorations and stickers.
package api

import (
	"context"
	"errors"
)

const (
	SlotAvatarFrame   = "avatar_frame"
	SlotSpaceBg       = "space_bg"
	SlotCommentBubble = "comment_bubble"
	SlotNicknameColor = "nickname_color"
	SlotFanBadge      = "fan_badge"
	SlotSticker       = "sticker"
)

var (
	ErrItemNotFound = errors.New("decoration item not found")
	ErrSlotMismatch = errors.New("decoration item does not match target slot")
	ErrNotOwned     = errors.New("user does not own decoration item")
	ErrItemExpired  = errors.New("decoration item grant has expired")
	ErrInvalidSlot  = errors.New("invalid decoration slot")
	ErrInvalidInput = errors.New("invalid decoration input")
)

// ValidSlot reports whether slot is a recognized decoration or sticker catalog slot.
func ValidSlot(slot string) bool {
	switch slot {
	case SlotAvatarFrame, SlotSpaceBg, SlotCommentBubble, SlotNicknameColor, SlotFanBadge, SlotSticker:
		return true
	default:
		return false
	}
}

// EquippedDecorations is the narrow cross-leaf projection exposed via decorations.equipped@1.0.0.
// Declared as an unnamed struct alias so sibling consumers bind statically without
// importing decorations/api.
type EquippedDecorations = struct {
	AvatarFrame   string
	SpaceBg       string
	CommentBubble string
	NicknameColor string
	FanBadge      string
}

// DecorationReader exposes batched active equipped decoration lookups.
type DecorationReader interface {
	BatchEquippedByAccountIDs(ctx context.Context, accountIDs []string) (map[string]EquippedDecorations, error)
}

// StickerValidator verifies whether an account is entitled to use a sticker ID.
type StickerValidator interface {
	StickerAllowed(ctx context.Context, accountID, stickerID string) (bool, error)
}

// DecorationCatalogSummary is the narrow catalog projection exposed via decorations.grants@1.0.0.
// Declared as an unnamed struct alias so sibling consumers bind statically without
// importing decorations/api.
type DecorationCatalogSummary = struct {
	ItemID     string
	Slot       string
	Name       string
	AssetKey   string
	ColorHex   string
	FreeForAll bool
	Active     bool
}

// GrantItemsInput carries batch grant parameters for decorations.grants@1.0.0.
type GrantItemsInput = struct {
	AccountID    string
	ItemIDs      []string
	DurationDays int // 0 means permanent
	Source       string
	Now          int64
}

// DecorationGrantResult summarizes a granted or monotonically extended decoration item.
type DecorationGrantResult = struct {
	ItemID    string
	Slot      string
	GrantedAt int64
	ExpiresAt int64
}

// GrantService exposes catalog lookup, monotonic batch granting, and batch revocation
// via decorations.grants@1.0.0.
type GrantService interface {
	BatchCatalogItems(ctx context.Context, itemIDs []string) (map[string]DecorationCatalogSummary, error)
	GrantItems(ctx context.Context, in GrantItemsInput) ([]DecorationGrantResult, error)
	RevokeItems(ctx context.Context, accountID string, itemIDs []string) (int, error)
}

// CatalogItem describes a decoration or sticker definition in decoration-catalog.
type CatalogItem struct {
	ItemID      string
	Slot        string
	Name        string
	Description string
	AssetKey    string
	ColorHex    string
	FreeForAll  bool
	Active      bool
	CreatedAt   int64
	UpdatedAt   int64
}

// UserDecoration describes a user's owned backpack item with expiry status.
type UserDecoration struct {
	AccountID   string
	ItemID      string
	Slot        string
	Name        string
	Description string
	AssetKey    string
	ColorHex    string
	GrantedAt   int64
	ExpiresAt   int64
	Expired     bool
	Source      string
}

// EquippedState holds the currently equipped decoration item IDs per slot.
type EquippedState struct {
	AvatarFrameItemID   string
	SpaceBgItemID       string
	CommentBubbleItemID string
	NicknameColorItemID string
	FanBadgeItemID      string
	UpdatedAt           int64
}

// UpsertCatalogInput carries admin input for creating or updating a catalog item.
type UpsertCatalogInput struct {
	ItemID      string
	Slot        string
	Name        string
	Description string
	AssetKey    string
	ColorHex    string
	FreeForAll  bool
	Active      bool
}

// GrantDecorationInput carries admin input for granting a catalog item to a user.
type GrantDecorationInput struct {
	AccountID string
	ItemID    string
	ExpiresAt int64 // 0 means permanent
	Source    string
}

// EquipInput specifies the exact item IDs a user wishes to equip per slot (empty clears slot).
type EquipInput struct {
	AvatarFrameItemID   string
	SpaceBgItemID       string
	CommentBubbleItemID string
	NicknameColorItemID string
	FanBadgeItemID      string
}

// Store is the persistence contract owned by domains.decorations.
type Store interface {
	DecorationReader
	StickerValidator
	GrantService
	ListCatalog(ctx context.Context, slot string) ([]CatalogItem, error)
	UpsertCatalog(ctx context.Context, in UpsertCatalogInput) (CatalogItem, error)
	DeleteCatalog(ctx context.Context, itemID string) (bool, error)
	GetMyDecorations(ctx context.Context, accountID string) ([]UserDecoration, EquippedState, error)
	Equip(ctx context.Context, accountID string, in EquipInput) (EquippedState, error)
	Grant(ctx context.Context, in GrantDecorationInput) (UserDecoration, error)
	Revoke(ctx context.Context, accountID, itemID string) (bool, error)
	AnonymizeAccount(ctx context.Context, accountID string) error
	ExportAccountData(ctx context.Context, accountID string) ([]byte, error)
}

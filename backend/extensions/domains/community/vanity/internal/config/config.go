// Package config declares the dynamic runtimecfg schema for namespace "vanity"
// and validates personal /@handle naming and voucher defaults.
package config

import (
	"context"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

const (
	Namespace = "vanity"

	DefaultHandleMinLength          = 3
	DefaultHandleMaxLength          = 24
	DefaultHandleAllowHyphen        = true
	DefaultHandleAllowUnderscore    = true
	DefaultHandleChangeCooldownDays = 0
	DefaultVoucherExpiryDays        = 30

	MinHandleLengthCap          = 2
	MaxHandleLengthCap          = 64
	MaxHandleChangeCooldownDays = 365
	MaxVoucherExpiryDays        = 3650
)

// Settings holds effective runtime configuration for domains.vanity.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	HandleMinLength          int
	HandleMaxLength          int
	HandleAllowHyphen        bool
	HandleAllowUnderscore    bool
	HandleChangeCooldownDays int
	ReservedHandles          []string
	VoucherDefaultExpiryDays int
}

// DefaultReservedHandles returns the baseline reserved system handles.
func DefaultReservedHandles() []string {
	return []string{
		"admin",
		"api",
		"system",
		"support",
		"root",
		"staff",
		"mod",
		"moderator",
		"official",
		"dokidoki",
		"help",
		"about",
		"settings",
		"me",
		"login",
		"register",
		"logout",
		"auth",
		"console",
		"studio",
		"search",
		"explore",
		"feed",
		"home",
		"null",
		"undefined",
	}
}

// Defaults returns the baseline vanity configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		HandleMinLength:          DefaultHandleMinLength,
		HandleMaxLength:          DefaultHandleMaxLength,
		HandleAllowHyphen:        DefaultHandleAllowHyphen,
		HandleAllowUnderscore:    DefaultHandleAllowUnderscore,
		HandleChangeCooldownDays: DefaultHandleChangeCooldownDays,
		ReservedHandles:          DefaultReservedHandles(),
		VoucherDefaultExpiryDays: DefaultVoucherExpiryDays,
	}
}

// Load reads namespace "vanity" from reader and normalizes values to safe bounds.
func Load(ctx context.Context, reader runtimecfg.Reader) Settings {
	def := Defaults()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded)
}

func normalize(s Settings) Settings {
	def := Defaults()
	if s.HandleMinLength < MinHandleLengthCap {
		s.HandleMinLength = def.HandleMinLength
	}
	if s.HandleMinLength > MaxHandleLengthCap {
		s.HandleMinLength = MaxHandleLengthCap
	}
	if s.HandleMaxLength < s.HandleMinLength {
		s.HandleMaxLength = max(s.HandleMinLength, def.HandleMaxLength)
	}
	if s.HandleMaxLength > MaxHandleLengthCap {
		s.HandleMaxLength = MaxHandleLengthCap
	}
	if s.HandleChangeCooldownDays < 0 {
		s.HandleChangeCooldownDays = 0
	}
	if s.HandleChangeCooldownDays > MaxHandleChangeCooldownDays {
		s.HandleChangeCooldownDays = MaxHandleChangeCooldownDays
	}
	if s.VoucherDefaultExpiryDays < 1 {
		s.VoucherDefaultExpiryDays = def.VoucherDefaultExpiryDays
	}
	if s.VoucherDefaultExpiryDays > MaxVoucherExpiryDays {
		s.VoucherDefaultExpiryDays = MaxVoucherExpiryDays
	}
	cleaned := make([]string, 0, len(s.ReservedHandles))
	for _, raw := range s.ReservedHandles {
		h := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "@"))
		if h != "" && !slices.Contains(cleaned, h) {
			cleaned = append(cleaned, h)
		}
	}
	s.ReservedHandles = cleaned
	return s
}

func isCoreReservedHandle(normalized string) bool {
	switch normalized {
	case "admin", "api", "system", "support", "root", "staff", "official", "auth", "console", "me", "settings", "login", "register", "logout":
		return true
	default:
		return false
	}
}

// IsReservedHandle reports whether normalized is blocked by built-in or runtimecfg reserved lists.
func IsReservedHandle(normalized string, cfg Settings) bool {
	if isCoreReservedHandle(normalized) {
		return true
	}
	return slices.Contains(cfg.ReservedHandles, normalized)
}

// ValidateAndNormalizeHandle checks handle length, ASCII charset, edge characters, and reserved words.
func ValidateAndNormalizeHandle(raw string, cfg Settings) (display string, normalized string, err error) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if len(trimmed) < cfg.HandleMinLength || len(trimmed) > cfg.HandleMaxLength {
		return "", "", api.ErrInvalidInput
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		isHyphen := c == '-' && cfg.HandleAllowHyphen
		isUnderscore := c == '_' && cfg.HandleAllowUnderscore
		if !isLetter && !isDigit && !isHyphen && !isUnderscore {
			return "", "", api.ErrInvalidInput
		}
		if (i == 0 || i == len(trimmed)-1) && (c == '-' || c == '_') {
			return "", "", api.ErrInvalidInput
		}
	}
	norm := strings.ToLower(trimmed)
	// Purely numeric handles are disallowed so handles cannot visually impersonate raw numeric UIDs.
	allDigits := true
	for i := 0; i < len(norm); i++ {
		if norm[i] < '0' || norm[i] > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return "", "", api.ErrInvalidInput
	}
	if IsReservedHandle(norm, cfg) {
		return "", "", api.ErrReservedHandle
	}
	return trimmed, norm, nil
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "vanity".
func SchemaSpec() runtimecfg.SchemaSpec {
	minLenLow := float64(MinHandleLengthCap)
	minLenHigh := 32.0
	maxLenLow := 3.0
	maxLenHigh := float64(MaxHandleLengthCap)
	minZero := 0.0
	maxCooldown := float64(MaxHandleChangeCooldownDays)
	minOne := 1.0
	maxExpiry := float64(MaxVoucherExpiryDays)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.vanity",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "handleMinLength",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultHandleMinLength,
				Min:            &minLenLow,
				Max:            &minLenHigh,
				HotReload:      true,
				DescriptionKey: "vanity.cfg_handle_min_length",
			},
			{
				Key:            "handleMaxLength",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultHandleMaxLength,
				Min:            &maxLenLow,
				Max:            &maxLenHigh,
				HotReload:      true,
				DescriptionKey: "vanity.cfg_handle_max_length",
			},
			{
				Key:            "handleAllowHyphen",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultHandleAllowHyphen,
				HotReload:      true,
				DescriptionKey: "vanity.cfg_handle_allow_hyphen",
			},
			{
				Key:            "handleAllowUnderscore",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultHandleAllowUnderscore,
				HotReload:      true,
				DescriptionKey: "vanity.cfg_handle_allow_underscore",
			},
			{
				Key:            "handleChangeCooldownDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultHandleChangeCooldownDays,
				Min:            &minZero,
				Max:            &maxCooldown,
				HotReload:      true,
				DescriptionKey: "vanity.cfg_handle_change_cooldown_days",
			},
			{
				Key:            "reservedHandles",
				Type:           runtimecfg.TypeStringList,
				Default:        DefaultReservedHandles(),
				HotReload:      true,
				DescriptionKey: "vanity.cfg_reserved_handles",
			},
			{
				Key:            "voucherDefaultExpiryDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultVoucherExpiryDays,
				Min:            &minOne,
				Max:            &maxExpiry,
				HotReload:      true,
				DescriptionKey: "vanity.cfg_voucher_default_expiry_days",
			},
		},
	}
}

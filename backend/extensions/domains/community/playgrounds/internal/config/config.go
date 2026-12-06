// Package config declares the dynamic runtimecfg schema for namespace "playgrounds"
// and loads normalized anti-alt, festival-theme, airdrop, and time-capsule limits.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "playgrounds"

	DefaultFestivalKillSwitch         = false
	DefaultFestivalCacheTTLSeconds    = 30
	DefaultRaffleMinAccountAgeDays    = 7
	DefaultRaffleMinLevel             = 1
	DefaultRaffleMaxWinners           = 100
	DefaultAirdropMaxPassphraseLength = 64
	DefaultTimeCapsuleMaxContentRunes = 4000
	DefaultTimeCapsuleMaxFutureDays   = 3650

	MinFestivalCacheTTLSeconds    = 5
	MaxFestivalCacheTTLSeconds    = 300
	MaxRaffleMinAccountAgeDays    = 3650
	MaxRaffleMinLevel             = 100
	MaxRaffleWinnersCap           = 1000
	MinAirdropPassphraseLength    = 4
	MaxAirdropPassphraseLengthCap = 128
	MinTimeCapsuleContentRunes    = 100
	MaxTimeCapsuleContentRunesCap = 20000
	MaxTimeCapsuleFutureDaysCap   = 36500
)

// Settings holds effective dynamic settings for domains.playgrounds.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	FestivalKillSwitch         bool
	FestivalCacheTTLSeconds    int
	RaffleMinAccountAgeDays    int
	RaffleMinLevel             int
	RaffleMaxWinners           int
	AirdropMaxPassphraseLength int
	TimeCapsuleMaxContentRunes int
	TimeCapsuleMaxFutureDays   int
}

// Defaults returns the baseline playgrounds configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		FestivalKillSwitch:         DefaultFestivalKillSwitch,
		FestivalCacheTTLSeconds:    DefaultFestivalCacheTTLSeconds,
		RaffleMinAccountAgeDays:    DefaultRaffleMinAccountAgeDays,
		RaffleMinLevel:             DefaultRaffleMinLevel,
		RaffleMaxWinners:           DefaultRaffleMaxWinners,
		AirdropMaxPassphraseLength: DefaultAirdropMaxPassphraseLength,
		TimeCapsuleMaxContentRunes: DefaultTimeCapsuleMaxContentRunes,
		TimeCapsuleMaxFutureDays:   DefaultTimeCapsuleMaxFutureDays,
	}
}

// Load reads namespace "playgrounds" from reader and normalizes out-of-range values to safe bounds.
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
	if s.FestivalCacheTTLSeconds < MinFestivalCacheTTLSeconds {
		s.FestivalCacheTTLSeconds = def.FestivalCacheTTLSeconds
	}
	if s.FestivalCacheTTLSeconds > MaxFestivalCacheTTLSeconds {
		s.FestivalCacheTTLSeconds = MaxFestivalCacheTTLSeconds
	}
	if s.RaffleMinAccountAgeDays < 0 {
		s.RaffleMinAccountAgeDays = 0
	}
	if s.RaffleMinAccountAgeDays > MaxRaffleMinAccountAgeDays {
		s.RaffleMinAccountAgeDays = MaxRaffleMinAccountAgeDays
	}
	if s.RaffleMinLevel < 0 {
		s.RaffleMinLevel = 0
	}
	if s.RaffleMinLevel > MaxRaffleMinLevel {
		s.RaffleMinLevel = MaxRaffleMinLevel
	}
	if s.RaffleMaxWinners < 1 {
		s.RaffleMaxWinners = def.RaffleMaxWinners
	}
	if s.RaffleMaxWinners > MaxRaffleWinnersCap {
		s.RaffleMaxWinners = MaxRaffleWinnersCap
	}
	if s.AirdropMaxPassphraseLength < MinAirdropPassphraseLength {
		s.AirdropMaxPassphraseLength = def.AirdropMaxPassphraseLength
	}
	if s.AirdropMaxPassphraseLength > MaxAirdropPassphraseLengthCap {
		s.AirdropMaxPassphraseLength = MaxAirdropPassphraseLengthCap
	}
	if s.TimeCapsuleMaxContentRunes < MinTimeCapsuleContentRunes {
		s.TimeCapsuleMaxContentRunes = def.TimeCapsuleMaxContentRunes
	}
	if s.TimeCapsuleMaxContentRunes > MaxTimeCapsuleContentRunesCap {
		s.TimeCapsuleMaxContentRunes = MaxTimeCapsuleContentRunesCap
	}
	if s.TimeCapsuleMaxFutureDays < 1 {
		s.TimeCapsuleMaxFutureDays = def.TimeCapsuleMaxFutureDays
	}
	if s.TimeCapsuleMaxFutureDays > MaxTimeCapsuleFutureDaysCap {
		s.TimeCapsuleMaxFutureDays = MaxTimeCapsuleFutureDaysCap
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "playgrounds".
func SchemaSpec() runtimecfg.SchemaSpec {
	minCache := float64(MinFestivalCacheTTLSeconds)
	maxCache := float64(MaxFestivalCacheTTLSeconds)
	minZero := 0.0
	minOne := 1.0
	maxAge := float64(MaxRaffleMinAccountAgeDays)
	maxLvl := float64(MaxRaffleMinLevel)
	maxWinners := float64(MaxRaffleWinnersCap)
	minPass := float64(MinAirdropPassphraseLength)
	maxPass := float64(MaxAirdropPassphraseLengthCap)
	minRunes := float64(MinTimeCapsuleContentRunes)
	maxRunes := float64(MaxTimeCapsuleContentRunesCap)
	maxFuture := float64(MaxTimeCapsuleFutureDaysCap)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.playgrounds",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "festivalKillSwitch",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultFestivalKillSwitch,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_festival_kill_switch",
			},
			{
				Key:            "festivalCacheTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFestivalCacheTTLSeconds,
				Min:            &minCache,
				Max:            &maxCache,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_festival_cache_ttl_seconds",
			},
			{
				Key:            "raffleMinAccountAgeDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRaffleMinAccountAgeDays,
				Min:            &minZero,
				Max:            &maxAge,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_raffle_min_account_age_days",
			},
			{
				Key:            "raffleMinLevel",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRaffleMinLevel,
				Min:            &minZero,
				Max:            &maxLvl,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_raffle_min_level",
			},
			{
				Key:            "raffleMaxWinners",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRaffleMaxWinners,
				Min:            &minOne,
				Max:            &maxWinners,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_raffle_max_winners",
			},
			{
				Key:            "airdropMaxPassphraseLength",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAirdropMaxPassphraseLength,
				Min:            &minPass,
				Max:            &maxPass,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_airdrop_max_passphrase_length",
			},
			{
				Key:            "timeCapsuleMaxContentRunes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultTimeCapsuleMaxContentRunes,
				Min:            &minRunes,
				Max:            &maxRunes,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_time_capsule_max_content_runes",
			},
			{
				Key:            "timeCapsuleMaxFutureDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultTimeCapsuleMaxFutureDays,
				Min:            &minOne,
				Max:            &maxFuture,
				HotReload:      true,
				DescriptionKey: "playgrounds.cfg_time_capsule_max_future_days",
			},
		},
	}
}

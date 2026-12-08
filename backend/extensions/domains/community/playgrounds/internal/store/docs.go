package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

type achievementDefDoc struct {
	AchievementID     string `store:"achievementId"`
	Title             string `store:"title"`
	Description       string `store:"description,omitempty"`
	ClueText          string `store:"clueText,omitempty"`
	IconKey           string `store:"iconKey,omitempty"`
	Category          string `store:"category,omitempty"`
	CertPrefix        string `store:"certPrefix,omitempty"`
	CriteriaType      string `store:"criteriaType"`
	MinAccountAgeDays int    `store:"minAccountAgeDays,omitempty"`
	MaxUID            int64  `store:"maxUid,omitempty"`
	ClaimCodeHash     string `store:"claimCodeHash,omitempty"`
	MaxSupply         int64  `store:"maxSupply,omitempty"`
	UnlockCount       int64  `store:"unlockCount"`
	Hidden            bool   `store:"hidden,omitempty"`
	Enabled           bool   `store:"enabled"`
	SortOrder         int    `store:"sortOrder,omitempty"`
	CreatedBy         string `store:"createdBy,omitempty"`
	CreatedAt         int64  `store:"createdAt"`
	UpdatedAt         int64  `store:"updatedAt"`
}

func (d achievementDefDoc) toAPI() api.AchievementDefinition {
	return api.AchievementDefinition{
		AchievementID:     d.AchievementID,
		Title:             d.Title,
		Description:       d.Description,
		ClueText:          d.ClueText,
		IconKey:           d.IconKey,
		Category:          d.Category,
		CertPrefix:        d.CertPrefix,
		CriteriaType:      d.CriteriaType,
		MinAccountAgeDays: d.MinAccountAgeDays,
		MaxUID:            d.MaxUID,
		ClaimCodeHash:     d.ClaimCodeHash,
		MaxSupply:         d.MaxSupply,
		UnlockCount:       d.UnlockCount,
		Hidden:            d.Hidden,
		Enabled:           d.Enabled,
		SortOrder:         d.SortOrder,
		CreatedBy:         d.CreatedBy,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
	}
}

type achievementUnlockDoc struct {
	UnlockID      string `store:"unlockId"`
	AchievementID string `store:"achievementId"`
	AccountID     string `store:"accountId"`
	UID           int64  `store:"uid"`
	CertNumber    int64  `store:"certNumber"`
	CertLabel     string `store:"certLabel"`
	CertCode      string `store:"certCode"`
	GrantedBy     string `store:"grantedBy,omitempty"`
	Reason        string `store:"reason,omitempty"`
	UnlockedAt    int64  `store:"unlockedAt"`
}

func (d achievementUnlockDoc) toAPI() api.AchievementUnlock {
	return api.AchievementUnlock{
		UnlockID:      d.UnlockID,
		AchievementID: d.AchievementID,
		AccountID:     d.AccountID,
		UID:           d.UID,
		CertNumber:    d.CertNumber,
		CertLabel:     d.CertLabel,
		CertCode:      d.CertCode,
		GrantedBy:     d.GrantedBy,
		Reason:        d.Reason,
		UnlockedAt:    d.UnlockedAt,
	}
}

type floorRaffleDoc struct {
	RaffleID          string `store:"raffleId"`
	CreatorAccountID  string `store:"creatorAccountId"`
	CreatorUID        int64  `store:"creatorUid"`
	TargetType        string `store:"targetType"`
	TargetRef         string `store:"targetRef"`
	Title             string `store:"title"`
	Description       string `store:"description,omitempty"`
	DrawMode          string `store:"drawMode"`
	TailNumbers       []int  `store:"tailNumbers,omitempty"`
	WinnerCount       int    `store:"winnerCount"`
	DrawAt            int64  `store:"drawAt"`
	MinAccountAgeDays int    `store:"minAccountAgeDays,omitempty"`
	MinLevel          int    `store:"minLevel,omitempty"`
	DedupeByAccount   bool   `store:"dedupeByAccount"`
	PublicSeed        string `store:"publicSeed,omitempty"`
	Status            string `store:"status"`
	CreatedAt         int64  `store:"createdAt"`
	UpdatedAt         int64  `store:"updatedAt"`
	DrawnAt           *int64 `store:"drawnAt,omitempty"`
}

func (d floorRaffleDoc) toAPI() api.FloorRaffle {
	return api.FloorRaffle{
		RaffleID:          d.RaffleID,
		CreatorAccountID:  d.CreatorAccountID,
		CreatorUID:        d.CreatorUID,
		TargetType:        d.TargetType,
		TargetRef:         d.TargetRef,
		Title:             d.Title,
		Description:       d.Description,
		DrawMode:          d.DrawMode,
		TailNumbers:       slices.Clone(d.TailNumbers),
		WinnerCount:       d.WinnerCount,
		DrawAt:            d.DrawAt,
		MinAccountAgeDays: d.MinAccountAgeDays,
		MinLevel:          d.MinLevel,
		DedupeByAccount:   d.DedupeByAccount,
		PublicSeed:        d.PublicSeed,
		Status:            d.Status,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		DrawnAt:           d.DrawnAt,
	}
}

type raffleWinnerDoc struct {
	Rank      int    `store:"rank"`
	Floor     int64  `store:"floor"`
	CommentID string `store:"commentId,omitempty"`
	AccountID string `store:"accountId"`
	UID       int64  `store:"uid"`
	ProofHash string `store:"proofHash"`
}

type floorRaffleResultDoc struct {
	RaffleID              string            `store:"raffleId"`
	DrawMode              string            `store:"drawMode"`
	PublicSeed            string            `store:"publicSeed,omitempty"`
	EffectiveSeed         string            `store:"effectiveSeed"`
	VerificationAlgorithm string            `store:"verificationAlgorithm"`
	ResultDigest          string            `store:"resultDigest"`
	TotalCandidates       int               `store:"totalCandidates"`
	EligibleCandidates    int               `store:"eligibleCandidates"`
	FilteredAltCount      int               `store:"filteredAltCount"`
	Winners               []raffleWinnerDoc `store:"winners"`
	DrawnByAccountID      string            `store:"drawnByAccountId"`
	DrawnAt               int64             `store:"drawnAt"`
}

func (d floorRaffleResultDoc) toAPI() api.FloorRaffleOutcome {
	winners := make([]api.RaffleWinner, 0, len(d.Winners))
	for _, w := range d.Winners {
		winners = append(winners, api.RaffleWinner{
			Rank:      w.Rank,
			Floor:     w.Floor,
			CommentID: w.CommentID,
			AccountID: w.AccountID,
			UID:       w.UID,
			ProofHash: w.ProofHash,
		})
	}
	return api.FloorRaffleOutcome{
		RaffleID:              d.RaffleID,
		DrawMode:              d.DrawMode,
		PublicSeed:            d.PublicSeed,
		EffectiveSeed:         d.EffectiveSeed,
		VerificationAlgorithm: d.VerificationAlgorithm,
		ResultDigest:          d.ResultDigest,
		TotalCandidates:       d.TotalCandidates,
		EligibleCandidates:    d.EligibleCandidates,
		FilteredAltCount:      d.FilteredAltCount,
		Winners:               winners,
		DrawnByAccountID:      d.DrawnByAccountID,
		DrawnAt:               d.DrawnAt,
	}
}

type festivalThemeDoc struct {
	ThemeID          string  `store:"themeId"`
	Name             string  `store:"name"`
	Description      string  `store:"description,omitempty"`
	LogoURL          string  `store:"logoUrl,omitempty"`
	ParticlePreset   string  `store:"particlePreset,omitempty"`
	ProgressIconURL  string  `store:"progressIconUrl,omitempty"`
	SkinKey          string  `store:"skinKey,omitempty"`
	AccentColor      string  `store:"accentColor,omitempty"`
	BannerText       string  `store:"bannerText,omitempty"`
	Priority         int     `store:"priority"`
	StartAt          int64   `store:"startAt"`
	EndAt            int64   `store:"endAt"`
	Enabled          bool    `store:"enabled"`
	KillSwitch       bool    `store:"killSwitch"`
	PreviewOnly      bool    `store:"previewOnly,omitempty"`
	PreviewAllowUIDs []int64 `store:"previewAllowUids,omitempty"`
	Version          int64   `store:"version"`
	UpdatedBy        string  `store:"updatedBy,omitempty"`
	CreatedAt        int64   `store:"createdAt"`
	UpdatedAt        int64   `store:"updatedAt"`
}

func (d festivalThemeDoc) toAPI() api.FestivalTheme {
	return api.FestivalTheme{
		ThemeID:          d.ThemeID,
		Name:             d.Name,
		Description:      d.Description,
		LogoURL:          d.LogoURL,
		ParticlePreset:   d.ParticlePreset,
		ProgressIconURL:  d.ProgressIconURL,
		SkinKey:          d.SkinKey,
		AccentColor:      d.AccentColor,
		BannerText:       d.BannerText,
		Priority:         d.Priority,
		StartAt:          d.StartAt,
		EndAt:            d.EndAt,
		Enabled:          d.Enabled,
		KillSwitch:       d.KillSwitch,
		PreviewOnly:      d.PreviewOnly,
		PreviewAllowUIDs: slices.Clone(d.PreviewAllowUIDs),
		Version:          d.Version,
		UpdatedBy:        d.UpdatedBy,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

type airdropDoc struct {
	AirdropID         string `store:"airdropId"`
	Title             string `store:"title"`
	Description       string `store:"description,omitempty"`
	PassphraseHash    string `store:"passphraseHash"`
	PassphraseHint    string `store:"passphraseHint,omitempty"`
	RewardType        string `store:"rewardType"`
	RewardRef         string `store:"rewardRef"`
	TotalQuota        int64  `store:"totalQuota"`
	RemainingQuota    int64  `store:"remainingQuota"`
	MinAccountAgeDays int    `store:"minAccountAgeDays,omitempty"`
	Enabled           bool   `store:"enabled"`
	StartAt           int64  `store:"startAt"`
	EndAt             int64  `store:"endAt"`
	CreatedBy         string `store:"createdBy,omitempty"`
	CreatedAt         int64  `store:"createdAt"`
	UpdatedAt         int64  `store:"updatedAt"`
}

func (d airdropDoc) toAPI() api.PassphraseAirdrop {
	return api.PassphraseAirdrop{
		AirdropID:         d.AirdropID,
		Title:             d.Title,
		Description:       d.Description,
		PassphraseHash:    d.PassphraseHash,
		PassphraseHint:    d.PassphraseHint,
		RewardType:        d.RewardType,
		RewardRef:         d.RewardRef,
		TotalQuota:        d.TotalQuota,
		RemainingQuota:    d.RemainingQuota,
		MinAccountAgeDays: d.MinAccountAgeDays,
		Enabled:           d.Enabled,
		StartAt:           d.StartAt,
		EndAt:             d.EndAt,
		CreatedBy:         d.CreatedBy,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
	}
}

type airdropClaimDoc struct {
	ClaimID    string `store:"claimId"`
	AirdropID  string `store:"airdropId"`
	AccountID  string `store:"accountId"`
	UID        int64  `store:"uid"`
	RewardType string `store:"rewardType"`
	RewardRef  string `store:"rewardRef"`
	ClaimedAt  int64  `store:"claimedAt"`
}

func (d airdropClaimDoc) toAPI() api.AirdropClaim {
	return api.AirdropClaim{
		ClaimID:    d.ClaimID,
		AirdropID:  d.AirdropID,
		AccountID:  d.AccountID,
		UID:        d.UID,
		RewardType: d.RewardType,
		RewardRef:  d.RewardRef,
		ClaimedAt:  d.ClaimedAt,
	}
}

type timeCapsuleDoc struct {
	CapsuleID     string `store:"capsuleId"`
	AccountID     string `store:"accountId"`
	UID           int64  `store:"uid"`
	Title         string `store:"title"`
	Visibility    string `store:"visibility"`
	UnlockAt      int64  `store:"unlockAt"`
	SealedPayload string `store:"sealedPayload"`
	SealedSummary string `store:"sealedSummary,omitempty"`
	CreatedAt     int64  `store:"createdAt"`
	UpdatedAt     int64  `store:"updatedAt"`
}

func (d timeCapsuleDoc) toAPI() api.TimeCapsule {
	return api.TimeCapsule{
		CapsuleID:     d.CapsuleID,
		AccountID:     d.AccountID,
		UID:           d.UID,
		Title:         d.Title,
		Visibility:    d.Visibility,
		UnlockAt:      d.UnlockAt,
		SealedPayload: d.SealedPayload,
		SealedSummary: d.SealedSummary,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

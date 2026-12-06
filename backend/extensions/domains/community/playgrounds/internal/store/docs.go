package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

type achievementDefDoc struct {
	AchievementID     string `bson:"achievementId"`
	Title             string `bson:"title"`
	Description       string `bson:"description,omitempty"`
	ClueText          string `bson:"clueText,omitempty"`
	IconKey           string `bson:"iconKey,omitempty"`
	Category          string `bson:"category,omitempty"`
	CertPrefix        string `bson:"certPrefix,omitempty"`
	CriteriaType      string `bson:"criteriaType"`
	MinAccountAgeDays int    `bson:"minAccountAgeDays,omitempty"`
	MaxUID            int64  `bson:"maxUid,omitempty"`
	ClaimCodeHash     string `bson:"claimCodeHash,omitempty"`
	MaxSupply         int64  `bson:"maxSupply,omitempty"`
	UnlockCount       int64  `bson:"unlockCount"`
	Hidden            bool   `bson:"hidden,omitempty"`
	Enabled           bool   `bson:"enabled"`
	SortOrder         int    `bson:"sortOrder,omitempty"`
	CreatedBy         string `bson:"createdBy,omitempty"`
	CreatedAt         int64  `bson:"createdAt"`
	UpdatedAt         int64  `bson:"updatedAt"`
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
	UnlockID      string `bson:"unlockId"`
	AchievementID string `bson:"achievementId"`
	AccountID     string `bson:"accountId"`
	UID           int64  `bson:"uid"`
	CertNumber    int64  `bson:"certNumber"`
	CertLabel     string `bson:"certLabel"`
	CertCode      string `bson:"certCode"`
	GrantedBy     string `bson:"grantedBy,omitempty"`
	Reason        string `bson:"reason,omitempty"`
	UnlockedAt    int64  `bson:"unlockedAt"`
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
	RaffleID          string `bson:"raffleId"`
	CreatorAccountID  string `bson:"creatorAccountId"`
	CreatorUID        int64  `bson:"creatorUid"`
	TargetType        string `bson:"targetType"`
	TargetRef         string `bson:"targetRef"`
	Title             string `bson:"title"`
	Description       string `bson:"description,omitempty"`
	DrawMode          string `bson:"drawMode"`
	TailNumbers       []int  `bson:"tailNumbers,omitempty"`
	WinnerCount       int    `bson:"winnerCount"`
	DrawAt            int64  `bson:"drawAt"`
	MinAccountAgeDays int    `bson:"minAccountAgeDays,omitempty"`
	MinLevel          int    `bson:"minLevel,omitempty"`
	DedupeByAccount   bool   `bson:"dedupeByAccount"`
	PublicSeed        string `bson:"publicSeed,omitempty"`
	Status            string `bson:"status"`
	CreatedAt         int64  `bson:"createdAt"`
	UpdatedAt         int64  `bson:"updatedAt"`
	DrawnAt           *int64 `bson:"drawnAt,omitempty"`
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
	Rank      int    `bson:"rank"`
	Floor     int64  `bson:"floor"`
	CommentID string `bson:"commentId,omitempty"`
	AccountID string `bson:"accountId"`
	UID       int64  `bson:"uid"`
	ProofHash string `bson:"proofHash"`
}

type floorRaffleResultDoc struct {
	RaffleID              string            `bson:"raffleId"`
	DrawMode              string            `bson:"drawMode"`
	PublicSeed            string            `bson:"publicSeed,omitempty"`
	EffectiveSeed         string            `bson:"effectiveSeed"`
	VerificationAlgorithm string            `bson:"verificationAlgorithm"`
	ResultDigest          string            `bson:"resultDigest"`
	TotalCandidates       int               `bson:"totalCandidates"`
	EligibleCandidates    int               `bson:"eligibleCandidates"`
	FilteredAltCount      int               `bson:"filteredAltCount"`
	Winners               []raffleWinnerDoc `bson:"winners"`
	DrawnByAccountID      string            `bson:"drawnByAccountId"`
	DrawnAt               int64             `bson:"drawnAt"`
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
	ThemeID          string  `bson:"themeId"`
	Name             string  `bson:"name"`
	Description      string  `bson:"description,omitempty"`
	LogoURL          string  `bson:"logoUrl,omitempty"`
	ParticlePreset   string  `bson:"particlePreset,omitempty"`
	ProgressIconURL  string  `bson:"progressIconUrl,omitempty"`
	SkinKey          string  `bson:"skinKey,omitempty"`
	AccentColor      string  `bson:"accentColor,omitempty"`
	BannerText       string  `bson:"bannerText,omitempty"`
	Priority         int     `bson:"priority"`
	StartAt          int64   `bson:"startAt"`
	EndAt            int64   `bson:"endAt"`
	Enabled          bool    `bson:"enabled"`
	KillSwitch       bool    `bson:"killSwitch"`
	PreviewOnly      bool    `bson:"previewOnly,omitempty"`
	PreviewAllowUIDs []int64 `bson:"previewAllowUids,omitempty"`
	Version          int64   `bson:"version"`
	UpdatedBy        string  `bson:"updatedBy,omitempty"`
	CreatedAt        int64   `bson:"createdAt"`
	UpdatedAt        int64   `bson:"updatedAt"`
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
	AirdropID         string `bson:"airdropId"`
	Title             string `bson:"title"`
	Description       string `bson:"description,omitempty"`
	PassphraseHash    string `bson:"passphraseHash"`
	PassphraseHint    string `bson:"passphraseHint,omitempty"`
	RewardType        string `bson:"rewardType"`
	RewardRef         string `bson:"rewardRef"`
	TotalQuota        int64  `bson:"totalQuota"`
	RemainingQuota    int64  `bson:"remainingQuota"`
	MinAccountAgeDays int    `bson:"minAccountAgeDays,omitempty"`
	Enabled           bool   `bson:"enabled"`
	StartAt           int64  `bson:"startAt"`
	EndAt             int64  `bson:"endAt"`
	CreatedBy         string `bson:"createdBy,omitempty"`
	CreatedAt         int64  `bson:"createdAt"`
	UpdatedAt         int64  `bson:"updatedAt"`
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
	ClaimID    string `bson:"claimId"`
	AirdropID  string `bson:"airdropId"`
	AccountID  string `bson:"accountId"`
	UID        int64  `bson:"uid"`
	RewardType string `bson:"rewardType"`
	RewardRef  string `bson:"rewardRef"`
	ClaimedAt  int64  `bson:"claimedAt"`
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
	CapsuleID     string `bson:"capsuleId"`
	AccountID     string `bson:"accountId"`
	UID           int64  `bson:"uid"`
	Title         string `bson:"title"`
	Visibility    string `bson:"visibility"`
	UnlockAt      int64  `bson:"unlockAt"`
	SealedPayload string `bson:"sealedPayload"`
	SealedSummary string `bson:"sealedSummary,omitempty"`
	CreatedAt     int64  `bson:"createdAt"`
	UpdatedAt     int64  `bson:"updatedAt"`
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

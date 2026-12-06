package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

// --- Achievements DTOs ---

type achievementCatalogDTO struct {
	AchievementID     string  `json:"achievementId"`
	Title             string  `json:"title"`
	Description       string  `json:"description,omitempty"`
	ClueText          string  `json:"clueText,omitempty"`
	IconKey           string  `json:"iconKey,omitempty"`
	Category          string  `json:"category,omitempty"`
	CertPrefix        string  `json:"certPrefix,omitempty"`
	CriteriaType      string  `json:"criteriaType"`
	MinAccountAgeDays int     `json:"minAccountAgeDays,omitempty"`
	MaxUID            int64   `json:"maxUid,omitempty"`
	MaxSupply         int64   `json:"maxSupply,omitempty"`
	UnlockCount       int64   `json:"unlockCount"`
	UnlockRate        float64 `json:"unlockRate"`
	Hidden            bool    `json:"hidden"`
	Enabled           bool    `json:"enabled"`
	SortOrder         int     `json:"sortOrder,omitempty"`
	CreatedAt         int64   `json:"createdAt"`
	UpdatedAt         int64   `json:"updatedAt"`
}

type achievementUnlockDTO struct {
	UnlockID      string `json:"unlockId"`
	AchievementID string `json:"achievementId"`
	Title         string `json:"title,omitempty"`
	Description   string `json:"description,omitempty"`
	IconKey       string `json:"iconKey,omitempty"`
	Category      string `json:"category,omitempty"`
	AccountID     string `json:"accountId"`
	UID           int64  `json:"uid"`
	CertNumber    int64  `json:"certNumber"`
	CertLabel     string `json:"certLabel"`
	CertCode      string `json:"certCode"`
	GrantedBy     string `json:"grantedBy,omitempty"`
	Reason        string `json:"reason,omitempty"`
	UnlockedAt    int64  `json:"unlockedAt"`
}

type claimAchievementRequest struct {
	ClaimCode string `json:"claimCode,omitempty"`
}

type createAchievementRequest struct {
	AchievementID     string `json:"achievementId"`
	Title             string `json:"title"`
	Description       string `json:"description,omitempty"`
	ClueText          string `json:"clueText,omitempty"`
	IconKey           string `json:"iconKey,omitempty"`
	Category          string `json:"category,omitempty"`
	CertPrefix        string `json:"certPrefix,omitempty"`
	CriteriaType      string `json:"criteriaType"`
	MinAccountAgeDays int    `json:"minAccountAgeDays,omitempty"`
	MaxUID            int64  `json:"maxUid,omitempty"`
	ClaimCode         string `json:"claimCode,omitempty"`
	MaxSupply         int64  `json:"maxSupply,omitempty"`
	Hidden            bool   `json:"hidden,omitempty"`
	Enabled           *bool  `json:"enabled,omitempty"`
	SortOrder         int    `json:"sortOrder,omitempty"`
}

type patchAchievementRequest struct {
	Title             *string `json:"title,omitempty"`
	Description       *string `json:"description,omitempty"`
	ClueText          *string `json:"clueText,omitempty"`
	IconKey           *string `json:"iconKey,omitempty"`
	Category          *string `json:"category,omitempty"`
	CertPrefix        *string `json:"certPrefix,omitempty"`
	CriteriaType      *string `json:"criteriaType,omitempty"`
	MinAccountAgeDays *int    `json:"minAccountAgeDays,omitempty"`
	MaxUID            *int64  `json:"maxUid,omitempty"`
	ClaimCode         *string `json:"claimCode,omitempty"`
	MaxSupply         *int64  `json:"maxSupply,omitempty"`
	Hidden            *bool   `json:"hidden,omitempty"`
	Enabled           *bool   `json:"enabled,omitempty"`
	SortOrder         *int    `json:"sortOrder,omitempty"`
}

type grantAchievementRequest struct {
	AccountID string `json:"accountId,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// --- Raffle DTOs ---

type createRaffleRequest struct {
	TargetType        string `json:"targetType"`
	TargetRef         string `json:"targetRef"`
	Title             string `json:"title"`
	Description       string `json:"description,omitempty"`
	DrawMode          string `json:"drawMode"`
	TailNumbers       []int  `json:"tailNumbers,omitempty"`
	WinnerCount       int    `json:"winnerCount"`
	DrawAt            int64  `json:"drawAt"`
	MinAccountAgeDays int    `json:"minAccountAgeDays,omitempty"`
	MinLevel          int    `json:"minLevel,omitempty"`
	DedupeByAccount   *bool  `json:"dedupeByAccount,omitempty"`
	PublicSeed        string `json:"publicSeed,omitempty"`
}

type floorCandidateRequest struct {
	Floor            int64  `json:"floor"`
	CommentID        string `json:"commentId,omitempty"`
	AccountID        string `json:"accountId"`
	UID              int64  `json:"uid"`
	AccountCreatedAt int64  `json:"accountCreatedAt,omitempty"`
	UserLevel        int    `json:"userLevel,omitempty"`
	Deleted          bool   `json:"deleted,omitempty"`
}

type drawRaffleRequest struct {
	Entries []floorCandidateRequest `json:"entries,omitempty"`
}

type raffleWinnerDTO struct {
	Rank      int    `json:"rank"`
	Floor     int64  `json:"floor"`
	CommentID string `json:"commentId,omitempty"`
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid"`
	ProofHash string `json:"proofHash"`
}

type raffleOutcomeDTO struct {
	RaffleID              string            `json:"raffleId"`
	DrawMode              string            `json:"drawMode"`
	PublicSeed            string            `json:"publicSeed,omitempty"`
	EffectiveSeed         string            `json:"effectiveSeed"`
	VerificationAlgorithm string            `json:"verificationAlgorithm"`
	ResultDigest          string            `json:"resultDigest"`
	TotalCandidates       int               `json:"totalCandidates"`
	EligibleCandidates    int               `json:"eligibleCandidates"`
	FilteredAltCount      int               `json:"filteredAltCount"`
	Winners               []raffleWinnerDTO `json:"winners"`
	DrawnByAccountID      string            `json:"drawnByAccountId"`
	DrawnAt               int64             `json:"drawnAt"`
}

type floorRaffleDTO struct {
	RaffleID          string            `json:"raffleId"`
	CreatorAccountID  string            `json:"creatorAccountId"`
	CreatorUID        int64             `json:"creatorUid"`
	TargetType        string            `json:"targetType"`
	TargetRef         string            `json:"targetRef"`
	Title             string            `json:"title"`
	Description       string            `json:"description,omitempty"`
	DrawMode          string            `json:"drawMode"`
	TailNumbers       []int             `json:"tailNumbers,omitempty"`
	WinnerCount       int               `json:"winnerCount"`
	DrawAt            int64             `json:"drawAt"`
	MinAccountAgeDays int               `json:"minAccountAgeDays"`
	MinLevel          int               `json:"minLevel"`
	DedupeByAccount   bool              `json:"dedupeByAccount"`
	PublicSeed        string            `json:"publicSeed,omitempty"`
	Status            string            `json:"status"`
	CreatedAt         int64             `json:"createdAt"`
	UpdatedAt         int64             `json:"updatedAt"`
	DrawnAt           *int64            `json:"drawnAt,omitempty"`
	Result            *raffleOutcomeDTO `json:"result,omitempty"`
}

// --- Festival Theme DTOs ---

type festivalThemeDTO struct {
	ThemeID          string  `json:"themeId"`
	Name             string  `json:"name"`
	Description      string  `json:"description,omitempty"`
	LogoURL          string  `json:"logoUrl,omitempty"`
	ParticlePreset   string  `json:"particlePreset,omitempty"`
	ProgressIconURL  string  `json:"progressIconUrl,omitempty"`
	SkinKey          string  `json:"skinKey,omitempty"`
	AccentColor      string  `json:"accentColor,omitempty"`
	BannerText       string  `json:"bannerText,omitempty"`
	Priority         int     `json:"priority"`
	StartAt          int64   `json:"startAt"`
	EndAt            int64   `json:"endAt"`
	Enabled          bool    `json:"enabled"`
	KillSwitch       bool    `json:"killSwitch"`
	PreviewOnly      bool    `json:"previewOnly"`
	PreviewAllowUIDs []int64 `json:"previewAllowUids,omitempty"`
	Version          int64   `json:"version"`
	CreatedAt        int64   `json:"createdAt"`
	UpdatedAt        int64   `json:"updatedAt"`
}

type activeFestivalThemeReply struct {
	Active       bool              `json:"active"`
	KillSwitched bool              `json:"killSwitched,omitempty"`
	Theme        *festivalThemeDTO `json:"theme,omitempty"`
}

type createFestivalThemeRequest struct {
	ThemeID          string  `json:"themeId"`
	Name             string  `json:"name"`
	Description      string  `json:"description,omitempty"`
	LogoURL          string  `json:"logoUrl,omitempty"`
	ParticlePreset   string  `json:"particlePreset,omitempty"`
	ProgressIconURL  string  `json:"progressIconUrl,omitempty"`
	SkinKey          string  `json:"skinKey,omitempty"`
	AccentColor      string  `json:"accentColor,omitempty"`
	BannerText       string  `json:"bannerText,omitempty"`
	Priority         int     `json:"priority,omitempty"`
	StartAt          int64   `json:"startAt"`
	EndAt            int64   `json:"endAt"`
	Enabled          *bool   `json:"enabled,omitempty"`
	KillSwitch       bool    `json:"killSwitch,omitempty"`
	PreviewOnly      bool    `json:"previewOnly,omitempty"`
	PreviewAllowUIDs []int64 `json:"previewAllowUids,omitempty"`
}

type patchFestivalThemeRequest struct {
	Name             *string  `json:"name,omitempty"`
	Description      *string  `json:"description,omitempty"`
	LogoURL          *string  `json:"logoUrl,omitempty"`
	ParticlePreset   *string  `json:"particlePreset,omitempty"`
	ProgressIconURL  *string  `json:"progressIconUrl,omitempty"`
	SkinKey          *string  `json:"skinKey,omitempty"`
	AccentColor      *string  `json:"accentColor,omitempty"`
	BannerText       *string  `json:"bannerText,omitempty"`
	Priority         *int     `json:"priority,omitempty"`
	StartAt          *int64   `json:"startAt,omitempty"`
	EndAt            *int64   `json:"endAt,omitempty"`
	Enabled          *bool    `json:"enabled,omitempty"`
	KillSwitch       *bool    `json:"killSwitch,omitempty"`
	PreviewOnly      *bool    `json:"previewOnly,omitempty"`
	PreviewAllowUIDs *[]int64 `json:"previewAllowUids,omitempty"`
}

// --- Passphrase Airdrop DTOs ---

type airdropAdminDTO struct {
	AirdropID         string `json:"airdropId"`
	Title             string `json:"title"`
	Description       string `json:"description,omitempty"`
	PassphraseHint    string `json:"passphraseHint,omitempty"`
	RewardType        string `json:"rewardType"`
	RewardRef         string `json:"rewardRef"`
	TotalQuota        int64  `json:"totalQuota"`
	RemainingQuota    int64  `json:"remainingQuota"`
	MinAccountAgeDays int    `json:"minAccountAgeDays"`
	Enabled           bool   `json:"enabled"`
	StartAt           int64  `json:"startAt"`
	EndAt             int64  `json:"endAt"`
	CreatedAt         int64  `json:"createdAt"`
	UpdatedAt         int64  `json:"updatedAt"`
}

type createAirdropRequest struct {
	AirdropID         string `json:"airdropId,omitempty"`
	Title             string `json:"title"`
	Description       string `json:"description,omitempty"`
	Passphrase        string `json:"passphrase"`
	PassphraseHint    string `json:"passphraseHint,omitempty"`
	RewardType        string `json:"rewardType"`
	RewardRef         string `json:"rewardRef,omitempty"`
	TotalQuota        int64  `json:"totalQuota"`
	MinAccountAgeDays int    `json:"minAccountAgeDays,omitempty"`
	Enabled           *bool  `json:"enabled,omitempty"`
	StartAt           int64  `json:"startAt"`
	EndAt             int64  `json:"endAt"`
}

type patchAirdropRequest struct {
	Title             *string `json:"title,omitempty"`
	Description       *string `json:"description,omitempty"`
	Passphrase        *string `json:"passphrase,omitempty"`
	PassphraseHint    *string `json:"passphraseHint,omitempty"`
	RewardType        *string `json:"rewardType,omitempty"`
	RewardRef         *string `json:"rewardRef,omitempty"`
	RemainingQuota    *int64  `json:"remainingQuota,omitempty"`
	MinAccountAgeDays *int    `json:"minAccountAgeDays,omitempty"`
	Enabled           *bool   `json:"enabled,omitempty"`
	StartAt           *int64  `json:"startAt,omitempty"`
	EndAt             *int64  `json:"endAt,omitempty"`
}

type claimAirdropRequest struct {
	Passphrase string `json:"passphrase"`
}

type airdropClaimReply struct {
	ClaimID        string `json:"claimId"`
	AirdropID      string `json:"airdropId"`
	Title          string `json:"title"`
	RewardType     string `json:"rewardType"`
	RewardRef      string `json:"rewardRef"`
	RemainingQuota int64  `json:"remainingQuota"`
	ClaimedAt      int64  `json:"claimedAt"`
}

// --- Time Capsule DTOs ---

type createTimeCapsuleRequest struct {
	Title         string `json:"title"`
	Visibility    string `json:"visibility,omitempty"`
	UnlockAt      int64  `json:"unlockAt"`
	Content       string `json:"content"`
	SealedSummary string `json:"sealedSummary,omitempty"`
}

type timeCapsuleDTO struct {
	CapsuleID        string `json:"capsuleId"`
	UID              int64  `json:"uid"`
	Title            string `json:"title"`
	Visibility       string `json:"visibility"`
	UnlockAt         int64  `json:"unlockAt"`
	Unlocked         bool   `json:"unlocked"`
	RemainingSeconds int64  `json:"remainingSeconds"`
	SealedSummary    string `json:"sealedSummary,omitempty"`
	Content          string `json:"content,omitempty"`
	CreatedAt        int64  `json:"createdAt"`
	UpdatedAt        int64  `json:"updatedAt"`
}

func toAchievementCatalogDTO(d api.AchievementDefinition, totalUnlocks int64) achievementCatalogDTO {
	var rate float64
	if d.MaxSupply > 0 {
		rate = float64(d.UnlockCount) / float64(d.MaxSupply)
	} else if totalUnlocks > 0 {
		rate = float64(d.UnlockCount) / float64(totalUnlocks)
	}
	if rate > 1 {
		rate = 1
	}
	return achievementCatalogDTO{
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
		MaxSupply:         d.MaxSupply,
		UnlockCount:       d.UnlockCount,
		UnlockRate:        rate,
		Hidden:            d.Hidden,
		Enabled:           d.Enabled,
		SortOrder:         d.SortOrder,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
	}
}

func toAchievementUnlockDTO(u api.AchievementUnlock, def *api.AchievementDefinition) achievementUnlockDTO {
	dto := achievementUnlockDTO{
		UnlockID:      u.UnlockID,
		AchievementID: u.AchievementID,
		AccountID:     u.AccountID,
		UID:           u.UID,
		CertNumber:    u.CertNumber,
		CertLabel:     u.CertLabel,
		CertCode:      u.CertCode,
		GrantedBy:     u.GrantedBy,
		Reason:        u.Reason,
		UnlockedAt:    u.UnlockedAt,
	}
	if def != nil {
		dto.Title = def.Title
		dto.Description = def.Description
		dto.IconKey = def.IconKey
		dto.Category = def.Category
	}
	return dto
}

func toRaffleOutcomeDTO(o api.FloorRaffleOutcome) raffleOutcomeDTO {
	winners := make([]raffleWinnerDTO, 0, len(o.Winners))
	for _, w := range o.Winners {
		winners = append(winners, raffleWinnerDTO{
			Rank:      w.Rank,
			Floor:     w.Floor,
			CommentID: w.CommentID,
			AccountID: w.AccountID,
			UID:       w.UID,
			ProofHash: w.ProofHash,
		})
	}
	return raffleOutcomeDTO{
		RaffleID:              o.RaffleID,
		DrawMode:              o.DrawMode,
		PublicSeed:            o.PublicSeed,
		EffectiveSeed:         o.EffectiveSeed,
		VerificationAlgorithm: o.VerificationAlgorithm,
		ResultDigest:          o.ResultDigest,
		TotalCandidates:       o.TotalCandidates,
		EligibleCandidates:    o.EligibleCandidates,
		FilteredAltCount:      o.FilteredAltCount,
		Winners:               winners,
		DrawnByAccountID:      o.DrawnByAccountID,
		DrawnAt:               o.DrawnAt,
	}
}

func toFloorRaffleDTO(r api.FloorRaffle, outcome *api.FloorRaffleOutcome) floorRaffleDTO {
	dto := floorRaffleDTO{
		RaffleID:          r.RaffleID,
		CreatorAccountID:  r.CreatorAccountID,
		CreatorUID:        r.CreatorUID,
		TargetType:        r.TargetType,
		TargetRef:         r.TargetRef,
		Title:             r.Title,
		Description:       r.Description,
		DrawMode:          r.DrawMode,
		TailNumbers:       r.TailNumbers,
		WinnerCount:       r.WinnerCount,
		DrawAt:            r.DrawAt,
		MinAccountAgeDays: r.MinAccountAgeDays,
		MinLevel:          r.MinLevel,
		DedupeByAccount:   r.DedupeByAccount,
		PublicSeed:        r.PublicSeed,
		Status:            r.Status,
		CreatedAt:         r.CreatedAt,
		UpdatedAt:         r.UpdatedAt,
		DrawnAt:           r.DrawnAt,
	}
	if outcome != nil {
		out := toRaffleOutcomeDTO(*outcome)
		dto.Result = &out
	}
	return dto
}

func toFestivalThemeDTO(t api.FestivalTheme) festivalThemeDTO {
	return festivalThemeDTO{
		ThemeID:          t.ThemeID,
		Name:             t.Name,
		Description:      t.Description,
		LogoURL:          t.LogoURL,
		ParticlePreset:   t.ParticlePreset,
		ProgressIconURL:  t.ProgressIconURL,
		SkinKey:          t.SkinKey,
		AccentColor:      t.AccentColor,
		BannerText:       t.BannerText,
		Priority:         t.Priority,
		StartAt:          t.StartAt,
		EndAt:            t.EndAt,
		Enabled:          t.Enabled,
		KillSwitch:       t.KillSwitch,
		PreviewOnly:      t.PreviewOnly,
		PreviewAllowUIDs: t.PreviewAllowUIDs,
		Version:          t.Version,
		CreatedAt:        t.CreatedAt,
		UpdatedAt:        t.UpdatedAt,
	}
}

func toAirdropAdminDTO(a api.PassphraseAirdrop) airdropAdminDTO {
	return airdropAdminDTO{
		AirdropID:         a.AirdropID,
		Title:             a.Title,
		Description:       a.Description,
		PassphraseHint:    a.PassphraseHint,
		RewardType:        a.RewardType,
		RewardRef:         a.RewardRef,
		TotalQuota:        a.TotalQuota,
		RemainingQuota:    a.RemainingQuota,
		MinAccountAgeDays: a.MinAccountAgeDays,
		Enabled:           a.Enabled,
		StartAt:           a.StartAt,
		EndAt:             a.EndAt,
		CreatedAt:         a.CreatedAt,
		UpdatedAt:         a.UpdatedAt,
	}
}

func toTimeCapsuleDTO(tc api.TimeCapsule, now int64) timeCapsuleDTO {
	unlocked := now >= tc.UnlockAt
	var remaining int64
	if !unlocked {
		diff := tc.UnlockAt - now
		remaining = (diff + 999) / 1000
	}
	dto := timeCapsuleDTO{
		CapsuleID:        tc.CapsuleID,
		UID:              tc.UID,
		Title:            tc.Title,
		Visibility:       tc.Visibility,
		UnlockAt:         tc.UnlockAt,
		Unlocked:         unlocked,
		RemainingSeconds: remaining,
		SealedSummary:    tc.SealedSummary,
		CreatedAt:        tc.CreatedAt,
		UpdatedAt:        tc.UpdatedAt,
	}
	// Strictly redact sealedPayload until now >= unlockAt!
	if unlocked {
		dto.Content = tc.SealedPayload
	}
	return dto
}

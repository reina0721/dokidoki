package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
)

// PlaygroundsStore implements api.Store on engine-agnostic datastore collections owned by domains.playgrounds.
type PlaygroundsStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *PlaygroundsStore) col(name string) datastore.Collection {
	return s.Store.Collection(name)
}

func (s *PlaygroundsStore) newID() (string, error) {
	return entropy.UUIDv7(s.Random)
}

func (s *PlaygroundsStore) nextCertSequence(ctx context.Context, achievementID string) (int64, error) {
	key := "playgrounds_ach:" + achievementID
	var highest struct {
		Number int64 `store:"certNumber"`
	}
	err := s.col(colAchievementUnlocks).FindOne(ctx, datastore.And(datastore.Eq("achievementId", achievementID), datastore.Gt("certNumber", int64(0))), datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("certNumber")}, Projection: []string{"certNumber"}}, &highest)
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return 0, err
	}
	if highest.Number > 0 {
		if _, err := s.Store.EnsureSequenceAtLeast(ctx, key, highest.Number); err != nil {
			return 0, err
		}
	}
	return s.Store.NextSequence(ctx, key, 1)
}

// --- Achievements ---

func (s *PlaygroundsStore) ListAchievements(ctx context.Context, includeDisabled bool) ([]api.AchievementDefinition, error) {
	filter := datastore.All()
	if !includeDisabled {
		filter = datastore.Eq("enabled", true)
	}
	var rows []achievementDefDoc
	if err := s.col(colAchievementDefs).Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("sortOrder"), datastore.Asc("createdAt")},
	}, &rows); err != nil {
		return nil, err
	}
	out := make([]api.AchievementDefinition, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PlaygroundsStore) GetAchievement(ctx context.Context, achievementID string) (api.AchievementDefinition, bool, error) {
	if achievementID == "" {
		return api.AchievementDefinition{}, false, nil
	}
	var doc achievementDefDoc
	err := s.col(colAchievementDefs).FindOne(ctx, datastore.Eq("achievementId", achievementID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.AchievementDefinition{}, false, nil
	}
	if err != nil {
		return api.AchievementDefinition{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PlaygroundsStore) CreateAchievement(ctx context.Context, in api.CreateAchievementInput) (api.AchievementDefinition, error) {
	id := strings.TrimSpace(in.AchievementID)
	title := strings.TrimSpace(in.Title)
	if id == "" || title == "" || !api.ValidCriteriaType(in.CriteriaType) || in.MaxSupply < 0 {
		return api.AchievementDefinition{}, api.ErrInvalidInput
	}
	claimHash := ""
	if in.CriteriaType == api.CriteriaClaimCode {
		claimHash = api.HashPassphrase(in.ClaimCode)
		if claimHash == "" {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
	}
	doc := achievementDefDoc{
		AchievementID:     id,
		Title:             title,
		Description:       strings.TrimSpace(in.Description),
		ClueText:          strings.TrimSpace(in.ClueText),
		IconKey:           strings.TrimSpace(in.IconKey),
		Category:          strings.TrimSpace(in.Category),
		CertPrefix:        strings.TrimSpace(in.CertPrefix),
		CriteriaType:      in.CriteriaType,
		MinAccountAgeDays: max(0, in.MinAccountAgeDays),
		MaxUID:            max(int64(0), in.MaxUID),
		ClaimCodeHash:     claimHash,
		MaxSupply:         in.MaxSupply,
		UnlockCount:       0,
		Hidden:            in.Hidden,
		Enabled:           in.Enabled,
		SortOrder:         in.SortOrder,
		CreatedBy:         in.ActorAccountID,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	if err := s.col(colAchievementDefs).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.AchievementDefinition{}, api.ErrConflict
		}
		return api.AchievementDefinition{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) PatchAchievement(ctx context.Context, achievementID string, in api.PatchAchievementInput) (api.AchievementDefinition, error) {
	if strings.TrimSpace(achievementID) == "" {
		return api.AchievementDefinition{}, api.ErrInvalidInput
	}
	mut := datastore.NewMutation().Set("updatedAt", in.Now)
	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", v)
	}
	if in.Description != nil {
		mut = mut.Set("description", strings.TrimSpace(*in.Description))
	}
	if in.ClueText != nil {
		mut = mut.Set("clueText", strings.TrimSpace(*in.ClueText))
	}
	if in.IconKey != nil {
		mut = mut.Set("iconKey", strings.TrimSpace(*in.IconKey))
	}
	if in.Category != nil {
		mut = mut.Set("category", strings.TrimSpace(*in.Category))
	}
	if in.CertPrefix != nil {
		mut = mut.Set("certPrefix", strings.TrimSpace(*in.CertPrefix))
	}
	if in.CriteriaType != nil {
		if !api.ValidCriteriaType(*in.CriteriaType) {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		mut = mut.Set("criteriaType", *in.CriteriaType)
	}
	if in.MinAccountAgeDays != nil {
		if *in.MinAccountAgeDays < 0 {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		mut = mut.Set("minAccountAgeDays", *in.MinAccountAgeDays)
	}
	if in.MaxUID != nil {
		if *in.MaxUID < 0 {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		mut = mut.Set("maxUid", *in.MaxUID)
	}
	if in.ClaimCode != nil {
		h := api.HashPassphrase(*in.ClaimCode)
		if h == "" {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		mut = mut.Set("claimCodeHash", h)
	}
	if in.MaxSupply != nil {
		if *in.MaxSupply < 0 {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		mut = mut.Set("maxSupply", *in.MaxSupply)
	}
	if in.Hidden != nil {
		mut = mut.Set("hidden", *in.Hidden)
	}
	if in.Enabled != nil {
		mut = mut.Set("enabled", *in.Enabled)
	}
	if in.SortOrder != nil {
		mut = mut.Set("sortOrder", *in.SortOrder)
	}

	var updated achievementDefDoc
	err := s.col(colAchievementDefs).FindOneAndUpdate(ctx,
		datastore.Eq("achievementId", achievementID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.AchievementDefinition{}, api.ErrNotFound
	}
	if err != nil {
		return api.AchievementDefinition{}, err
	}
	return updated.toAPI(), nil
}

func (s *PlaygroundsStore) DeleteAchievement(ctx context.Context, achievementID string) error {
	if strings.TrimSpace(achievementID) == "" {
		return api.ErrInvalidInput
	}
	deleted, err := s.col(colAchievementDefs).DeleteOne(ctx, datastore.Eq("achievementId", achievementID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *PlaygroundsStore) ListUserAchievements(ctx context.Context, accountID string) ([]api.AchievementUnlock, error) {
	if accountID == "" {
		return []api.AchievementUnlock{}, nil
	}
	var rows []achievementUnlockDoc
	if err := s.col(colAchievementUnlocks).Find(ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Gt("certNumber", int64(0))),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("unlockedAt")},
			Limit: 500,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.AchievementUnlock, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PlaygroundsStore) ListUserAchievementsByUID(ctx context.Context, uid int64) ([]api.AchievementUnlock, error) {
	if uid <= 0 {
		return []api.AchievementUnlock{}, nil
	}
	var rows []achievementUnlockDoc
	if err := s.col(colAchievementUnlocks).Find(ctx,
		datastore.And(datastore.Eq("uid", uid), datastore.Gt("certNumber", int64(0))),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("unlockedAt")},
			Limit: 500,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.AchievementUnlock, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

// UnlockAchievement atomically enforces unique (achievementId, accountId), respects maxSupply
// without oversell, and assigns a globally unique monotonic certNumber (#0001, #0002, ...).
func (s *PlaygroundsStore) UnlockAchievement(ctx context.Context, achievementID, accountID string, uid int64, grantedBy, reason string, now int64) (api.AchievementUnlock, error) {
	if achievementID == "" || accountID == "" || uid <= 0 {
		return api.AchievementUnlock{}, api.ErrInvalidInput
	}
	def, found, err := s.GetAchievement(ctx, achievementID)
	if err != nil {
		return api.AchievementUnlock{}, err
	}
	if !found {
		return api.AchievementUnlock{}, api.ErrNotFound
	}
	if !def.Enabled && grantedBy == "" {
		return api.AchievementUnlock{}, api.ErrDisabled
	}

	unlockID, err := s.newID()
	if err != nil {
		return api.AchievementUnlock{}, err
	}

	// Step 1: Reserve unique (achievementId, accountId) BEFORE touching sequences
	// so concurrent duplicate claims never burn or skip monotonic certificate numbers.
	placeholder := achievementUnlockDoc{
		UnlockID:      unlockID,
		AchievementID: achievementID,
		AccountID:     accountID,
		UID:           uid,
		CertNumber:    0,
		GrantedBy:     grantedBy,
		Reason:        strings.TrimSpace(reason),
		UnlockedAt:    now,
	}
	if err := s.col(colAchievementUnlocks).InsertOne(ctx, placeholder); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.AchievementUnlock{}, api.ErrAlreadyUnlocked
		}
		return api.AchievementUnlock{}, err
	}

	// Step 2: Atomically reserve supply slot when maxSupply > 0.
	if def.MaxSupply > 0 {
		res, incErr := s.col(colAchievementDefs).UpdateOne(ctx,
			datastore.And(datastore.Eq("achievementId", achievementID), datastore.Lt("unlockCount", def.MaxSupply)),
			datastore.NewMutation().Inc("unlockCount", int64(1)).Set("updatedAt", now),
			false,
		)
		if incErr != nil {
			_, _ = s.col(colAchievementUnlocks).DeleteOne(ctx, datastore.Eq("unlockId", unlockID)) // Clean up uncommitted reservation after supply-check failure.
			return api.AchievementUnlock{}, incErr
		}
		if res.Matched != 1 {
			_, _ = s.col(colAchievementUnlocks).DeleteOne(ctx, datastore.Eq("unlockId", unlockID)) // Clean up reservation because limited supply is exhausted.
			return api.AchievementUnlock{}, api.ErrSupplyExhausted
		}
	}

	// Step 3: Allocate globally unique monotonic certificate number via atomic sequence.
	certNum, err := s.nextCertSequence(ctx, achievementID)
	if err != nil {
		_, _ = s.col(colAchievementUnlocks).DeleteOne(ctx, datastore.Eq("unlockId", unlockID)) // Clean up reservation after sequence allocation failure.
		if def.MaxSupply > 0 {
			_, _ = s.col(colAchievementDefs).UpdateOne(ctx, datastore.Eq("achievementId", achievementID), datastore.NewMutation().Inc("unlockCount", int64(-1)), false) // Restore reserved supply slot on sequence failure.
		}
		return api.AchievementUnlock{}, err
	}
	certLabel := api.FormatCertNumber(certNum)
	certCode := api.FormatCertCode(def.CertPrefix, certNum)

	_, err = s.col(colAchievementUnlocks).UpdateOne(ctx,
		datastore.Eq("unlockId", unlockID),
		datastore.NewMutation().
			Set("certNumber", certNum).
			Set("certLabel", certLabel).
			Set("certCode", certCode),
		false,
	)
	if err != nil {
		return api.AchievementUnlock{}, err
	}
	if def.MaxSupply == 0 {
		_, _ = s.col(colAchievementDefs).UpdateOne(ctx,
			datastore.Eq("achievementId", achievementID),
			datastore.NewMutation().Inc("unlockCount", int64(1)).Set("updatedAt", now),
			false,
		) // Best-effort catalog counter increment; unlock document is already durable.
	}

	placeholder.CertNumber = certNum
	placeholder.CertLabel = certLabel
	placeholder.CertCode = certCode
	return placeholder.toAPI(), nil
}

// --- Comment Floor Raffles ---

func (s *PlaygroundsStore) CreateRaffle(ctx context.Context, in api.CreateRaffleInput) (api.FloorRaffle, error) {
	if in.CreatorAccountID == "" || !api.ValidTargetType(in.TargetType) || strings.TrimSpace(in.TargetRef) == "" ||
		strings.TrimSpace(in.Title) == "" || !api.ValidDrawMode(in.DrawMode) || in.WinnerCount < 1 {
		return api.FloorRaffle{}, api.ErrInvalidInput
	}
	if in.DrawMode == api.DrawModeTailNumber && len(in.TailNumbers) == 0 {
		return api.FloorRaffle{}, api.ErrInvalidInput
	}
	raffleID, err := s.newID()
	if err != nil {
		return api.FloorRaffle{}, err
	}
	doc := floorRaffleDoc{
		RaffleID:          raffleID,
		CreatorAccountID:  in.CreatorAccountID,
		CreatorUID:        in.CreatorUID,
		TargetType:        in.TargetType,
		TargetRef:         strings.TrimSpace(in.TargetRef),
		Title:             strings.TrimSpace(in.Title),
		Description:       strings.TrimSpace(in.Description),
		DrawMode:          in.DrawMode,
		TailNumbers:       slices.Clone(in.TailNumbers),
		WinnerCount:       in.WinnerCount,
		DrawAt:            in.DrawAt,
		MinAccountAgeDays: max(0, in.MinAccountAgeDays),
		MinLevel:          max(0, in.MinLevel),
		DedupeByAccount:   in.DedupeByAccount,
		PublicSeed:        strings.TrimSpace(in.PublicSeed),
		Status:            api.RaffleStatusOpen,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	if err := s.col(colFloorRaffles).InsertOne(ctx, doc); err != nil {
		return api.FloorRaffle{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) GetRaffle(ctx context.Context, raffleID string) (api.FloorRaffle, *api.FloorRaffleOutcome, bool, error) {
	if raffleID == "" {
		return api.FloorRaffle{}, nil, false, nil
	}
	var doc floorRaffleDoc
	err := s.col(colFloorRaffles).FindOne(ctx, datastore.Eq("raffleId", raffleID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FloorRaffle{}, nil, false, nil
	}
	if err != nil {
		return api.FloorRaffle{}, nil, false, err
	}
	var resDoc floorRaffleResultDoc
	resErr := s.col(colFloorRaffleResults).FindOne(ctx, datastore.Eq("raffleId", raffleID), datastore.FindOneOptions{}, &resDoc)
	if resErr == nil {
		out := resDoc.toAPI()
		return doc.toAPI(), &out, true, nil
	}
	if !errors.Is(resErr, datastore.ErrNotFound) {
		return api.FloorRaffle{}, nil, false, resErr
	}
	return doc.toAPI(), nil, true, nil
}

func (s *PlaygroundsStore) ListRaffles(ctx context.Context, status string, page, pageSize int) ([]api.FloorRaffle, map[string]api.FloorRaffleOutcome, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	filter := datastore.All()
	if status != "" && status != "all" {
		filter = datastore.Eq("status", status)
	}
	total, err := s.col(colFloorRaffles).Count(ctx, filter)
	if err != nil {
		return nil, nil, 0, err
	}
	var rows []floorRaffleDoc
	if err := s.col(colFloorRaffles).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("raffleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, nil, 0, err
	}
	out := make([]api.FloorRaffle, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toAPI())
		ids = append(ids, r.RaffleID)
	}
	outcomes := map[string]api.FloorRaffleOutcome{}
	if len(ids) > 0 {
		var resRows []floorRaffleResultDoc
		if err := s.col(colFloorRaffleResults).Find(ctx, datastore.In("raffleId", ids), datastore.FindOptions{}, &resRows); err != nil {
			return nil, nil, 0, err
		}
		for _, rr := range resRows {
			outcomes[rr.RaffleID] = rr.toAPI()
		}
	}
	return out, outcomes, total, nil
}

func (s *PlaygroundsStore) SaveRaffleOutcome(ctx context.Context, outcome api.FloorRaffleOutcome) (api.FloorRaffleOutcome, error) {
	if outcome.RaffleID == "" {
		return api.FloorRaffleOutcome{}, api.ErrInvalidInput
	}
	winners := make([]raffleWinnerDoc, 0, len(outcome.Winners))
	for _, w := range outcome.Winners {
		winners = append(winners, raffleWinnerDoc{
			Rank:      w.Rank,
			Floor:     w.Floor,
			CommentID: w.CommentID,
			AccountID: w.AccountID,
			UID:       w.UID,
			ProofHash: w.ProofHash,
		})
	}
	resDoc := floorRaffleResultDoc{
		RaffleID:              outcome.RaffleID,
		DrawMode:              outcome.DrawMode,
		PublicSeed:            outcome.PublicSeed,
		EffectiveSeed:         outcome.EffectiveSeed,
		VerificationAlgorithm: outcome.VerificationAlgorithm,
		ResultDigest:          outcome.ResultDigest,
		TotalCandidates:       outcome.TotalCandidates,
		EligibleCandidates:    outcome.EligibleCandidates,
		FilteredAltCount:      outcome.FilteredAltCount,
		Winners:               winners,
		DrawnByAccountID:      outcome.DrawnByAccountID,
		DrawnAt:               outcome.DrawnAt,
	}
	// Unique index on raffleId guarantees immutable once-only publication.
	if err := s.col(colFloorRaffleResults).InsertOne(ctx, resDoc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.FloorRaffleOutcome{}, api.ErrAlreadyDrawn
		}
		return api.FloorRaffleOutcome{}, err
	}
	_, err := s.col(colFloorRaffles).UpdateOne(ctx,
		datastore.And(datastore.Eq("raffleId", outcome.RaffleID), datastore.Eq("status", api.RaffleStatusOpen)),
		datastore.NewMutation().
			Set("status", api.RaffleStatusDrawn).
			Set("drawnAt", outcome.DrawnAt).
			Set("updatedAt", outcome.DrawnAt),
		false,
	)
	if err != nil {
		return api.FloorRaffleOutcome{}, err
	}
	return resDoc.toAPI(), nil
}

// --- Festival Themes ---

func (s *PlaygroundsStore) ListFestivalThemes(ctx context.Context) ([]api.FestivalTheme, error) {
	var rows []festivalThemeDoc
	if err := s.col(colFestivalThemes).Find(ctx, datastore.All(), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("priority"), datastore.Desc("startAt")},
	}, &rows); err != nil {
		return nil, err
	}
	out := make([]api.FestivalTheme, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PlaygroundsStore) GetFestivalTheme(ctx context.Context, themeID string) (api.FestivalTheme, bool, error) {
	if themeID == "" {
		return api.FestivalTheme{}, false, nil
	}
	var doc festivalThemeDoc
	err := s.col(colFestivalThemes).FindOne(ctx, datastore.Eq("themeId", themeID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FestivalTheme{}, false, nil
	}
	if err != nil {
		return api.FestivalTheme{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PlaygroundsStore) CreateFestivalTheme(ctx context.Context, in api.CreateFestivalThemeInput) (api.FestivalTheme, error) {
	id := strings.TrimSpace(in.ThemeID)
	name := strings.TrimSpace(in.Name)
	if id == "" || name == "" || in.EndAt <= in.StartAt {
		return api.FestivalTheme{}, api.ErrInvalidInput
	}
	doc := festivalThemeDoc{
		ThemeID:          id,
		Name:             name,
		Description:      strings.TrimSpace(in.Description),
		LogoURL:          strings.TrimSpace(in.LogoURL),
		ParticlePreset:   strings.TrimSpace(in.ParticlePreset),
		ProgressIconURL:  strings.TrimSpace(in.ProgressIconURL),
		SkinKey:          strings.TrimSpace(in.SkinKey),
		AccentColor:      strings.TrimSpace(in.AccentColor),
		BannerText:       strings.TrimSpace(in.BannerText),
		Priority:         in.Priority,
		StartAt:          in.StartAt,
		EndAt:            in.EndAt,
		Enabled:          in.Enabled,
		KillSwitch:       in.KillSwitch,
		PreviewOnly:      in.PreviewOnly,
		PreviewAllowUIDs: slices.Clone(in.PreviewAllowUIDs),
		Version:          1,
		UpdatedBy:        in.ActorAccountID,
		CreatedAt:        in.Now,
		UpdatedAt:        in.Now,
	}
	if err := s.col(colFestivalThemes).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.FestivalTheme{}, api.ErrConflict
		}
		return api.FestivalTheme{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) PatchFestivalTheme(ctx context.Context, themeID string, in api.PatchFestivalThemeInput) (api.FestivalTheme, error) {
	if strings.TrimSpace(themeID) == "" {
		return api.FestivalTheme{}, api.ErrInvalidInput
	}
	cur, found, err := s.GetFestivalTheme(ctx, themeID)
	if err != nil {
		return api.FestivalTheme{}, err
	}
	if !found {
		return api.FestivalTheme{}, api.ErrNotFound
	}
	startAt := cur.StartAt
	endAt := cur.EndAt
	if in.StartAt != nil {
		startAt = *in.StartAt
	}
	if in.EndAt != nil {
		endAt = *in.EndAt
	}
	if endAt <= startAt {
		return api.FestivalTheme{}, api.ErrInvalidInput
	}
	mut := datastore.NewMutation().
		Set("startAt", startAt).
		Set("endAt", endAt).
		Set("updatedBy", in.ActorAccountID).
		Set("updatedAt", in.Now).
		Inc("version", int64(1))
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return api.FestivalTheme{}, api.ErrInvalidInput
		}
		mut = mut.Set("name", v)
	}
	if in.Description != nil {
		mut = mut.Set("description", strings.TrimSpace(*in.Description))
	}
	if in.LogoURL != nil {
		mut = mut.Set("logoUrl", strings.TrimSpace(*in.LogoURL))
	}
	if in.ParticlePreset != nil {
		mut = mut.Set("particlePreset", strings.TrimSpace(*in.ParticlePreset))
	}
	if in.ProgressIconURL != nil {
		mut = mut.Set("progressIconUrl", strings.TrimSpace(*in.ProgressIconURL))
	}
	if in.SkinKey != nil {
		mut = mut.Set("skinKey", strings.TrimSpace(*in.SkinKey))
	}
	if in.AccentColor != nil {
		mut = mut.Set("accentColor", strings.TrimSpace(*in.AccentColor))
	}
	if in.BannerText != nil {
		mut = mut.Set("bannerText", strings.TrimSpace(*in.BannerText))
	}
	if in.Priority != nil {
		mut = mut.Set("priority", *in.Priority)
	}
	if in.Enabled != nil {
		mut = mut.Set("enabled", *in.Enabled)
	}
	if in.KillSwitch != nil {
		mut = mut.Set("killSwitch", *in.KillSwitch)
	}
	if in.PreviewOnly != nil {
		mut = mut.Set("previewOnly", *in.PreviewOnly)
	}
	if in.PreviewAllowUIDs != nil {
		mut = mut.Set("previewAllowUids", slices.Clone(*in.PreviewAllowUIDs))
	}

	var updated festivalThemeDoc
	err = s.col(colFestivalThemes).FindOneAndUpdate(ctx,
		datastore.Eq("themeId", themeID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FestivalTheme{}, api.ErrNotFound
	}
	if err != nil {
		return api.FestivalTheme{}, err
	}
	return updated.toAPI(), nil
}

func (s *PlaygroundsStore) DeleteFestivalTheme(ctx context.Context, themeID string) error {
	if strings.TrimSpace(themeID) == "" {
		return api.ErrInvalidInput
	}
	deleted, err := s.col(colFestivalThemes).DeleteOne(ctx, datastore.Eq("themeId", themeID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *PlaygroundsStore) FindActiveFestivalThemes(ctx context.Context, now int64) ([]api.FestivalTheme, error) {
	var rows []festivalThemeDoc
	if err := s.col(colFestivalThemes).Find(ctx,
		datastore.And(
			datastore.Eq("enabled", true),
			datastore.Eq("killSwitch", false),
			datastore.Lte("startAt", now),
			datastore.Gt("endAt", now),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("priority"), datastore.Desc("updatedAt")},
			Limit: 20,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.FestivalTheme, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

// --- Passphrase Airdrops ---

func (s *PlaygroundsStore) ListAirdrops(ctx context.Context) ([]api.PassphraseAirdrop, error) {
	var rows []airdropDoc
	if err := s.col(colPassphraseAirdrops).Find(ctx, datastore.All(), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("createdAt")},
	}, &rows); err != nil {
		return nil, err
	}
	out := make([]api.PassphraseAirdrop, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PlaygroundsStore) GetAirdrop(ctx context.Context, airdropID string) (api.PassphraseAirdrop, bool, error) {
	if airdropID == "" {
		return api.PassphraseAirdrop{}, false, nil
	}
	var doc airdropDoc
	err := s.col(colPassphraseAirdrops).FindOne(ctx, datastore.Eq("airdropId", airdropID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PassphraseAirdrop{}, false, nil
	}
	if err != nil {
		return api.PassphraseAirdrop{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PlaygroundsStore) GetAirdropByPassphraseHash(ctx context.Context, passphraseHash string) (api.PassphraseAirdrop, bool, error) {
	if passphraseHash == "" {
		return api.PassphraseAirdrop{}, false, nil
	}
	var doc airdropDoc
	err := s.col(colPassphraseAirdrops).FindOne(ctx, datastore.Eq("passphraseHash", passphraseHash), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PassphraseAirdrop{}, false, nil
	}
	if err != nil {
		return api.PassphraseAirdrop{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PlaygroundsStore) CreateAirdrop(ctx context.Context, in api.CreateAirdropInput) (api.PassphraseAirdrop, error) {
	hash := api.HashPassphrase(in.Passphrase)
	title := strings.TrimSpace(in.Title)
	if hash == "" || title == "" || in.TotalQuota < 1 || in.EndAt <= in.StartAt || strings.TrimSpace(in.RewardType) == "" {
		return api.PassphraseAirdrop{}, api.ErrInvalidInput
	}
	id := strings.TrimSpace(in.AirdropID)
	if id == "" {
		var err error
		id, err = s.newID()
		if err != nil {
			return api.PassphraseAirdrop{}, err
		}
	}
	doc := airdropDoc{
		AirdropID:         id,
		Title:             title,
		Description:       strings.TrimSpace(in.Description),
		PassphraseHash:    hash,
		PassphraseHint:    strings.TrimSpace(in.PassphraseHint),
		RewardType:        strings.TrimSpace(in.RewardType),
		RewardRef:         strings.TrimSpace(in.RewardRef),
		TotalQuota:        in.TotalQuota,
		RemainingQuota:    in.TotalQuota,
		MinAccountAgeDays: max(0, in.MinAccountAgeDays),
		Enabled:           in.Enabled,
		StartAt:           in.StartAt,
		EndAt:             in.EndAt,
		CreatedBy:         in.ActorAccountID,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	if err := s.col(colPassphraseAirdrops).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.PassphraseAirdrop{}, api.ErrConflict
		}
		return api.PassphraseAirdrop{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) PatchAirdrop(ctx context.Context, airdropID string, in api.PatchAirdropInput) (api.PassphraseAirdrop, error) {
	if strings.TrimSpace(airdropID) == "" {
		return api.PassphraseAirdrop{}, api.ErrInvalidInput
	}
	cur, found, err := s.GetAirdrop(ctx, airdropID)
	if err != nil {
		return api.PassphraseAirdrop{}, err
	}
	if !found {
		return api.PassphraseAirdrop{}, api.ErrNotFound
	}
	startAt := cur.StartAt
	endAt := cur.EndAt
	if in.StartAt != nil {
		startAt = *in.StartAt
	}
	if in.EndAt != nil {
		endAt = *in.EndAt
	}
	if endAt <= startAt {
		return api.PassphraseAirdrop{}, api.ErrInvalidInput
	}
	mut := datastore.NewMutation().
		Set("startAt", startAt).
		Set("endAt", endAt).
		Set("updatedAt", in.Now)
	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", v)
	}
	if in.Description != nil {
		mut = mut.Set("description", strings.TrimSpace(*in.Description))
	}
	if in.Passphrase != nil {
		h := api.HashPassphrase(*in.Passphrase)
		if h == "" {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		mut = mut.Set("passphraseHash", h)
	}
	if in.PassphraseHint != nil {
		mut = mut.Set("passphraseHint", strings.TrimSpace(*in.PassphraseHint))
	}
	if in.RewardType != nil {
		v := strings.TrimSpace(*in.RewardType)
		if v == "" {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		mut = mut.Set("rewardType", v)
	}
	if in.RewardRef != nil {
		mut = mut.Set("rewardRef", strings.TrimSpace(*in.RewardRef))
	}
	if in.RemainingQuota != nil {
		if *in.RemainingQuota < 0 {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		mut = mut.Set("remainingQuota", *in.RemainingQuota)
	}
	if in.MinAccountAgeDays != nil {
		if *in.MinAccountAgeDays < 0 {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		mut = mut.Set("minAccountAgeDays", *in.MinAccountAgeDays)
	}
	if in.Enabled != nil {
		mut = mut.Set("enabled", *in.Enabled)
	}

	var updated airdropDoc
	err = s.col(colPassphraseAirdrops).FindOneAndUpdate(ctx,
		datastore.Eq("airdropId", airdropID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PassphraseAirdrop{}, api.ErrNotFound
	}
	if err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.PassphraseAirdrop{}, api.ErrConflict
		}
		return api.PassphraseAirdrop{}, err
	}
	return updated.toAPI(), nil
}

func (s *PlaygroundsStore) DeleteAirdrop(ctx context.Context, airdropID string) error {
	if strings.TrimSpace(airdropID) == "" {
		return api.ErrInvalidInput
	}
	deleted, err := s.col(colPassphraseAirdrops).DeleteOne(ctx, datastore.Eq("airdropId", airdropID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

// ClaimAirdropAtomic enforces zero-oversell and zero-double-claim across replicas via
// unique (airdropId, accountId) insert plus a conditional remainingQuota > 0 atomic decrement.
func (s *PlaygroundsStore) ClaimAirdropAtomic(ctx context.Context, airdrop api.PassphraseAirdrop, accountID string, uid int64, now int64) (api.AirdropClaim, int64, error) {
	if airdrop.AirdropID == "" || accountID == "" || uid <= 0 {
		return api.AirdropClaim{}, 0, api.ErrInvalidInput
	}
	claimID, err := s.newID()
	if err != nil {
		return api.AirdropClaim{}, 0, err
	}
	claimDoc := airdropClaimDoc{
		ClaimID:    claimID,
		AirdropID:  airdrop.AirdropID,
		AccountID:  accountID,
		UID:        uid,
		RewardType: airdrop.RewardType,
		RewardRef:  airdrop.RewardRef,
		ClaimedAt:  now,
	}
	if err := s.col(colAirdropClaims).InsertOne(ctx, claimDoc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.AirdropClaim{}, 0, api.ErrAlreadyClaimed
		}
		return api.AirdropClaim{}, 0, err
	}

	var updated airdropDoc
	decErr := s.col(colPassphraseAirdrops).FindOneAndUpdate(ctx,
		datastore.And(
			datastore.Eq("airdropId", airdrop.AirdropID),
			datastore.Eq("enabled", true),
			datastore.Lte("startAt", now),
			datastore.Gt("endAt", now),
			datastore.Gt("remainingQuota", int64(0)),
		),
		datastore.NewMutation().
			Inc("remainingQuota", int64(-1)).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if decErr != nil {
		// Compensate by deleting the uncommitted claim row so user is not stuck if quota later reopens.
		_, _ = s.col(colAirdropClaims).DeleteOne(ctx, datastore.Eq("claimId", claimID)) // Roll back claim reservation because atomic quota decrement failed.
		if errors.Is(decErr, datastore.ErrNotFound) {
			return api.AirdropClaim{}, 0, api.ErrQuotaExhausted
		}
		return api.AirdropClaim{}, 0, decErr
	}
	return claimDoc.toAPI(), updated.RemainingQuota, nil
}

// --- Time Capsules ---

func (s *PlaygroundsStore) CreateTimeCapsule(ctx context.Context, in api.CreateTimeCapsuleInput) (api.TimeCapsule, error) {
	if in.AccountID == "" || in.UID <= 0 || strings.TrimSpace(in.Title) == "" ||
		!api.ValidCapsuleVisibility(in.Visibility) || strings.TrimSpace(in.SealedPayload) == "" || in.UnlockAt <= in.Now {
		return api.TimeCapsule{}, api.ErrInvalidInput
	}
	capsuleID, err := s.newID()
	if err != nil {
		return api.TimeCapsule{}, err
	}
	doc := timeCapsuleDoc{
		CapsuleID:     capsuleID,
		AccountID:     in.AccountID,
		UID:           in.UID,
		Title:         strings.TrimSpace(in.Title),
		Visibility:    in.Visibility,
		UnlockAt:      in.UnlockAt,
		SealedPayload: in.SealedPayload,
		SealedSummary: strings.TrimSpace(in.SealedSummary),
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	if err := s.col(colTimeCapsules).InsertOne(ctx, doc); err != nil {
		return api.TimeCapsule{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) ListMyTimeCapsules(ctx context.Context, accountID string) ([]api.TimeCapsule, error) {
	if accountID == "" {
		return []api.TimeCapsule{}, nil
	}
	var rows []timeCapsuleDoc
	if err := s.col(colTimeCapsules).Find(ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: 200,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.TimeCapsule, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *PlaygroundsStore) GetTimeCapsule(ctx context.Context, capsuleID string) (api.TimeCapsule, bool, error) {
	if capsuleID == "" {
		return api.TimeCapsule{}, false, nil
	}
	var doc timeCapsuleDoc
	err := s.col(colTimeCapsules).FindOne(ctx, datastore.Eq("capsuleId", capsuleID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.TimeCapsule{}, false, nil
	}
	if err != nil {
		return api.TimeCapsule{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *PlaygroundsStore) ListAdminTimeCapsules(ctx context.Context, visibility, query string, page, pageSize int) ([]api.TimeCapsule, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if visibility != "" && visibility != "all" {
		conds = append(conds, datastore.Eq("visibility", visibility))
	}
	if q := strings.TrimSpace(query); q != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("title", q, true),
			datastore.Contains("sealedSummary", q, true),
		))
	}
	filter := datastore.All()
	if len(conds) > 0 {
		filter = datastore.And(conds...)
	}
	total, err := s.col(colTimeCapsules).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var rows []timeCapsuleDoc
	if err := s.col(colTimeCapsules).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("capsuleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	out := make([]api.TimeCapsule, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toAPI())
	}
	return out, total, nil
}

func (s *PlaygroundsStore) AdminDeleteTimeCapsule(ctx context.Context, capsuleID string) error {
	if strings.TrimSpace(capsuleID) == "" {
		return api.ErrInvalidInput
	}
	deleted, err := s.col(colTimeCapsules).DeleteOne(ctx, datastore.Eq("capsuleId", capsuleID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

// --- Data Portability & Account Cleanup ---

func (s *PlaygroundsStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	bundle := api.ExportBundle{
		Unlocks:  []api.AchievementUnlock{},
		Claims:   []api.AirdropClaim{},
		Capsules: []api.TimeCapsule{},
		Raffles:  []api.FloorRaffle{},
	}
	if accountID == "" {
		return bundle, nil
	}
	unlocks, err := s.ListUserAchievements(ctx, accountID)
	if err != nil {
		return bundle, err
	}
	bundle.Unlocks = unlocks

	var claimRows []airdropClaimDoc
	if err := s.col(colAirdropClaims).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &claimRows); err != nil {
		return bundle, err
	}
	for _, row := range claimRows {
		bundle.Claims = append(bundle.Claims, row.toAPI())
	}

	capsules, err := s.ListMyTimeCapsules(ctx, accountID)
	if err != nil {
		return bundle, err
	}
	bundle.Capsules = capsules

	var raffleRows []floorRaffleDoc
	if err := s.col(colFloorRaffles).Find(ctx, datastore.Eq("creatorAccountId", accountID), datastore.FindOptions{}, &raffleRows); err != nil {
		return bundle, err
	}
	for _, row := range raffleRows {
		bundle.Raffles = append(bundle.Raffles, row.toAPI())
	}
	return bundle, nil
}

func (s *PlaygroundsStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	if _, err := s.col(colTimeCapsules).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := s.col(colAirdropClaims).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := s.col(colAchievementUnlocks).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	return nil
}

package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// PlaygroundsStore implements api.Store on MongoDB collections owned by domains.playgrounds.
type PlaygroundsStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *PlaygroundsStore) col(name string) *mongo.Collection {
	return docconn.Database(s.DB).Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *PlaygroundsStore) newID() (string, error) {
	return entropy.UUIDv7(s.Random)
}

func (s *PlaygroundsStore) nextCertSequence(ctx context.Context, achievementID string) (int64, error) {
	var seq struct {
		Value int64 `bson:"sequenceValue"`
	}
	err := s.col(colSequenceValues).FindOneAndUpdate(ctx,
		bson.M{"_id": "playgrounds_ach:" + achievementID},
		bson.M{"$inc": bson.M{"sequenceValue": int64(1)}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&seq)
	if err != nil {
		return 0, err
	}
	return seq.Value, nil
}

// --- Achievements ---

func (s *PlaygroundsStore) ListAchievements(ctx context.Context, includeDisabled bool) ([]api.AchievementDefinition, error) {
	q := bson.M{}
	if !includeDisabled {
		q["enabled"] = true
	}
	cur, err := s.col(colAchievementDefs).Find(ctx, q, options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}, {Key: "createdAt", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.AchievementDefinition{}
	for cur.Next(ctx) {
		var row achievementDefDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *PlaygroundsStore) GetAchievement(ctx context.Context, achievementID string) (api.AchievementDefinition, bool, error) {
	if achievementID == "" {
		return api.AchievementDefinition{}, false, nil
	}
	var doc achievementDefDoc
	err := s.col(colAchievementDefs).FindOne(ctx, bson.M{"achievementId": achievementID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	if _, err := s.col(colAchievementDefs).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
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
	set := bson.M{"updatedAt": in.Now}
	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		set["title"] = v
	}
	if in.Description != nil {
		set["description"] = strings.TrimSpace(*in.Description)
	}
	if in.ClueText != nil {
		set["clueText"] = strings.TrimSpace(*in.ClueText)
	}
	if in.IconKey != nil {
		set["iconKey"] = strings.TrimSpace(*in.IconKey)
	}
	if in.Category != nil {
		set["category"] = strings.TrimSpace(*in.Category)
	}
	if in.CertPrefix != nil {
		set["certPrefix"] = strings.TrimSpace(*in.CertPrefix)
	}
	if in.CriteriaType != nil {
		if !api.ValidCriteriaType(*in.CriteriaType) {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		set["criteriaType"] = *in.CriteriaType
	}
	if in.MinAccountAgeDays != nil {
		if *in.MinAccountAgeDays < 0 {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		set["minAccountAgeDays"] = *in.MinAccountAgeDays
	}
	if in.MaxUID != nil {
		if *in.MaxUID < 0 {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		set["maxUid"] = *in.MaxUID
	}
	if in.ClaimCode != nil {
		h := api.HashPassphrase(*in.ClaimCode)
		if h == "" {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		set["claimCodeHash"] = h
	}
	if in.MaxSupply != nil {
		if *in.MaxSupply < 0 {
			return api.AchievementDefinition{}, api.ErrInvalidInput
		}
		set["maxSupply"] = *in.MaxSupply
	}
	if in.Hidden != nil {
		set["hidden"] = *in.Hidden
	}
	if in.Enabled != nil {
		set["enabled"] = *in.Enabled
	}
	if in.SortOrder != nil {
		set["sortOrder"] = *in.SortOrder
	}

	var updated achievementDefDoc
	err := s.col(colAchievementDefs).FindOneAndUpdate(ctx,
		bson.M{"achievementId": achievementID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	res, err := s.col(colAchievementDefs).DeleteOne(ctx, bson.M{"achievementId": achievementID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *PlaygroundsStore) ListUserAchievements(ctx context.Context, accountID string) ([]api.AchievementUnlock, error) {
	if accountID == "" {
		return []api.AchievementUnlock{}, nil
	}
	cur, err := s.col(colAchievementUnlocks).Find(ctx,
		bson.M{"accountId": accountID, "certNumber": bson.M{"$gt": int64(0)}},
		options.Find().SetSort(bson.D{{Key: "unlockedAt", Value: -1}}).SetLimit(500),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.AchievementUnlock{}
	for cur.Next(ctx) {
		var row achievementUnlockDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *PlaygroundsStore) ListUserAchievementsByUID(ctx context.Context, uid int64) ([]api.AchievementUnlock, error) {
	if uid <= 0 {
		return []api.AchievementUnlock{}, nil
	}
	cur, err := s.col(colAchievementUnlocks).Find(ctx,
		bson.M{"uid": uid, "certNumber": bson.M{"$gt": int64(0)}},
		options.Find().SetSort(bson.D{{Key: "unlockedAt", Value: -1}}).SetLimit(500),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.AchievementUnlock{}
	for cur.Next(ctx) {
		var row achievementUnlockDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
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

	// Step 1: Reserve unique (achievementId, accountId) BEFORE touching sequence-values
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
	if _, err := s.col(colAchievementUnlocks).InsertOne(ctx, placeholder); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.AchievementUnlock{}, api.ErrAlreadyUnlocked
		}
		return api.AchievementUnlock{}, err
	}

	// Step 2: Atomically reserve supply slot when maxSupply > 0.
	if def.MaxSupply > 0 {
		res, incErr := s.col(colAchievementDefs).UpdateOne(ctx,
			bson.M{"achievementId": achievementID, "unlockCount": bson.M{"$lt": def.MaxSupply}},
			bson.M{"$inc": bson.M{"unlockCount": int64(1)}, "$set": bson.M{"updatedAt": now}},
		)
		if incErr != nil {
			_, _ = s.col(colAchievementUnlocks).DeleteOne(ctx, bson.M{"unlockId": unlockID}) // Clean up uncommitted reservation after supply-check failure.
			return api.AchievementUnlock{}, incErr
		}
		if res.MatchedCount != 1 {
			_, _ = s.col(colAchievementUnlocks).DeleteOne(ctx, bson.M{"unlockId": unlockID}) // Clean up reservation because limited supply is exhausted.
			return api.AchievementUnlock{}, api.ErrSupplyExhausted
		}
	}

	// Step 3: Allocate globally unique monotonic certificate number via atomic sequence-values.
	certNum, err := s.nextCertSequence(ctx, achievementID)
	if err != nil {
		_, _ = s.col(colAchievementUnlocks).DeleteOne(ctx, bson.M{"unlockId": unlockID}) // Clean up reservation after sequence allocation failure.
		if def.MaxSupply > 0 {
			_, _ = s.col(colAchievementDefs).UpdateOne(ctx, bson.M{"achievementId": achievementID}, bson.M{"$inc": bson.M{"unlockCount": int64(-1)}}) // Restore reserved supply slot on sequence failure.
		}
		return api.AchievementUnlock{}, err
	}
	certLabel := api.FormatCertNumber(certNum)
	certCode := api.FormatCertCode(def.CertPrefix, certNum)

	_, err = s.col(colAchievementUnlocks).UpdateOne(ctx,
		bson.M{"unlockId": unlockID},
		bson.M{"$set": bson.M{
			"certNumber": certNum,
			"certLabel":  certLabel,
			"certCode":   certCode,
		}},
	)
	if err != nil {
		return api.AchievementUnlock{}, err
	}
	if def.MaxSupply == 0 {
		_, _ = s.col(colAchievementDefs).UpdateOne(ctx,
			bson.M{"achievementId": achievementID},
			bson.M{"$inc": bson.M{"unlockCount": int64(1)}, "$set": bson.M{"updatedAt": now}},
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
	if _, err := s.col(colFloorRaffles).InsertOne(ctx, doc); err != nil {
		return api.FloorRaffle{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) GetRaffle(ctx context.Context, raffleID string) (api.FloorRaffle, *api.FloorRaffleOutcome, bool, error) {
	if raffleID == "" {
		return api.FloorRaffle{}, nil, false, nil
	}
	var doc floorRaffleDoc
	err := s.col(colFloorRaffles).FindOne(ctx, bson.M{"raffleId": raffleID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.FloorRaffle{}, nil, false, nil
	}
	if err != nil {
		return api.FloorRaffle{}, nil, false, err
	}
	var resDoc floorRaffleResultDoc
	resErr := s.col(colFloorRaffleResults).FindOne(ctx, bson.M{"raffleId": raffleID}).Decode(&resDoc)
	if resErr == nil {
		out := resDoc.toAPI()
		return doc.toAPI(), &out, true, nil
	}
	if !errors.Is(resErr, mongo.ErrNoDocuments) {
		return api.FloorRaffle{}, nil, false, resErr
	}
	return doc.toAPI(), nil, true, nil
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
	if _, err := s.col(colFloorRaffleResults).InsertOne(ctx, resDoc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.FloorRaffleOutcome{}, api.ErrAlreadyDrawn
		}
		return api.FloorRaffleOutcome{}, err
	}
	_, err := s.col(colFloorRaffles).UpdateOne(ctx,
		bson.M{"raffleId": outcome.RaffleID, "status": api.RaffleStatusOpen},
		bson.M{"$set": bson.M{
			"status":    api.RaffleStatusDrawn,
			"drawnAt":   outcome.DrawnAt,
			"updatedAt": outcome.DrawnAt,
		}},
	)
	if err != nil {
		return api.FloorRaffleOutcome{}, err
	}
	return resDoc.toAPI(), nil
}

// --- Festival Themes ---

func (s *PlaygroundsStore) ListFestivalThemes(ctx context.Context) ([]api.FestivalTheme, error) {
	cur, err := s.col(colFestivalThemes).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "priority", Value: -1}, {Key: "startAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.FestivalTheme{}
	for cur.Next(ctx) {
		var row festivalThemeDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *PlaygroundsStore) GetFestivalTheme(ctx context.Context, themeID string) (api.FestivalTheme, bool, error) {
	if themeID == "" {
		return api.FestivalTheme{}, false, nil
	}
	var doc festivalThemeDoc
	err := s.col(colFestivalThemes).FindOne(ctx, bson.M{"themeId": themeID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	if _, err := s.col(colFestivalThemes).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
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
	set := bson.M{
		"startAt":   startAt,
		"endAt":     endAt,
		"updatedBy": in.ActorAccountID,
		"updatedAt": in.Now,
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return api.FestivalTheme{}, api.ErrInvalidInput
		}
		set["name"] = v
	}
	if in.Description != nil {
		set["description"] = strings.TrimSpace(*in.Description)
	}
	if in.LogoURL != nil {
		set["logoUrl"] = strings.TrimSpace(*in.LogoURL)
	}
	if in.ParticlePreset != nil {
		set["particlePreset"] = strings.TrimSpace(*in.ParticlePreset)
	}
	if in.ProgressIconURL != nil {
		set["progressIconUrl"] = strings.TrimSpace(*in.ProgressIconURL)
	}
	if in.SkinKey != nil {
		set["skinKey"] = strings.TrimSpace(*in.SkinKey)
	}
	if in.AccentColor != nil {
		set["accentColor"] = strings.TrimSpace(*in.AccentColor)
	}
	if in.BannerText != nil {
		set["bannerText"] = strings.TrimSpace(*in.BannerText)
	}
	if in.Priority != nil {
		set["priority"] = *in.Priority
	}
	if in.Enabled != nil {
		set["enabled"] = *in.Enabled
	}
	if in.KillSwitch != nil {
		set["killSwitch"] = *in.KillSwitch
	}
	if in.PreviewOnly != nil {
		set["previewOnly"] = *in.PreviewOnly
	}
	if in.PreviewAllowUIDs != nil {
		set["previewAllowUids"] = slices.Clone(*in.PreviewAllowUIDs)
	}

	var updated festivalThemeDoc
	err = s.col(colFestivalThemes).FindOneAndUpdate(ctx,
		bson.M{"themeId": themeID},
		bson.M{"$set": set, "$inc": bson.M{"version": int64(1)}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	res, err := s.col(colFestivalThemes).DeleteOne(ctx, bson.M{"themeId": themeID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *PlaygroundsStore) FindActiveFestivalThemes(ctx context.Context, now int64) ([]api.FestivalTheme, error) {
	cur, err := s.col(colFestivalThemes).Find(ctx,
		bson.M{
			"enabled":    true,
			"killSwitch": false,
			"startAt":    bson.M{"$lte": now},
			"endAt":      bson.M{"$gt": now},
		},
		options.Find().SetSort(bson.D{{Key: "priority", Value: -1}, {Key: "updatedAt", Value: -1}}).SetLimit(20),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.FestivalTheme{}
	for cur.Next(ctx) {
		var row festivalThemeDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

// --- Passphrase Airdrops ---

func (s *PlaygroundsStore) ListAirdrops(ctx context.Context) ([]api.PassphraseAirdrop, error) {
	cur, err := s.col(colPassphraseAirdrops).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.PassphraseAirdrop{}
	for cur.Next(ctx) {
		var row airdropDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *PlaygroundsStore) GetAirdrop(ctx context.Context, airdropID string) (api.PassphraseAirdrop, bool, error) {
	if airdropID == "" {
		return api.PassphraseAirdrop{}, false, nil
	}
	var doc airdropDoc
	err := s.col(colPassphraseAirdrops).FindOne(ctx, bson.M{"airdropId": airdropID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	err := s.col(colPassphraseAirdrops).FindOne(ctx, bson.M{"passphraseHash": passphraseHash}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	if _, err := s.col(colPassphraseAirdrops).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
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
	set := bson.M{
		"startAt":   startAt,
		"endAt":     endAt,
		"updatedAt": in.Now,
	}
	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		set["title"] = v
	}
	if in.Description != nil {
		set["description"] = strings.TrimSpace(*in.Description)
	}
	if in.Passphrase != nil {
		h := api.HashPassphrase(*in.Passphrase)
		if h == "" {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		set["passphraseHash"] = h
	}
	if in.PassphraseHint != nil {
		set["passphraseHint"] = strings.TrimSpace(*in.PassphraseHint)
	}
	if in.RewardType != nil {
		v := strings.TrimSpace(*in.RewardType)
		if v == "" {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		set["rewardType"] = v
	}
	if in.RewardRef != nil {
		set["rewardRef"] = strings.TrimSpace(*in.RewardRef)
	}
	if in.RemainingQuota != nil {
		if *in.RemainingQuota < 0 {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		set["remainingQuota"] = *in.RemainingQuota
	}
	if in.MinAccountAgeDays != nil {
		if *in.MinAccountAgeDays < 0 {
			return api.PassphraseAirdrop{}, api.ErrInvalidInput
		}
		set["minAccountAgeDays"] = *in.MinAccountAgeDays
	}
	if in.Enabled != nil {
		set["enabled"] = *in.Enabled
	}

	var updated airdropDoc
	err = s.col(colPassphraseAirdrops).FindOneAndUpdate(ctx,
		bson.M{"airdropId": airdropID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.PassphraseAirdrop{}, api.ErrNotFound
	}
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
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
	res, err := s.col(colPassphraseAirdrops).DeleteOne(ctx, bson.M{"airdropId": airdropID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

// ClaimAirdropAtomic enforces zero-oversell and zero-double-claim across replicas via
// unique (airdropId, accountId) insert + conditional {remainingQuota: {$gt: 0}} $inc -1.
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
	if _, err := s.col(colAirdropClaims).InsertOne(ctx, claimDoc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.AirdropClaim{}, 0, api.ErrAlreadyClaimed
		}
		return api.AirdropClaim{}, 0, err
	}

	var updated airdropDoc
	decErr := s.col(colPassphraseAirdrops).FindOneAndUpdate(ctx,
		bson.M{
			"airdropId":      airdrop.AirdropID,
			"enabled":        true,
			"startAt":        bson.M{"$lte": now},
			"endAt":          bson.M{"$gt": now},
			"remainingQuota": bson.M{"$gt": int64(0)},
		},
		bson.M{
			"$inc": bson.M{"remainingQuota": int64(-1)},
			"$set": bson.M{"updatedAt": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if decErr != nil {
		// Compensate by deleting the uncommitted claim row so user is not stuck if quota later reopens.
		_, _ = s.col(colAirdropClaims).DeleteOne(ctx, bson.M{"claimId": claimID}) // Roll back claim reservation because atomic quota decrement failed.
		if errors.Is(decErr, mongo.ErrNoDocuments) {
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
	if _, err := s.col(colTimeCapsules).InsertOne(ctx, doc); err != nil {
		return api.TimeCapsule{}, err
	}
	return doc.toAPI(), nil
}

func (s *PlaygroundsStore) ListMyTimeCapsules(ctx context.Context, accountID string) ([]api.TimeCapsule, error) {
	if accountID == "" {
		return []api.TimeCapsule{}, nil
	}
	cur, err := s.col(colTimeCapsules).Find(ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(200),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.TimeCapsule{}
	for cur.Next(ctx) {
		var row timeCapsuleDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *PlaygroundsStore) GetTimeCapsule(ctx context.Context, capsuleID string) (api.TimeCapsule, bool, error) {
	if capsuleID == "" {
		return api.TimeCapsule{}, false, nil
	}
	var doc timeCapsuleDoc
	err := s.col(colTimeCapsules).FindOne(ctx, bson.M{"capsuleId": capsuleID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.TimeCapsule{}, false, nil
	}
	if err != nil {
		return api.TimeCapsule{}, false, err
	}
	return doc.toAPI(), true, nil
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

	claimsCur, err := s.col(colAirdropClaims).Find(ctx, bson.M{"accountId": accountID})
	if err != nil {
		return bundle, err
	}
	defer claimsCur.Close(ctx)
	for claimsCur.Next(ctx) {
		var row airdropClaimDoc
		if err := claimsCur.Decode(&row); err != nil {
			return bundle, err
		}
		bundle.Claims = append(bundle.Claims, row.toAPI())
	}
	if err := claimsCur.Err(); err != nil {
		return bundle, err
	}

	capsules, err := s.ListMyTimeCapsules(ctx, accountID)
	if err != nil {
		return bundle, err
	}
	bundle.Capsules = capsules

	rafflesCur, err := s.col(colFloorRaffles).Find(ctx, bson.M{"creatorAccountId": accountID})
	if err != nil {
		return bundle, err
	}
	defer rafflesCur.Close(ctx)
	for rafflesCur.Next(ctx) {
		var row floorRaffleDoc
		if err := rafflesCur.Decode(&row); err != nil {
			return bundle, err
		}
		bundle.Raffles = append(bundle.Raffles, row.toAPI())
	}
	return bundle, rafflesCur.Err()
}

func (s *PlaygroundsStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	if _, err := s.col(colTimeCapsules).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.col(colAirdropClaims).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.col(colAchievementUnlocks).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	return nil
}

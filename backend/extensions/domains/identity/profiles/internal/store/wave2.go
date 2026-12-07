package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/extlink"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	ipRegionThrottleWindow = 15 * time.Minute
	maxRecommendedCreators = 20

	jobKindNamespace     = "profiles"
	JobKindVerifyExtLink = jobKindNamespace + ".verify_extlink"
	JobKindExpireMoods   = jobKindNamespace + ".expire_moods"
)

type VerifyExtLinkJobPayload struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid"`
	LinkID    string `json:"linkId"`
	Method    string `json:"method"`
}

// VerifyExtLinkHandler builds the jobs.handlers@1 worker spec for async external link verification.
func VerifyExtLinkHandler(db Source, clk clock.Source, verifier extlink.Verifier) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    "profiles.verify-extlink",
		Queue: jobs.QueueGeneral,
		Kind:  JobKindVerifyExtLink,
		Lease: 2 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			var payload VerifyExtLinkJobPayload
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				return err
			}
			st := &Profiles{Database: db, Clock: clk}
			_, err := st.VerifyExternalLinkByJob(ctx, verifier, payload.AccountID, payload.LinkID, payload.Method)
			if errors.Is(err, api.ErrExternalLinkNotFound) {
				return nil
			}
			return err
		},
	}
}

// ExpireMoodsHandler builds the jobs.handlers@1 worker spec for clearing expired timed moods.
func ExpireMoodsHandler(db Source, cards CardInvalidator, clk clock.Source) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    "profiles.expire-moods",
		Queue: jobs.QueueGeneral,
		Kind:  JobKindExpireMoods,
		Lease: 2 * time.Minute,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			st := &Profiles{Database: db, Cards: cards, Clock: clk}
			_, err := st.ExpireMoods(ctx, clock.Now(clk).UnixMilli())
			return err
		},
	}
}

// MoodSweepSchedule builds the recurring jobs.schedules@1 spec that clears expired moods every 5 minutes.
func MoodSweepSchedule() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       "profiles.mood-sweep",
		Queue:    jobs.QueueGeneral,
		Kind:     JobKindExpireMoods,
		Interval: 5 * time.Minute,
	}
}

type visitorDoc struct {
	SpaceAccountID   string    `bson:"spaceAccountId"`
	VisitorAccountID string    `bson:"visitorAccountId"`
	VisitorUID       int64     `bson:"visitorUid"`
	VisitedAt        int64     `bson:"visitedAt"`
	VisitedAtDate    time.Time `bson:"visitedAtDate"`
}

func (p *Profiles) hydrateProfileExtras(ctx context.Context, prof *api.Profile, refs []featuredWorkDoc, viewerAccountID string) {
	if prof == nil || prof.AccountID == "" {
		return
	}
	if len(refs) > 0 {
		prof.FeaturedWorks = p.hydrateFeaturedWorks(ctx, refs, viewerAccountID)
	}
	if p.Badges != nil {
		if badges, err := p.Badges.BatchByAccountIDs(ctx, []string{prof.AccountID}); err == nil {
			if b, ok := badges[prof.AccountID]; ok && (b.Tier != "" || b.Title != "" || b.Category != "") {
				prof.Badge = &api.BadgeInfo{
					Tier:     b.Tier,
					Title:    b.Title,
					Category: b.Category,
				}
			}
		}
	}
	if p.Decorations != nil {
		if decs, err := p.Decorations.BatchEquippedByAccountIDs(ctx, []string{prof.AccountID}); err == nil {
			if d, ok := decs[prof.AccountID]; ok && (d.AvatarFrame != "" || d.SpaceBg != "" || d.CommentBubble != "" || d.NicknameColor != "" || d.FanBadge != "") {
				prof.Decorations = &api.DecorationsInfo{
					AvatarFrame:   d.AvatarFrame,
					SpaceBg:       d.SpaceBg,
					CommentBubble: d.CommentBubble,
					NicknameColor: d.NicknameColor,
					FanBadge:      d.FanBadge,
				}
			}
		}
	}
	if p.Lifecycle != nil {
		if lc, found, err := p.Lifecycle.GetLifecycle(ctx, prof.AccountID); err == nil && found && lc.State != "" {
			prof.Lifecycle = &api.LifecycleInfo{
				State:                 lc.State,
				MemorializedAt:        lc.MemorializedAt,
				MemorialCommentPolicy: lc.MemorialCommentPolicy,
			}
		}
	}
}

func (p *Profiles) hydrateFeaturedWorks(ctx context.Context, refs []featuredWorkDoc, viewerAccountID string) []api.FeaturedWorkCard {
	if len(refs) == 0 {
		return nil
	}
	out := make([]api.FeaturedWorkCard, 0, len(refs))
	for _, ref := range refs {
		if p.Works == nil {
			out = append(out, api.FeaturedWorkCard{
				Kind:     ref.Kind,
				TargetID: ref.TargetID,
				PinnedAt: ref.PinnedAt,
			})
			continue
		}
		summary, found, err := p.Works.ResolveWork(ctx, viewerAccountID, ref.Kind, ref.TargetID)
		if err != nil || !found {
			// Filter out blocked, deleted, or inaccessible works for this viewer.
			continue
		}
		out = append(out, api.FeaturedWorkCard{
			Kind:       ref.Kind,
			TargetID:   ref.TargetID,
			ShortCode:  summary.ShortCode,
			Title:      summary.Title,
			Summary:    summary.Summary,
			CoverURL:   summary.CoverURL,
			AuthorUID:  summary.AuthorUID,
			Visibility: summary.Visibility,
			Popularity: summary.Popularity,
			CreatedAt:  summary.CreatedAt,
			PinnedAt:   ref.PinnedAt,
		})
	}
	return out
}

func (p *Profiles) GetOnboardingRecommendations(ctx context.Context, viewerAccountID string) (api.OnboardingRecommendations, error) {
	res := api.OnboardingRecommendations{
		InterestTagIDs: []int64{},
		InterestTags:   []api.RecommendedTag{},
		Creators:       []api.RecommendedCreator{},
	}
	if viewerAccountID != "" {
		settings, err := p.GetSettings(ctx, viewerAccountID)
		if err != nil {
			return api.OnboardingRecommendations{}, err
		}
		res.OnboardingCompletedAt = settings.OnboardingCompletedAt
		res.OnboardingCompleted = settings.OnboardingCompletedAt > 0
		res.InterestTagIDs = settings.InterestTagIDs
		if p.Tags != nil && len(settings.InterestTagIDs) > 0 {
			if tagMap, tErr := p.Tags.BatchByIDs(ctx, settings.InterestTagIDs); tErr == nil {
				for _, tid := range settings.InterestTagIDs {
					if card, ok := tagMap[tid]; ok {
						res.InterestTags = append(res.InterestTags, api.RecommendedTag{
							TagID:         card.TagID,
							DefaultLocale: card.DefaultLocale,
							DisplayName:   card.DisplayName,
						})
					}
				}
			}
		}
	}
	filter := bson.M{
		"username": bson.M{"$type": "string", "$ne": ""},
	}
	if viewerAccountID != "" {
		filter["UUID"] = bson.M{"$ne": viewerAccountID}
	}
	cur, err := p.infos().Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "editDateTime", Value: -1}, {Key: "UUID", Value: -1}}).
		SetLimit(maxRecommendedCreators*2))
	if err != nil {
		return api.OnboardingRecommendations{}, err
	}
	defer cur.Close(ctx)
	var docs []profileDoc
	if err := cur.All(ctx, &docs); err != nil {
		return api.OnboardingRecommendations{}, err
	}
	creators := make([]api.RecommendedCreator, 0, maxRecommendedCreators)
	creatorIDs := make([]string, 0, maxRecommendedCreators)
	for _, d := range docs {
		if len(creators) >= maxRecommendedCreators {
			break
		}
		if d.UUID == "" || d.UID <= 0 || strings.HasPrefix(d.Username, "deleted_") {
			continue
		}
		if viewerAccountID != "" && p.Blocking != nil {
			if blocked, byOther, _, bErr := p.Blocking.BlockRelations(ctx, viewerAccountID, d.UUID, d.UID); bErr == nil && (blocked || byOther) {
				continue
			}
		}
		creators = append(creators, api.RecommendedCreator{
			AccountID: d.UUID,
			UID:       d.UID,
			Username:  d.Username,
			Nickname:  d.Nickname,
			Avatar:    d.Avatar,
			Signature: d.Signature,
		})
		creatorIDs = append(creatorIDs, d.UUID)
	}
	if p.Badges != nil && len(creatorIDs) > 0 {
		if badgeMap, bErr := p.Badges.BatchByAccountIDs(ctx, creatorIDs); bErr == nil {
			for i := range creators {
				if b, ok := badgeMap[creators[i].AccountID]; ok && (b.Tier != "" || b.Title != "" || b.Category != "") {
					creators[i].Badge = &api.BadgeInfo{
						Tier:     b.Tier,
						Title:    b.Title,
						Category: b.Category,
					}
				}
			}
		}
	}
	res.Creators = creators
	return res, nil
}

func (p *Profiles) CompleteOnboarding(ctx context.Context, accountID string, uid int64, interestTagIDs []int64, followUIDs []int64, now int64) (api.OnboardingResult, error) {
	if interestTagIDs == nil {
		interestTagIDs = []int64{}
	}
	_, err := p.settingsCol().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"interestTagIds":        interestTagIDs,
				"onboardingCompletedAt": now,
				"editDateTime":          now,
			},
			"$setOnInsert": bson.M{
				"UUID":           accountID,
				"uid":            uid,
				"createDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return api.OnboardingResult{}, err
	}
	followedCount := 0
	if len(followUIDs) > 0 && p.Accounts != nil && p.BatchFollow != nil {
		accMap, aErr := p.Accounts.BatchByUIDs(ctx, followUIDs)
		if aErr != nil {
			return api.OnboardingResult{}, aErr
		}
		targetIDs := make([]string, 0, len(followUIDs))
		for _, targetUID := range followUIDs {
			if targetUID <= 0 || targetUID == uid {
				continue
			}
			if acc, ok := accMap[targetUID]; ok && acc.AccountID != "" && acc.AccountID != accountID {
				targetIDs = append(targetIDs, acc.AccountID)
			}
		}
		if len(targetIDs) > 0 {
			n, fErr := p.BatchFollow.BatchFollow(ctx, accountID, uid, targetIDs)
			if fErr != nil {
				return api.OnboardingResult{}, fErr
			}
			followedCount = n
		}
	}
	return api.OnboardingResult{
		InterestTagIDs:        interestTagIDs,
		OnboardingCompleted:   true,
		OnboardingCompletedAt: now,
		FollowedCount:         followedCount,
	}, nil
}

func (p *Profiles) SetPinnedWorks(ctx context.Context, accountID string, uid int64, works []api.FeaturedWorkRef, now int64) ([]api.FeaturedWorkCard, error) {
	// Validate ownership when space.work-lookup@1 is wired.
	if p.Works != nil {
		for _, w := range works {
			summary, found, err := p.Works.ResolveWork(ctx, accountID, w.Kind, w.TargetID)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, api.ErrWorkNotFound
			}
			if summary.AuthorAccountID != "" && summary.AuthorAccountID != accountID {
				return nil, api.ErrWorkNotOwned
			}
			if summary.AuthorAccountID == "" && summary.AuthorUID > 0 && uid > 0 && summary.AuthorUID != uid {
				return nil, api.ErrWorkNotOwned
			}
		}
	}
	// Preserve existing pinnedAt timestamps for already-pinned items.
	var existing profileDoc
	err := p.infos().FindOne(ctx, bson.M{"UUID": accountID}, options.FindOne().SetProjection(bson.M{"featuredWorks": 1})).Decode(&existing)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	existingAt := make(map[string]int64, len(existing.FeaturedWorks))
	for _, ew := range existing.FeaturedWorks {
		existingAt[ew.Kind+":"+ew.TargetID] = ew.PinnedAt
	}
	docs := make([]featuredWorkDoc, 0, len(works))
	for _, w := range works {
		pinnedAt := now
		if prev, ok := existingAt[w.Kind+":"+w.TargetID]; ok && prev > 0 {
			pinnedAt = prev
		}
		docs = append(docs, featuredWorkDoc{
			Kind:     w.Kind,
			TargetID: w.TargetID,
			PinnedAt: pinnedAt,
		})
	}
	_, err = p.infos().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"featuredWorks": docs,
				"editDateTime":  now,
			},
			"$setOnInsert": bson.M{
				"UUID":           accountID,
				"uid":            uid,
				"createDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return nil, err
	}
	cards := p.hydrateFeaturedWorks(ctx, docs, accountID)
	if cards == nil {
		cards = []api.FeaturedWorkCard{}
	}
	return cards, nil
}

func generateVerifyToken() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func (p *Profiles) GetExternalLinks(ctx context.Context, accountID string) ([]api.ExternalLink, error) {
	var doc profileDoc
	err := p.infos().FindOne(ctx, bson.M{"UUID": accountID}, options.FindOne().SetProjection(bson.M{"externalLinks": 1})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return []api.ExternalLink{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]api.ExternalLink, 0, len(doc.ExternalLinks))
	for _, l := range doc.ExternalLinks {
		out = append(out, toAPIExternalLink(l))
	}
	return out, nil
}

func (p *Profiles) PutExternalLinks(ctx context.Context, accountID string, uid int64, links []api.ExternalLinkInput, now int64) ([]api.ExternalLink, error) {
	var existing profileDoc
	err := p.infos().FindOne(ctx, bson.M{"UUID": accountID}, options.FindOne().SetProjection(bson.M{"externalLinks": 1})).Decode(&existing)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	byID := make(map[string]externalLinkDoc, len(existing.ExternalLinks))
	byURL := make(map[string]externalLinkDoc, len(existing.ExternalLinks))
	for _, el := range existing.ExternalLinks {
		byID[el.LinkID] = el
		byURL[el.URL] = el
	}
	docs := make([]externalLinkDoc, 0, len(links))
	for _, in := range links {
		var prev externalLinkDoc
		var matched bool
		if in.LinkID != "" {
			prev, matched = byID[in.LinkID]
		}
		if !matched {
			prev, matched = byURL[in.URL]
		}
		if matched && prev.URL == in.URL {
			status := prev.Status
			verifiedAt := prev.VerifiedAt
			lastCheckedAt := prev.LastCheckedAt
			method := in.VerifyMethod
			if method == "" {
				method = prev.VerifyMethod
			}
			token := prev.VerifyToken
			if token == "" {
				token, err = generateVerifyToken()
				if err != nil {
					return nil, err
				}
			}
			if status == "" {
				status = extlink.StatusUnverified
			}
			docs = append(docs, externalLinkDoc{
				LinkID:        prev.LinkID,
				Label:         in.Label,
				URL:           in.URL,
				VerifyMethod:  method,
				VerifyToken:   token,
				Status:        status,
				VerifiedAt:    verifiedAt,
				LastCheckedAt: lastCheckedAt,
			})
			continue
		}
		linkID, err := entropy.UUIDv7(nil)
		if err != nil {
			return nil, err
		}
		token, err := generateVerifyToken()
		if err != nil {
			return nil, err
		}
		docs = append(docs, externalLinkDoc{
			LinkID:       linkID,
			Label:        in.Label,
			URL:          in.URL,
			VerifyMethod: in.VerifyMethod,
			VerifyToken:  token,
			Status:       extlink.StatusUnverified,
		})
	}
	_, err = p.infos().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"externalLinks": docs,
				"editDateTime":  now,
			},
			"$setOnInsert": bson.M{
				"UUID":           accountID,
				"uid":            uid,
				"createDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return nil, err
	}
	out := make([]api.ExternalLink, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIExternalLink(d))
	}
	return out, nil
}

func (p *Profiles) MarkExternalLinkPending(ctx context.Context, accountID, linkID, method string, now int64) (api.ExternalLink, error) {
	return p.updateExternalLinkStatus(ctx, accountID, linkID, method, extlink.StatusPending, now)
}

func (p *Profiles) UpdateExternalLinkVerification(ctx context.Context, accountID, linkID, method, status string, checkedAt int64) (api.ExternalLink, error) {
	return p.updateExternalLinkStatus(ctx, accountID, linkID, method, status, checkedAt)
}

func (p *Profiles) updateExternalLinkStatus(ctx context.Context, accountID, linkID, method, status string, now int64) (api.ExternalLink, error) {
	set := bson.M{
		"externalLinks.$.status": status,
		"editDateTime":           now,
	}
	if method != "" {
		set["externalLinks.$.verifyMethod"] = method
	}
	if status == extlink.StatusVerified {
		set["externalLinks.$.verifiedAt"] = now
		set["externalLinks.$.lastCheckedAt"] = now
	} else if status == extlink.StatusFailed {
		set["externalLinks.$.verifiedAt"] = int64(0)
		set["externalLinks.$.lastCheckedAt"] = now
	}
	var updated profileDoc
	err := p.infos().FindOneAndUpdate(
		ctx,
		bson.M{"UUID": accountID, "externalLinks.linkId": linkID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"externalLinks": 1}),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ExternalLink{}, api.ErrExternalLinkNotFound
	}
	if err != nil {
		return api.ExternalLink{}, err
	}
	for _, l := range updated.ExternalLinks {
		if l.LinkID == linkID {
			return toAPIExternalLink(l), nil
		}
	}
	return api.ExternalLink{}, api.ErrExternalLinkNotFound
}

// VerifyExternalLinkByJob loads the profile and executes DNS TXT or rel="me" verification
// for a specific linkId, updating its verification state in user-infos.
func (p *Profiles) VerifyExternalLinkByJob(ctx context.Context, verifier extlink.Verifier, accountID, linkID, method string) (api.ExternalLink, error) {
	var doc profileDoc
	err := p.infos().FindOne(ctx, bson.M{"UUID": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ExternalLink{}, api.ErrExternalLinkNotFound
	}
	if err != nil {
		return api.ExternalLink{}, err
	}
	var target *externalLinkDoc
	for i := range doc.ExternalLinks {
		if doc.ExternalLinks[i].LinkID == linkID {
			target = &doc.ExternalLinks[i]
			break
		}
	}
	if target == nil {
		return api.ExternalLink{}, api.ErrExternalLinkNotFound
	}
	if method == "" {
		method = target.VerifyMethod
	}
	if method == "" {
		method = extlink.MethodRelMe
	}
	ok, verifyErr := verifier.Verify(ctx, method, target.URL, target.VerifyToken, doc.UID, doc.Username)
	now := clock.Now(p.Clock).UnixMilli()
	status := extlink.StatusFailed
	if verifyErr == nil && ok {
		status = extlink.StatusVerified
	}
	return p.UpdateExternalLinkVerification(ctx, accountID, linkID, method, status, now)
}

// TouchActiveRegion updates lastActiveIpRegion on user-infos atomically only when
// the region changed or at least 15 minutes have elapsed since the previous write.
func (p *Profiles) TouchActiveRegion(ctx context.Context, accountID, countryCode, regionName string, nowMillis int64) error {
	countryCode = strings.ToUpper(strings.TrimSpace(countryCode))
	regionName = strings.TrimSpace(regionName)
	if accountID == "" || (countryCode == "" && regionName == "") {
		return nil
	}
	if nowMillis <= 0 {
		nowMillis = clock.Now(p.Clock).UnixMilli()
	}
	cutoff := nowMillis - int64(ipRegionThrottleWindow/time.Millisecond)
	filter := bson.M{
		"UUID": accountID,
		"$or": bson.A{
			bson.M{"lastActiveIpRegion": bson.M{"$exists": false}},
			bson.M{"lastActiveIpRegion.updatedAt": bson.M{"$lte": cutoff}},
			bson.M{"lastActiveIpRegion.countryCode": bson.M{"$ne": countryCode}},
			bson.M{"lastActiveIpRegion.regionName": bson.M{"$ne": regionName}},
		},
	}
	_, err := p.infos().UpdateOne(
		ctx,
		filter,
		bson.M{
			"$set": bson.M{
				"lastActiveIpRegion": ipRegionDoc{
					CountryCode: countryCode,
					RegionName:  regionName,
					UpdatedAt:   nowMillis,
				},
			},
		},
	)
	return err
}

func (p *Profiles) SetOnlineStatus(ctx context.Context, accountID string, uid int64, status api.OnlineStatus, now int64) (api.OnlineStatus, error) {
	_, err := p.infos().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"onlineStatus": onlineStatusDoc{
					Code:  status.Code,
					Label: status.Label,
					Emoji: status.Emoji,
				},
				"editDateTime": now,
			},
			"$setOnInsert": bson.M{
				"UUID":           accountID,
				"uid":            uid,
				"createDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return api.OnlineStatus{}, err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(accountID, uid)
	}
	return status, nil
}

func (p *Profiles) ClearOnlineStatus(ctx context.Context, accountID string, uid int64, now int64) error {
	_, err := p.infos().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$unset": bson.M{"onlineStatus": ""},
			"$set":   bson.M{"editDateTime": now},
		},
	)
	if err != nil {
		return err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(accountID, uid)
	}
	return nil
}

func (p *Profiles) SetMood(ctx context.Context, accountID string, uid int64, mood api.Mood, now int64) (api.Mood, error) {
	_, err := p.infos().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"mood": moodDoc{
					Text:      mood.Text,
					Emoji:     mood.Emoji,
					ExpiresAt: mood.ExpiresAt,
				},
				"editDateTime": now,
			},
			"$setOnInsert": bson.M{
				"UUID":           accountID,
				"uid":            uid,
				"createDateTime": now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return api.Mood{}, err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(accountID, uid)
	}
	return mood, nil
}

func (p *Profiles) ClearMood(ctx context.Context, accountID string, uid int64, now int64) error {
	_, err := p.infos().UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$unset": bson.M{"mood": ""},
			"$set":   bson.M{"editDateTime": now},
		},
	)
	if err != nil {
		return err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(accountID, uid)
	}
	return nil
}

// ExpireMoods clears expired mood signatures from user-infos and invalidates cached cards.
func (p *Profiles) ExpireMoods(ctx context.Context, nowMillis int64) (int64, error) {
	filter := bson.M{
		"mood.expiresAt": bson.M{"$gt": int64(0), "$lte": nowMillis},
	}
	var affected []struct {
		UUID string `bson:"UUID"`
		UID  int64  `bson:"uid"`
	}
	if p.Cards != nil {
		cur, err := p.infos().Find(ctx, filter, options.Find().SetProjection(bson.M{"UUID": 1, "uid": 1}).SetLimit(1000))
		if err != nil {
			return 0, err
		}
		defer cur.Close(ctx)
		if err := cur.All(ctx, &affected); err != nil {
			return 0, err
		}
	}
	res, err := p.infos().UpdateMany(ctx, filter, bson.M{"$unset": bson.M{"mood": ""}})
	if err != nil {
		return 0, err
	}
	if p.Cards != nil {
		for _, a := range affected {
			p.Cards.InvalidateCard(a.UUID, a.UID)
		}
	}
	return res.ModifiedCount, nil
}

func (p *Profiles) RecordVisit(ctx context.Context, targetUID int64, viewerAccountID string, viewerUID int64, now int64) error {
	if viewerAccountID == "" {
		return nil
	}
	if p.Accounts == nil {
		return errors.New("account directory unavailable")
	}
	target, found, err := p.Accounts.ByUID(ctx, targetUID)
	if err != nil {
		return err
	}
	if !found || target.AccountID == "" {
		return api.ErrNotFound
	}
	if target.AccountID == viewerAccountID {
		return nil
	}
	if p.Blocking != nil {
		blocked, byOther, _, bErr := p.Blocking.BlockRelations(ctx, viewerAccountID, target.AccountID, target.UID)
		if bErr != nil {
			return bErr
		}
		if blocked || byOther {
			return api.ErrBlocked
		}
	}
	viewerSettings, err := p.GetSettings(ctx, viewerAccountID)
	if err != nil {
		return err
	}
	if viewerSettings.Privacy.InvisibleVisit {
		return nil
	}
	_, err = p.visitorsCol().UpdateOne(
		ctx,
		bson.M{"spaceAccountId": target.AccountID, "visitorAccountId": viewerAccountID},
		bson.M{
			"$set": bson.M{
				"visitorUid":    viewerUID,
				"visitedAt":     now,
				"visitedAtDate": time.UnixMilli(now).UTC(),
			},
			"$setOnInsert": bson.M{
				"spaceAccountId":   target.AccountID,
				"visitorAccountId": viewerAccountID,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (p *Profiles) ListMyVisitors(ctx context.Context, accountID string, page, pageSize int) ([]api.Visitor, int64, bool, error) {
	settings, err := p.GetSettings(ctx, accountID)
	if err != nil {
		return nil, 0, false, err
	}
	if settings.Privacy.InvisibleVisit {
		return []api.Visitor{}, 0, true, nil
	}
	filter := bson.M{"spaceAccountId": accountID}
	total, err := p.visitorsCol().CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, false, err
	}
	if total == 0 {
		return []api.Visitor{}, 0, false, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := p.visitorsCol().Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "visitedAt", Value: -1}, {Key: "_id", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, false, err
	}
	defer cur.Close(ctx)
	var rows []visitorDoc
	if err := cur.All(ctx, &rows); err != nil {
		return nil, 0, false, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.VisitorAccountID)
	}
	profilesByID := make(map[string]profileDoc, len(ids))
	if len(ids) > 0 {
		pCur, err := p.infos().Find(ctx, bson.M{"UUID": bson.M{"$in": ids}}, options.Find().SetProjection(bson.M{
			"UUID": 1, "uid": 1, "username": 1, "userNickname": 1, "avatar": 1, "signature": 1,
		}))
		if err != nil {
			return nil, 0, false, err
		}
		defer pCur.Close(ctx)
		for pCur.Next(ctx) {
			var pd profileDoc
			if err := pCur.Decode(&pd); err != nil {
				return nil, 0, false, err
			}
			profilesByID[pd.UUID] = pd
		}
		if err := pCur.Err(); err != nil {
			return nil, 0, false, err
		}
	}
	out := make([]api.Visitor, 0, len(rows))
	for _, r := range rows {
		v := api.Visitor{
			AccountID: r.VisitorAccountID,
			UID:       r.VisitorUID,
			VisitedAt: r.VisitedAt,
		}
		if pd, ok := profilesByID[r.VisitorAccountID]; ok {
			if pd.UID > 0 {
				v.UID = pd.UID
			}
			v.Username = pd.Username
			v.Nickname = pd.Nickname
			v.Avatar = pd.Avatar
			v.Signature = pd.Signature
		}
		out = append(out, v)
	}
	return out, total, false, nil
}

func (p *Profiles) DeleteMyVisitor(ctx context.Context, accountID string, visitorUID int64) error {
	_, err := p.visitorsCol().DeleteOne(ctx, bson.M{"spaceAccountId": accountID, "visitorUid": visitorUID})
	return err
}

func (p *Profiles) ClearMyVisitors(ctx context.Context, accountID string) error {
	_, err := p.visitorsCol().DeleteMany(ctx, bson.M{"spaceAccountId": accountID})
	return err
}

// ExportAccountData serializes the account's profile, settings, and space visitor history
// for the dataexport.sources@1 contribution slot.
func ExportAccountData(ctx context.Context, db Source, accountID string) ([]byte, error) {
	if accountID == "" {
		return []byte("{}"), nil
	}
	mdb := docconn.Database(db)
	if mdb == nil {
		return nil, errors.New("profiles database unavailable")
	}
	var info profileDoc
	infoErr := mdb.Collection("user-infos").FindOne(ctx, bson.M{"UUID": accountID}).Decode(&info)
	if infoErr != nil && !errors.Is(infoErr, mongo.ErrNoDocuments) {
		return nil, infoErr
	}
	var settings settingsDoc
	settingsErr := mdb.Collection("user-settings").FindOne(ctx, bson.M{"UUID": accountID}).Decode(&settings)
	if settingsErr != nil && !errors.Is(settingsErr, mongo.ErrNoDocuments) {
		return nil, settingsErr
	}
	cur, err := mdb.Collection("space-visitors").Find(ctx, bson.M{
		"$or": bson.A{
			bson.M{"spaceAccountId": accountID},
			bson.M{"visitorAccountId": accountID},
		},
	}, options.Find().SetSort(bson.D{{Key: "visitedAt", Value: -1}}).SetLimit(5000))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var visitors []visitorDoc
	if err := cur.All(ctx, &visitors); err != nil {
		return nil, err
	}
	type exportVisitor struct {
		SpaceAccountID   string `json:"spaceAccountId"`
		VisitorAccountID string `json:"visitorAccountId"`
		VisitorUID       int64  `json:"visitorUid"`
		VisitedAt        int64  `json:"visitedAt"`
	}
	exportedVisitors := make([]exportVisitor, 0, len(visitors))
	for _, v := range visitors {
		exportedVisitors = append(exportedVisitors, exportVisitor{
			SpaceAccountID:   v.SpaceAccountID,
			VisitorAccountID: v.VisitorAccountID,
			VisitorUID:       v.VisitorUID,
			VisitedAt:        v.VisitedAt,
		})
	}
	type exportPayload struct {
		Profile  *api.Profile    `json:"profile,omitempty"`
		Settings *api.Settings   `json:"settings,omitempty"`
		Visitors []exportVisitor `json:"visitors"`
	}
	payload := exportPayload{Visitors: exportedVisitors}
	if infoErr == nil {
		prof := toAPIProfile(info, nil, time.Now().UnixMilli())
		payload.Profile = &prof
	}
	if settingsErr == nil {
		s := toAPISettings(settings)
		payload.Settings = &s
	}
	return json.Marshal(payload)
}

// AnonymizeAccount wipes PII, personal media, links, status/mood, and visitor traces
// upon account deletion cooling-off completion for the accounts.cleanup@1 slot.
func AnonymizeAccount(ctx context.Context, db Source, cards CardInvalidator, clk clock.Source, accountID string) error {
	if accountID == "" {
		return nil
	}
	mdb := docconn.Database(db)
	if mdb == nil {
		return errors.New("profiles database unavailable")
	}
	now := clock.Now(clk).UnixMilli()
	sum := sha256.Sum256([]byte("dokidoki:anonymized:" + accountID))
	anonUsername := "deleted_" + hex.EncodeToString(sum[:6]) // 20 chars, valid lowercase username

	var saved struct {
		UID int64 `bson:"uid"`
	}
	err := mdb.Collection("user-infos").FindOneAndUpdate(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"username":             anonUsername,
				"usernameLowerCase":    anonUsername,
				"userNickname":         "",
				"signature":            "",
				"avatar":               "",
				"userBannerImage":      "",
				"gender":               "",
				"userBirthday":         "",
				"isUpdatedAfterReview": false,
				"editDateTime":         now,
			},
			"$unset": bson.M{
				"bannerCrop":         "",
				"featuredWorks":      "",
				"externalLinks":      "",
				"lastActiveIpRegion": "",
				"onlineStatus":       "",
				"mood":               "",
			},
		},
		options.FindOneAndUpdate().SetProjection(bson.M{"uid": 1}),
	).Decode(&saved)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	if _, err := mdb.Collection("user-settings").UpdateOne(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{
			"$set": bson.M{
				"privacy":        bson.M{},
				"interestTagIds": bson.A{},
				"editDateTime":   now,
			},
		},
	); err != nil {
		return err
	}
	if _, err := mdb.Collection("space-visitors").DeleteMany(ctx, bson.M{
		"$or": bson.A{
			bson.M{"spaceAccountId": accountID},
			bson.M{"visitorAccountId": accountID},
		},
	}); err != nil {
		return err
	}
	if cards != nil {
		cards.InvalidateCard(accountID, saved.UID)
	}
	return nil
}

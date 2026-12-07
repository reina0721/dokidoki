package store

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Names struct{ Database Source }

// NameAvailable performs an indexed case-insensitive username uniqueness check via
// usernameLowerCase, with an anchored ReDoS-safe regex fallback for legacy documents.
func (p Names) NameAvailable(ctx context.Context, name, exclude string) (bool, error) {
	norm := profile.NormalizeUsername(name)
	lower := strings.ToLower(norm)
	if lower == "" {
		return false, nil
	}
	filter := bson.M{
		"$or": bson.A{
			bson.M{"usernameLowerCase": lower},
			bson.M{
				"usernameLowerCase": bson.M{"$in": bson.A{nil, ""}},
				"username":          bson.Regex{Pattern: "^" + regexp.QuoteMeta(norm) + "$", Options: "i"},
			},
		},
	}
	if exclude != "" {
		filter["UUID"] = bson.M{"$ne": exclude}
	}
	err := docconn.Database(p.Database).Collection("user-infos").FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return true, nil
	}
	return false, err
}

func (p Names) ResolveByUsername(ctx context.Context, username string) (api.UsernameMatch, bool, error) {
	norm := profile.NormalizeUsername(username)
	lower := strings.ToLower(norm)
	if lower == "" {
		return api.UsernameMatch{}, false, nil
	}
	col := docconn.Database(p.Database).Collection("user-infos")
	proj := options.FindOne().SetProjection(bson.M{"UUID": 1, "uid": 1, "username": 1})
	var row struct {
		UUID     string `bson:"UUID"`
		UID      int64  `bson:"uid"`
		Username string `bson:"username"`
	}
	err := col.FindOne(ctx, bson.M{"usernameLowerCase": lower}, proj).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = col.FindOne(ctx, bson.M{
			"usernameLowerCase": bson.M{"$in": bson.A{nil, ""}},
			"username":          bson.Regex{Pattern: "^" + regexp.QuoteMeta(norm) + "$", Options: "i"},
		}, proj).Decode(&row)
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.UsernameMatch{}, false, nil
	}
	if err != nil {
		return api.UsernameMatch{}, false, err
	}
	return api.UsernameMatch{
		AccountID: row.UUID,
		UID:       row.UID,
		Username:  row.Username,
	}, true, nil
}

// BatchByUsernames resolves normalized usernames case-insensitively and returns
// matches keyed by lowercase normalized username.
func (p Names) BatchByUsernames(ctx context.Context, usernames []string) (map[string]api.UsernameMatch, error) {
	out := make(map[string]api.UsernameMatch, len(usernames))
	if len(usernames) == 0 {
		return out, nil
	}
	lowers := make([]string, 0, len(usernames))
	normByLower := make(map[string]string, len(usernames))
	for _, raw := range usernames {
		norm := profile.NormalizeUsername(raw)
		lower := strings.ToLower(norm)
		if lower == "" {
			continue
		}
		if _, seen := normByLower[lower]; seen {
			continue
		}
		normByLower[lower] = norm
		lowers = append(lowers, lower)
	}
	if len(lowers) == 0 {
		return out, nil
	}
	col := docconn.Database(p.Database).Collection("user-infos")
	cur, err := col.Find(
		ctx,
		bson.M{"usernameLowerCase": bson.M{"$in": lowers}},
		options.Find().SetProjection(bson.M{"UUID": 1, "uid": 1, "username": 1, "usernameLowerCase": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			UUID              string `bson:"UUID"`
			UID               int64  `bson:"uid"`
			Username          string `bson:"username"`
			UsernameLowerCase string `bson:"usernameLowerCase"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		key := row.UsernameLowerCase
		if key == "" {
			key = strings.ToLower(profile.NormalizeUsername(row.Username))
		}
		out[key] = api.UsernameMatch{
			AccountID: row.UUID,
			UID:       row.UID,
			Username:  row.Username,
		}
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	// Fallback for any requested names not yet matched (legacy docs lacking usernameLowerCase).
	for _, lower := range lowers {
		if _, ok := out[lower]; ok {
			continue
		}
		norm := normByLower[lower]
		var row struct {
			UUID     string `bson:"UUID"`
			UID      int64  `bson:"uid"`
			Username string `bson:"username"`
		}
		err := col.FindOne(
			ctx,
			bson.M{
				"usernameLowerCase": bson.M{"$in": bson.A{nil, ""}},
				"username":          bson.Regex{Pattern: "^" + regexp.QuoteMeta(norm) + "$", Options: "i"},
			},
			options.FindOne().SetProjection(bson.M{"UUID": 1, "uid": 1, "username": 1}),
		).Decode(&row)
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[lower] = api.UsernameMatch{
			AccountID: row.UUID,
			UID:       row.UID,
			Username:  row.Username,
		}
	}
	return out, nil
}

func (p *Profiles) UpdateProfile(ctx context.Context, accountID string, uid int64, patch api.ProfilePatch) (api.Profile, error) {
	set := bson.M{"editDateTime": patch.EditedAt}
	unset := bson.M{}
	if patch.Username != nil {
		set["username"] = *patch.Username
		set["usernameLowerCase"] = strings.ToLower(profile.NormalizeUsername(*patch.Username))
	}
	if patch.Nickname != nil {
		set["userNickname"] = *patch.Nickname
	}
	if patch.Avatar != nil {
		set["avatar"] = *patch.Avatar
	}
	if patch.BannerImage != nil {
		set["userBannerImage"] = *patch.BannerImage
	}
	if patch.ClearBannerCrop {
		unset["bannerCrop"] = ""
	} else if patch.BannerCrop != nil {
		set["bannerCrop"] = bannerCropDoc{
			FocusX: patch.BannerCrop.FocusX,
			FocusY: patch.BannerCrop.FocusY,
			Zoom:   patch.BannerCrop.Zoom,
		}
	}
	if patch.Signature != nil {
		set["signature"] = *patch.Signature
	}
	if patch.Gender != nil {
		set["gender"] = *patch.Gender
	}
	if patch.Birthday != nil {
		set["userBirthday"] = *patch.Birthday
	}
	if patch.PendingReview != nil {
		set["isUpdatedAfterReview"] = *patch.PendingReview
	}
	if patch.EditorID != "" {
		set["editOperatorUUID"] = patch.EditorID
	}

	nowMillis := clock.Now(p.Clock).UnixMilli()
	updateDoc := bson.M{
		"$set":         set,
		"$setOnInsert": bson.M{"UUID": accountID, "uid": uid, "createDateTime": nowMillis},
	}
	if len(unset) > 0 {
		updateDoc["$unset"] = unset
	}

	writeDoc := func(wctx context.Context) (profileDoc, error) {
		var saved profileDoc
		err := p.infos().FindOneAndUpdate(
			wctx,
			bson.M{"UUID": accountID},
			updateDoc,
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&saved)
		if mongo.IsDuplicateKeyError(err) {
			return profileDoc{}, api.ErrUsernameTaken
		}
		return saved, err
	}

	var saved profileDoc
	var err error
	needsAssetTx := (patch.Avatar != nil || patch.BannerImage != nil) && p.References != nil && p.Tx != nil
	if needsAssetTx {
		err = p.Tx.Within(ctx, func(tx context.Context) error {
			saved, err = writeDoc(tx)
			if err != nil {
				return err
			}
			if patch.Avatar != nil {
				owner := strconv.FormatInt(uid, 10)
				if uid <= 0 {
					owner = accountID
				}
				if err := p.References.Attach(tx, owner, "avatar", "profile/"+accountID, "avatar", *patch.Avatar); err != nil {
					return err
				}
			}
			if patch.BannerImage != nil {
				if err := p.References.Attach(tx, accountID, "profile-banner", "profile/"+accountID, "banner", *patch.BannerImage); err != nil {
					return err
				}
			}
			return nil
		})
	} else {
		saved, err = writeDoc(ctx)
	}
	if err != nil {
		return api.Profile{}, err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(accountID, uid)
	}
	return toAPIProfile(saved, nil, nowMillis), nil
}

func (p *Profiles) GetPublicProfile(ctx context.Context, uid int64, viewerAccountID string) (api.Profile, error) {
	if p.Accounts == nil {
		return api.Profile{}, errors.New("account directory unavailable")
	}
	acc, found, err := p.Accounts.ByUID(ctx, uid)
	if err != nil {
		return api.Profile{}, err
	}
	if !found {
		return api.Profile{}, api.ErrNotFound
	}
	var follow bool
	if viewerAccountID != "" && viewerAccountID != acc.AccountID {
		if p.Blocking != nil {
			blocked, byOther, _, berr := p.Blocking.BlockRelations(ctx, viewerAccountID, acc.AccountID, uid)
			if berr != nil {
				return api.Profile{}, berr
			}
			if blocked || byOther {
				return api.Profile{}, api.ErrBlocked
			}
		}
		if p.Following != nil {
			follow, err = p.Following.IsFollowing(ctx, viewerAccountID, acc.AccountID)
			if err != nil {
				return api.Profile{}, err
			}
		}
	}
	var doc profileDoc
	err = p.infos().FindOne(ctx, bson.M{"uid": uid}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Profile{}, api.ErrNotFound
	}
	if err != nil {
		return api.Profile{}, err
	}
	settings, err := p.GetSettings(ctx, acc.AccountID)
	if err != nil {
		return api.Profile{}, err
	}
	nowMillis := clock.Now(p.Clock).UnixMilli()
	out := toAPIProfile(doc, &acc, nowMillis)
	out.Email = "" // Public profiles never disclose email.
	out.IsFollowing = follow
	out.IsSelf = viewerAccountID != "" && viewerAccountID == acc.AccountID
	out.DisallowSearchIndexing = settings.Privacy.DisallowSearchIndexing
	out.DisallowAICrawling = settings.Privacy.DisallowAICrawling
	out.TimelineRange = settings.Privacy.TimelineRange

	// Enforce invisible online status and website visibility privacy for non-self viewers.
	if !out.IsSelf {
		if out.OnlineStatus != nil && out.OnlineStatus.Code == "invisible" {
			out.OnlineStatus = nil
		}
		switch settings.Privacy.Website {
		case "private":
			out.ExternalLinks = nil
		case "followers":
			if !follow {
				out.ExternalLinks = nil
			}
		}
		// Never expose ownership verification tokens on public profiles.
		for i := range out.ExternalLinks {
			out.ExternalLinks[i].VerifyToken = ""
		}
	}

	p.hydrateProfileExtras(ctx, &out, doc.FeaturedWorks, viewerAccountID)
	return out, nil
}

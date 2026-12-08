package store

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type Names struct{ Store datastore.Store }

// NameAvailable performs an indexed case-insensitive username uniqueness check via
// usernameLowerCase, with an anchored ReDoS-safe regex fallback for legacy documents.
func (p Names) NameAvailable(ctx context.Context, name, exclude string) (bool, error) {
	if p.Store == nil {
		return false, errors.New("profiles datastore unavailable")
	}
	norm := profile.NormalizeUsername(name)
	lower := strings.ToLower(norm)
	if lower == "" {
		return false, nil
	}
	matchName := datastore.Or(
		datastore.Eq("usernameLowerCase", lower),
		datastore.And(
			datastore.Or(datastore.Eq("usernameLowerCase", nil), datastore.Eq("usernameLowerCase", "")),
			datastore.Regex("username", "^"+regexp.QuoteMeta(norm)+"$", true),
		),
	)
	filter := matchName
	if exclude != "" {
		filter = datastore.And(matchName, datastore.Ne("UUID", exclude))
	}
	err := p.Store.Collection("user-infos").FindOne(ctx, filter, datastore.FindOneOptions{Projection: []string{"_id"}}, nil)
	if errors.Is(err, datastore.ErrNotFound) {
		return true, nil
	}
	return false, err
}

func (p Names) ResolveByUsername(ctx context.Context, username string) (api.UsernameMatch, bool, error) {
	if p.Store == nil {
		return api.UsernameMatch{}, false, errors.New("profiles datastore unavailable")
	}
	norm := profile.NormalizeUsername(username)
	lower := strings.ToLower(norm)
	if lower == "" {
		return api.UsernameMatch{}, false, nil
	}
	col := p.Store.Collection("user-infos")
	opts := datastore.FindOneOptions{Projection: []string{"UUID", "uid", "username"}}
	var row struct {
		UUID     string `store:"UUID"`
		UID      int64  `store:"uid"`
		Username string `store:"username"`
	}
	err := col.FindOne(ctx, datastore.Eq("usernameLowerCase", lower), opts, &row)
	if errors.Is(err, datastore.ErrNotFound) {
		err = col.FindOne(ctx, datastore.And(
			datastore.Or(datastore.Eq("usernameLowerCase", nil), datastore.Eq("usernameLowerCase", "")),
			datastore.Regex("username", "^"+regexp.QuoteMeta(norm)+"$", true),
		), opts, &row)
	}
	if errors.Is(err, datastore.ErrNotFound) {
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
	if p.Store == nil {
		return nil, errors.New("profiles datastore unavailable")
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
	col := p.Store.Collection("user-infos")
	var rows []struct {
		UUID              string `store:"UUID"`
		UID               int64  `store:"uid"`
		Username          string `store:"username"`
		UsernameLowerCase string `store:"usernameLowerCase"`
	}
	if err := col.Find(
		ctx,
		datastore.In("usernameLowerCase", lowers),
		datastore.FindOptions{Projection: []string{"UUID", "uid", "username", "usernameLowerCase"}},
		&rows,
	); err != nil {
		return nil, err
	}
	for _, row := range rows {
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
	// Fallback for any requested names not yet matched (legacy docs lacking usernameLowerCase).
	for _, lower := range lowers {
		if _, ok := out[lower]; ok {
			continue
		}
		norm := normByLower[lower]
		var row struct {
			UUID     string `store:"UUID"`
			UID      int64  `store:"uid"`
			Username string `store:"username"`
		}
		err := col.FindOne(
			ctx,
			datastore.And(
				datastore.Or(datastore.Eq("usernameLowerCase", nil), datastore.Eq("usernameLowerCase", "")),
				datastore.Regex("username", "^"+regexp.QuoteMeta(norm)+"$", true),
			),
			datastore.FindOneOptions{Projection: []string{"UUID", "uid", "username"}},
			&row,
		)
		if errors.Is(err, datastore.ErrNotFound) {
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
	if p.Store == nil {
		return api.Profile{}, errors.New("profiles datastore unavailable")
	}
	nowMillis := clock.Now(p.Clock).UnixMilli()
	mut := datastore.NewMutation().
		Set("editDateTime", patch.EditedAt).
		SetOnInsert("UUID", accountID).
		SetOnInsert("uid", uid).
		SetOnInsert("createDateTime", nowMillis)

	if patch.Username != nil {
		mut = mut.
			Set("username", *patch.Username).
			Set("usernameLowerCase", strings.ToLower(profile.NormalizeUsername(*patch.Username)))
	}
	if patch.Nickname != nil {
		mut = mut.Set("userNickname", *patch.Nickname)
	}
	if patch.Avatar != nil {
		mut = mut.Set("avatar", *patch.Avatar)
	}
	if patch.BannerImage != nil {
		mut = mut.Set("userBannerImage", *patch.BannerImage)
	}
	if patch.ClearBannerCrop {
		mut = mut.Unset("bannerCrop")
	} else if patch.BannerCrop != nil {
		mut = mut.Set("bannerCrop", bannerCropDoc{
			FocusX: patch.BannerCrop.FocusX,
			FocusY: patch.BannerCrop.FocusY,
			Zoom:   patch.BannerCrop.Zoom,
		})
	}
	if patch.Signature != nil {
		mut = mut.Set("signature", *patch.Signature)
	}
	if patch.Gender != nil {
		mut = mut.Set("gender", *patch.Gender)
	}
	if patch.Birthday != nil {
		mut = mut.Set("userBirthday", *patch.Birthday)
	}
	if patch.PendingReview != nil {
		mut = mut.Set("isUpdatedAfterReview", *patch.PendingReview)
	}
	if patch.EditorID != "" {
		mut = mut.Set("editOperatorUUID", patch.EditorID)
	}

	var saved profileDoc
	err := p.infos().FindOneAndUpdate(
		ctx,
		datastore.Eq("UUID", accountID),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&saved,
	)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return api.Profile{}, api.ErrUsernameTaken
	}
	if err != nil {
		return api.Profile{}, err
	}
	if p.References != nil {
		if patch.Avatar != nil {
			owner := strconv.FormatInt(uid, 10)
			if uid <= 0 {
				owner = accountID
			}
			if err := p.References.Attach(ctx, owner, "avatar", "profile/"+accountID, "avatar", *patch.Avatar); err != nil {
				return api.Profile{}, err
			}
		}
		if patch.BannerImage != nil {
			if err := p.References.Attach(ctx, accountID, "profile-banner", "profile/"+accountID, "banner", *patch.BannerImage); err != nil {
				return api.Profile{}, err
			}
		}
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
	err = p.infos().FindOne(ctx, datastore.Eq("uid", uid), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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

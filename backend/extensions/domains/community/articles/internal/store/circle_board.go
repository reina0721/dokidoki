package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
)

func toCircleBoardPost(a api.Article) domain.CircleBoardPost {
	status := "active"
	switch a.Status {
	case api.StatusPending:
		status = "pending"
	case api.StatusArchived, api.StatusRejected:
		status = "removed"
	}
	var ipCC, ipName string
	if a.IPRegion != nil {
		ipCC = a.IPRegion.CountryCode
		ipName = a.IPRegion.RegionName
	}
	lastReplied := a.LastRepliedAt
	if lastReplied == 0 {
		if a.PublishedAt > 0 {
			lastReplied = a.PublishedAt
		} else {
			lastReplied = a.CreatedAt
		}
	}
	created := a.PublishedAt
	if created == 0 {
		created = a.CreatedAt
	}
	return domain.CircleBoardPost{
		PostID:          a.ArticleID,
		ArticleNo:       a.ArticleNo,
		ShortCode:       a.ShortCode,
		CircleID:        a.CircleID,
		FlairID:         a.FlairID,
		CircleOnly:      a.CircleOnly,
		AuthorAccountID: a.AuthorAccountID,
		AuthorUID:       a.AuthorUID,
		Title:           a.Title,
		Body:            a.Markdown,
		TemplateValues:  maps.Clone(a.TemplateValues),
		MediaKeys:       slices.Clone(a.ImageKeys),
		TagIDs:          slices.Clone(a.TagIDs),
		Status:          status,
		Pinned:          a.CirclePinned,
		Essence:         a.CircleEssence,
		EssenceCategory: a.CircleEssenceCategory,
		Locked:          a.CircleLocked,
		Flagged:         a.Flagged,
		ReplyCount:      a.ReplyCount,
		LikeCount:       a.LikeCount,
		ViewCount:       a.ViewCount,
		HotScore:        a.HotScore,
		IPCountryCode:   ipCC,
		IPRegionName:    ipName,
		LastRepliedAt:   lastReplied,
		CreatedAt:       created,
		UpdatedAt:       a.UpdatedAt,
	}
}

func composeCirclePostMarkdown(body string, mediaKeys []string) string {
	trimmed := strings.TrimSpace(body)
	var extraImgs []string
	for _, k := range mediaKeys {
		k = strings.TrimSpace(k)
		if k != "" && !strings.Contains(trimmed, k) {
			extraImgs = append(extraImgs, "![]("+k+")")
		}
	}
	if len(extraImgs) == 0 {
		return trimmed
	}
	return trimmed + "\n\n" + strings.Join(extraImgs, "\n\n")
}

// CreateCirclePost creates a circle-mounted unified rich article from a quick circle post submission.
func (s *ArticleStore) CreateCirclePost(ctx context.Context, in domain.CircleBoardCreateInput) (domain.CircleBoardPost, error) {
	fullMD := composeCirclePostMarkdown(in.Body, in.MediaKeys)
	processed, err := s.processor().Process(richtext.Input{
		Format:   api.FormatMarkdown,
		Markdown: fullMD,
	})
	if err != nil {
		return domain.CircleBoardPost{}, err
	}
	for _, mk := range in.MediaKeys {
		mk = strings.TrimSpace(mk)
		if mk != "" && !slices.Contains(processed.ImageKeys, mk) {
			processed.ImageKeys = append(processed.ImageKeys, mk)
		}
	}
	status := api.StatusPublished
	if in.Status == "pending" {
		status = api.StatusPending
	}
	vis := api.VisibilityPublic
	if in.PrivateCircle {
		vis = api.VisibilityCircleMembersOnly
	}
	var ip *api.IPRegion
	if in.IPCountryCode != "" || in.IPRegionName != "" {
		ip = &api.IPRegion{CountryCode: in.IPCountryCode, RegionName: in.IPRegionName}
	}
	var summary string
	if len(processed.Paragraphs) > 0 {
		summary = processed.Paragraphs[0].Preview
	}
	cover := ""
	if len(processed.ImageKeys) > 0 {
		cover = processed.ImageKeys[0]
	}
	created, err := s.CreateArticle(ctx, api.CreateArticleInput{
		AuthorAccountID:     in.AuthorAccountID,
		AuthorUID:           in.AuthorUID,
		Title:               in.Title,
		Summary:             summary,
		Cover:               cover,
		Format:              processed.Format,
		Markdown:            processed.Markdown,
		ASTBlocks:           processed.ASTBlocks,
		SanitizedHTML:       processed.SanitizedHTML,
		TOC:                 processed.TOC,
		Paragraphs:          processed.Paragraphs,
		PaywallAfterBlockID: processed.PaywallAfterBlockID,
		WordCount:           processed.WordCount,
		ReadingTimeSeconds:  processed.ReadingTimeSeconds,
		EmbeddedRefs:        processed.EmbeddedRefs,
		ImageKeys:           processed.ImageKeys,
		HasMath:             processed.HasMath,
		HasCode:             processed.HasCode,
		TagIDs:              slices.Clone(in.TagIDs),
		CircleID:            in.CircleID,
		FlairID:             in.FlairID,
		TemplateValues:      maps.Clone(in.TemplateValues),
		CircleOnly:          in.CircleOnly,
		Visibility:          vis,
		Status:              status,
		Flagged:             in.Flagged,
		AgeRating:           "all",
		CommentPolicy:       api.CommentPolicy{Mode: api.CommentPolicyOpen},
		IPRegion:            ip,
		HotScore:            in.HotScore,
		ChangeSummary:       "circle post",
		Now:                 in.Now,
	})
	if err != nil {
		return domain.CircleBoardPost{}, err
	}
	return toCircleBoardPost(created), nil
}

// GetCirclePost resolves a circle-mounted article by articleId, articleNo, cv<no>, or DA1... shortcode.
func (s *ArticleStore) GetCirclePost(ctx context.Context, postRef string) (domain.CircleBoardPost, bool, error) {
	art, err := s.GetArticle(ctx, postRef)
	if errors.Is(err, api.ErrNotFound) {
		return domain.CircleBoardPost{}, false, nil
	}
	if err != nil {
		return domain.CircleBoardPost{}, false, err
	}
	if art.CircleID == "" {
		return domain.CircleBoardPost{}, false, nil
	}
	return toCircleBoardPost(art), true, nil
}

// ListCirclePosts queries unified articles mounted to q.CircleID sorted by pinned + (last_replied | hot | latest).
func (s *ArticleStore) ListCirclePosts(ctx context.Context, q domain.CircleBoardListQuery) ([]domain.CircleBoardPost, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{
		datastore.Eq("circleId", q.CircleID),
		datastore.Eq("status", api.StatusPublished),
	}
	if q.FlairID != "" {
		clauses = append(clauses, datastore.Eq("flairId", q.FlairID))
	}
	if q.EssenceOnly {
		clauses = append(clauses, datastore.Eq("circleEssence", true))
	}
	if q.EssenceCategory != "" {
		clauses = append(clauses, datastore.Eq("circleEssenceCategory", q.EssenceCategory))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("summary", q.Query, true),
		))
	}
	if len(q.ExcludedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.ExcludedAuthors))
	}
	if len(q.ExcludedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.ExcludedTagIDs))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(articlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.CircleBoardPost{}, 0, nil
	}

	sortSpec := []datastore.SortField{datastore.Desc("circlePinned"), datastore.Desc("lastRepliedAt"), datastore.Desc("articleId")}
	switch q.Sort {
	case api.CircleSortHot:
		sortSpec = []datastore.SortField{datastore.Desc("circlePinned"), datastore.Desc("hotScore"), datastore.Desc("articleId")}
	case api.CircleSortLatest:
		sortSpec = []datastore.SortField{datastore.Desc("circlePinned"), datastore.Desc("publishedAt"), datastore.Desc("articleId")}
	}
	page, pageSize := clampOffsetPage(q.Page, q.PageSize)
	var docs []articleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]domain.CircleBoardPost, 0, len(docs))
	for _, d := range docs {
		art := fromArticleDoc(d)
		normalizeArticleSlices(&art)
		out = append(out, toCircleBoardPost(art))
	}
	return out, total, nil
}

// ListCircleEssence returns curated circle essence articles and distinct essence categories.
func (s *ArticleStore) ListCircleEssence(ctx context.Context, q domain.CircleBoardListQuery) (domain.CircleBoardEssenceResult, error) {
	q.EssenceOnly = true
	rows, total, err := s.ListCirclePosts(ctx, q)
	if err != nil {
		return domain.CircleBoardEssenceResult{}, err
	}
	ds, err := s.store()
	if err != nil {
		return domain.CircleBoardEssenceResult{}, err
	}
	var catRows []struct {
		Category string `store:"circleEssenceCategory"`
	}
	_ = ds.Collection(articlesCollection).Find(
		ctx,
		datastore.And(
			datastore.Eq("circleId", q.CircleID),
			datastore.Eq("status", api.StatusPublished),
			datastore.Eq("circleEssence", true),
		),
		datastore.FindOptions{Projection: []string{"circleEssenceCategory"}},
		&catRows,
	)
	var cats []string
	for _, r := range catRows {
		c := strings.TrimSpace(r.Category)
		if c != "" && !slices.Contains(cats, c) {
			cats = append(cats, c)
		}
	}
	slices.Sort(cats)
	return domain.CircleBoardEssenceResult{
		Posts:      rows,
		Total:      total,
		Categories: cats,
	}, nil
}

// UpdateCirclePost updates a circle-mounted article through legacy circle-posts PATCH payloads.
func (s *ArticleStore) UpdateCirclePost(ctx context.Context, in domain.CircleBoardUpdateInput) (domain.CircleBoardPost, bool, error) {
	cur, err := s.GetArticle(ctx, in.PostID)
	if errors.Is(err, api.ErrNotFound) || cur.CircleID == "" {
		return domain.CircleBoardPost{}, false, nil
	}
	if err != nil {
		return domain.CircleBoardPost{}, false, err
	}

	upd := api.UpdateArticleInput{
		ArticleID:         cur.ArticleID,
		ActorAccountID:    in.ActorAccountID,
		FlairID:           in.FlairID,
		Title:             in.Title,
		TemplateValues:    in.TemplateValues,
		TemplateValuesSet: in.TemplateValuesSet,
		TagIDs:            in.TagIDs,
		TagIDsSet:         in.TagIDsSet,
		Flagged:           in.Flagged,
		ChangeSummary:     "circle post edit",
		Now:               in.Now,
	}
	if in.Body != nil || in.MediaKeysSet {
		body := cur.Markdown
		if in.Body != nil {
			body = *in.Body
		}
		media := cur.ImageKeys
		if in.MediaKeysSet {
			media = in.MediaKeys
		}
		fullMD := composeCirclePostMarkdown(body, media)
		processed, pErr := s.processor().Process(richtext.Input{
			Format:     api.FormatMarkdown,
			Markdown:   fullMD,
			PrevBlocks: cur.ASTBlocks,
		})
		if pErr != nil {
			return domain.CircleBoardPost{}, true, pErr
		}
		for _, mk := range media {
			mk = strings.TrimSpace(mk)
			if mk != "" && !slices.Contains(processed.ImageKeys, mk) {
				processed.ImageKeys = append(processed.ImageKeys, mk)
			}
		}
		upd.ContentUpdated = true
		upd.Format = &processed.Format
		upd.Markdown = &processed.Markdown
		upd.ASTBlocks = processed.ASTBlocks
		upd.ASTBlocksSet = true
		upd.SanitizedHTML = &processed.SanitizedHTML
		upd.WordCount = &processed.WordCount
		upd.ReadingTimeSeconds = &processed.ReadingTimeSeconds
		upd.TOC = processed.TOC
		upd.Paragraphs = processed.Paragraphs
		upd.PaywallAfterBlockID = &processed.PaywallAfterBlockID
		upd.EmbeddedRefs = processed.EmbeddedRefs
		upd.ImageKeys = processed.ImageKeys
		upd.HasMath = &processed.HasMath
		upd.HasCode = &processed.HasCode
		if len(processed.Paragraphs) > 0 {
			sum := processed.Paragraphs[0].Preview
			upd.Summary = &sum
		}
	}
	updated, err := s.UpdateArticle(ctx, upd)
	if err != nil {
		return domain.CircleBoardPost{}, true, err
	}
	return toCircleBoardPost(updated), true, nil
}

// DeleteCirclePostByAuthor deletes an author's own circle-mounted article.
func (s *ArticleStore) DeleteCirclePostByAuthor(ctx context.Context, postID, actorAccountID string, now int64) (bool, error) {
	cur, err := s.GetArticle(ctx, postID)
	if errors.Is(err, api.ErrNotFound) || cur.CircleID == "" {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := s.DeleteArticle(ctx, cur.ArticleID, actorAccountID, false, now); err != nil {
		return true, err
	}
	return true, nil
}

// BumpCirclePost advances lastRepliedAt, replyCount, and hotScore on a circle-mounted article.
func (s *ArticleStore) BumpCirclePost(ctx context.Context, postID string, replyDelta, repliedAt int64, hotGravity float64) (domain.CircleBoardPost, bool, error) {
	ds, err := s.store()
	if err != nil {
		return domain.CircleBoardPost{}, false, err
	}
	cur, err := s.GetArticle(ctx, postID)
	if errors.Is(err, api.ErrNotFound) || cur.CircleID == "" {
		return domain.CircleBoardPost{}, false, nil
	}
	if err != nil {
		return domain.CircleBoardPost{}, false, err
	}
	if cur.CircleLocked {
		return domain.CircleBoardPost{}, true, api.ErrCircleLocked
	}
	ts := s.nowMillis(repliedAt)
	var out api.Article
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		nextReplies := max(int64(0), cur.ReplyCount+replyDelta)
		pubAt := cur.PublishedAt
		if pubAt == 0 {
			pubAt = cur.CreatedAt
		}
		hot := computeArticleHotScore(nextReplies, cur.LikeCount, cur.ViewCount, pubAt, hotGravity)
		var outDoc articleDoc
		if err := ds.Collection(articlesCollection).FindOneAndUpdate(
			txCtx,
			datastore.Eq("articleId", cur.ArticleID),
			datastore.NewMutation().
				Set("replyCount", nextReplies).
				Set("lastRepliedAt", ts).
				Set("hotScore", hot),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			return err
		}
		out = fromArticleDoc(outDoc)
		normalizeArticleSlices(&out)
		return nil
	})
	if err != nil {
		return domain.CircleBoardPost{}, true, err
	}
	return toCircleBoardPost(out), true, nil
}

func (s *ArticleStore) mutateCircleGovernanceFlag(
	ctx context.Context,
	postID string,
	mut datastore.Mutation,
	action string,
	actorAccountID string,
	actorUID int64,
	reason, detail string,
	now int64,
) (domain.CircleBoardPost, bool, error) {
	ds, err := s.store()
	if err != nil {
		return domain.CircleBoardPost{}, false, err
	}
	cur, err := s.GetArticle(ctx, postID)
	if errors.Is(err, api.ErrNotFound) || cur.CircleID == "" {
		return domain.CircleBoardPost{}, false, nil
	}
	if err != nil {
		return domain.CircleBoardPost{}, false, err
	}
	ts := s.nowMillis(now)
	var outDoc articleDoc
	if err := ds.Collection(articlesCollection).FindOneAndUpdate(
		ctx,
		datastore.Eq("articleId", cur.ArticleID),
		mut.Set("updatedAt", ts),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&outDoc,
	); err != nil {
		return domain.CircleBoardPost{}, true, err
	}
	out := fromArticleDoc(outDoc)
	normalizeArticleSlices(&out)
	if s.Venue != nil {
		_ = s.Venue.RecordExternalModLog(s.detachTx(ctx), domain.CircleModAuditRecord{
			CircleID:       cur.CircleID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         action,
			TargetType:     "post",
			TargetID:       cur.ArticleID,
			TargetUID:      cur.AuthorUID,
			Reason:         reason,
			Detail:         detail,
			Now:            ts,
		})
	}
	return toCircleBoardPost(out), true, nil
}

// SetCirclePostPinned pins or unpins a circle-mounted article and records a circle mod-log entry.
func (s *ArticleStore) SetCirclePostPinned(ctx context.Context, postID string, pinned bool, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error) {
	act := "unpin"
	if pinned {
		act = "pin"
	}
	return s.mutateCircleGovernanceFlag(ctx, postID, datastore.NewMutation().Set("circlePinned", pinned), act, actorAccountID, actorUID, reason, "", now)
}

// SetCirclePostEssence sets or clears essence status on a circle-mounted article and records a circle mod-log entry.
func (s *ArticleStore) SetCirclePostEssence(ctx context.Context, postID string, essence bool, category, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error) {
	act := "unessence"
	cat := ""
	if essence {
		act = "essence"
		cat = category
	}
	return s.mutateCircleGovernanceFlag(
		ctx,
		postID,
		datastore.NewMutation().Set("circleEssence", essence).Set("circleEssenceCategory", cat),
		act,
		actorAccountID,
		actorUID,
		reason,
		cat,
		now,
	)
}

// SetCirclePostLocked locks or unlocks replies on a circle-mounted article and records a circle mod-log entry.
func (s *ArticleStore) SetCirclePostLocked(ctx context.Context, postID string, locked bool, actorAccountID string, actorUID int64, reason string, now int64) (domain.CircleBoardPost, bool, error) {
	act := "unlock"
	if locked {
		act = "lock"
	}
	return s.mutateCircleGovernanceFlag(ctx, postID, datastore.NewMutation().Set("circleLocked", locked), act, actorAccountID, actorUID, reason, "", now)
}

// EjectCirclePostByModerator detaches a post from a circle WITHOUT destroying the author's underlying article!
func (s *ArticleStore) EjectCirclePostByModerator(ctx context.Context, postID, actorAccountID string, actorUID int64, reason string, now int64) (bool, error) {
	cur, err := s.GetArticle(ctx, postID)
	if errors.Is(err, api.ErrNotFound) || cur.CircleID == "" {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	wasPrivate := cur.Visibility == api.VisibilityCircleMembersOnly
	if !wasPrivate && s.Venue != nil {
		if va, vErr := s.Venue.InspectVenueAndValidateFlair(ctx, cur.CircleID, "", "", nil, now); vErr == nil && va.Found && va.JoinMode == "invite_private" {
			wasPrivate = true
		}
	}
	_, _, err = s.UnmountFromCircle(ctx, api.CircleUnmountInput{
		ArticleID:       cur.ArticleID,
		ActorAccountID:  actorAccountID,
		ActorUID:        actorUID,
		IsModerator:     true,
		WasPrivateVenue: wasPrivate,
		Reason:          reason,
		Now:             now,
	})
	if err != nil {
		return true, err
	}
	return true, nil
}

// ResolveCommentTarget unifies comments across targetType="article", "post", and "circle_post"
// onto canonical TargetType="article" + TargetID=art.ArticleID with blockId validation & OnCommentCommitted hooks.
func (s *ArticleStore) ResolveCommentTarget(ctx context.Context, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error) {
	art, err := s.GetArticle(ctx, ref)
	if errors.Is(err, api.ErrNotFound) {
		return content.ResolvedTarget{}, false, nil
	}
	if err != nil {
		return content.ResolvedTarget{}, false, err
	}
	ts := s.nowMillis(0)
	accessible := true
	denyingReason := ""
	isOwner := viewerAccountID != "" && (viewerAccountID == art.AuthorAccountID || slices.Contains(art.CollaboratorAccountIDs, viewerAccountID))

	if art.Status != api.StatusPublished {
		if !isOwner {
			accessible = false
			denyingReason = "not_published"
		}
	}
	if accessible && !isOwner && s.Blocking != nil && viewerAccountID != "" {
		blocked, byOther, _, bErr := s.Blocking.BlockRelations(ctx, viewerAccountID, art.AuthorAccountID, art.AuthorUID)
		if bErr != nil {
			return content.ResolvedTarget{}, false, bErr
		}
		if blocked || byOther {
			accessible = false
			denyingReason = "blocked"
		}
	}
	if accessible && art.CircleID != "" && s.Venue != nil {
		va, vErr := s.Venue.InspectVenueAndValidateFlair(ctx, art.CircleID, viewerAccountID, "", nil, ts)
		if vErr != nil {
			return content.ResolvedTarget{}, false, vErr
		}
		if va.Found {
			if va.Status != "active" && !isOwner {
				accessible = false
				denyingReason = "circle_not_active"
			} else if va.IsBanned {
				accessible = false
				denyingReason = "circle_banned"
			} else if va.IsMuted {
				accessible = false
				denyingReason = "circle_muted"
			} else if (va.JoinMode == "invite_private" || art.Visibility == api.VisibilityCircleMembersOnly) && !va.IsMember && !isOwner {
				accessible = false
				denyingReason = "private_circle"
			}
		}
	}
	if accessible && !isOwner {
		switch art.Visibility {
		case api.VisibilityPublic, api.VisibilityUnlisted:
		case api.VisibilityCircleMembersOnly:
			if art.CircleID == "" || s.Venue == nil {
				accessible = false
				denyingReason = "private_circle"
			}
		case api.VisibilityFollowersOnly:
			if viewerAccountID == "" || s.Following == nil {
				accessible = false
				denyingReason = "followers_only"
			} else {
				ok, fErr := s.Following.IsFollowing(ctx, viewerAccountID, art.AuthorAccountID)
				if fErr != nil {
					return content.ResolvedTarget{}, false, fErr
				}
				if !ok {
					accessible = false
					denyingReason = "followers_only"
				}
			}
		case api.VisibilityPassword:
			if s.UnlockVerifier == nil || !s.UnlockVerifier(unlockToken, art.ArticleID, art.PasswordHash, ts) {
				accessible = false
				denyingReason = "password_required"
			}
		case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
			if !art.IsTrialPreview {
				if viewerAccountID == "" || s.Entitlements == nil {
					accessible = false
					denyingReason = art.Visibility
				} else {
					dec, eErr := s.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
						ViewerAccountID:  viewerAccountID,
						CreatorAccountID: art.AuthorAccountID,
						WorkKind:         "article",
						WorkID:           art.ArticleID,
						RequiredGate:     art.Visibility,
						RequiredTierID:   art.RequiredTierID,
						IsTrialPreview:   art.IsTrialPreview,
					})
					if eErr != nil {
						return content.ResolvedTarget{}, false, eErr
					}
					if !dec.Allowed {
						accessible = false
						denyingReason = art.Visibility
					}
				}
			}
		default:
			accessible = false
			denyingReason = "private"
		}
	}

	policyMode := art.CommentPolicy.Mode
	if policyMode == "" {
		policyMode = api.CommentPolicyOpen
	}
	if art.CircleLocked {
		policyMode = api.CommentPolicyClosed
	}

	paraSet := make(map[string]struct{}, len(art.Paragraphs))
	blockSet := make(map[string]struct{}, len(art.ASTBlocks)+len(art.Paragraphs))
	for _, p := range art.Paragraphs {
		if p.Hash != "" {
			paraSet[p.Hash] = struct{}{}
		}
		if p.BlockID != "" {
			blockSet[p.BlockID] = struct{}{}
		}
	}
	for _, b := range art.ASTBlocks {
		if b.ID != "" {
			blockSet[b.ID] = struct{}{}
		}
	}

	return content.ResolvedTarget{
		TargetType:     "article",
		TargetID:       art.ArticleID,
		OwnerAccountID: art.AuthorAccountID,
		OwnerUID:       art.AuthorUID,
		Accessible:     accessible,
		DenyingReason:  denyingReason,
		Policy: content.CommentPolicy{
			Mode:          policyMode,
			MinFollowDays: art.CommentPolicy.MinFollowDays,
		},
		ParagraphExists: func(hash string) bool {
			_, ok := paraSet[strings.TrimSpace(hash)]
			return ok
		},
		BlockExists: func(blockID string) bool {
			_, ok := blockSet[strings.TrimSpace(blockID)]
			return ok
		},
		OnCommentCommitted: func(cbCtx context.Context, ev content.CommentCommitEvent) {
			_ = s.ApplyCommentCommit(cbCtx, ev, 1.5)
		},
	}, true, nil
}

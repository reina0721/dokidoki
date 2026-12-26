package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/shortcode"
)

// CreateWorkingDraft allocates a new draft article shell (CurrentRevision=0, ArticleNo=0)
// and an isolated working-draft record (DraftVersion=1), supporting empty/untitled drafts.
func (s *ArticleStore) CreateWorkingDraft(ctx context.Context, in api.CreateWorkingDraftInput) (api.Article, api.WorkingDraft, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, api.WorkingDraft{}, err
	}
	now := s.nowMillis(in.Now)
	articleID, err := s.newUUID(now)
	if err != nil {
		return api.Article{}, api.WorkingDraft{}, err
	}
	fmtVal := strings.ToLower(strings.TrimSpace(in.Format))
	if fmtVal != api.FormatAST {
		fmtVal = api.FormatMarkdown
	}
	vis := strings.TrimSpace(in.Visibility)
	if vis == "" {
		vis = api.VisibilityPublic
	}
	ar := strings.TrimSpace(in.AgeRating)
	if ar == "" {
		ar = "all"
	}
	cp := in.CommentPolicy
	if cp.Mode == "" {
		cp.Mode = api.CommentPolicyOpen
	}

	art := api.Article{
		ArticleID:           articleID,
		ArticleNo:           0,
		AuthorAccountID:     in.AuthorAccountID,
		AuthorUID:           in.AuthorUID,
		Title:               in.Title,
		Subtitle:            in.Subtitle,
		Summary:             in.Summary,
		Cover:               in.Cover,
		Format:              fmtVal,
		Markdown:            in.Markdown,
		ASTBlocks:           slices.Clone(in.ASTBlocks),
		EmbeddedRefs:        slices.Clone(in.EmbeddedRefs),
		Partition:           in.Partition,
		SubPartition:        in.SubPartition,
		Tags:                slices.Clone(in.Tags),
		TagIDs:              slices.Clone(in.TagIDs),
		CircleID:            in.CircleID,
		FlairID:             in.FlairID,
		TemplateValues:      maps.Clone(in.TemplateValues),
		CircleOnly:          in.CircleOnly,
		Visibility:          vis,
		PasswordHash:        in.PasswordHash,
		RequiredTierID:      in.RequiredTierID,
		IsTrialPreview:      in.IsTrialPreview,
		Status:              api.StatusDraft,
		AgeRating:           ar,
		CommentPolicy:       cp,
		CurrentRevision:     0,
		HasUnpublishedDraft: true,
		LastRepliedAt:       now,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	normalizeArticleSlices(&art)

	draft := api.WorkingDraft{
		ArticleID:       articleID,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		DraftVersion:    1,
		BaseRevision:    0,
		Title:           art.Title,
		Subtitle:        art.Subtitle,
		Summary:         art.Summary,
		Cover:           art.Cover,
		Format:          art.Format,
		Markdown:        art.Markdown,
		ASTBlocks:       slices.Clone(art.ASTBlocks),
		EmbeddedRefs:    slices.Clone(art.EmbeddedRefs),
		Partition:       art.Partition,
		SubPartition:    art.SubPartition,
		Tags:            slices.Clone(art.Tags),
		TagIDs:          slices.Clone(art.TagIDs),
		CircleID:        art.CircleID,
		FlairID:         art.FlairID,
		TemplateValues:  maps.Clone(art.TemplateValues),
		CircleOnly:      art.CircleOnly,
		Visibility:      art.Visibility,
		PasswordHash:    art.PasswordHash,
		RequiredTierID:  art.RequiredTierID,
		IsTrialPreview:  art.IsTrialPreview,
		AgeRating:       art.AgeRating,
		CommentPolicy:   art.CommentPolicy,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		if err := ds.Collection(articlesCollection).InsertOne(txCtx, toArticleDoc(art)); err != nil {
			return err
		}
		return ds.Collection(workingDraftsCollection).InsertOne(txCtx, toWorkingDraftDoc(draft))
	})
	if err != nil {
		return api.Article{}, api.WorkingDraft{}, err
	}
	return art, draft, nil
}

func seedWorkingDraftFromArticle(art api.Article, now int64) api.WorkingDraft {
	return api.WorkingDraft{
		ArticleID:                   art.ArticleID,
		AuthorAccountID:             art.AuthorAccountID,
		AuthorUID:                   art.AuthorUID,
		DraftVersion:                1,
		BaseRevision:                art.CurrentRevision,
		Title:                       art.Title,
		Subtitle:                    art.Subtitle,
		Summary:                     art.Summary,
		Cover:                       art.Cover,
		Format:                      art.Format,
		Markdown:                    art.Markdown,
		ASTBlocks:                   slices.Clone(art.ASTBlocks),
		EmbeddedRefs:                slices.Clone(art.EmbeddedRefs),
		Partition:                   art.Partition,
		SubPartition:                art.SubPartition,
		Tags:                        slices.Clone(art.Tags),
		TagIDs:                      slices.Clone(art.TagIDs),
		CircleID:                    art.CircleID,
		FlairID:                     art.FlairID,
		TemplateValues:              maps.Clone(art.TemplateValues),
		CircleOnly:                  art.CircleOnly,
		Visibility:                  art.Visibility,
		PasswordHash:                art.PasswordHash,
		RequiredTierID:              art.RequiredTierID,
		IsTrialPreview:              art.IsTrialPreview,
		ContainsCommercialPromotion: art.ContainsCommercialPromotion,
		DisclosureLabel:             art.DisclosureLabel,
		AgeRating:                   art.AgeRating,
		CommentPolicy:               art.CommentPolicy,
		CreatedAt:                   now,
		UpdatedAt:                   now,
	}
}

// GetWorkingDraft retrieves the author's isolated working draft, seeding one lazily from the article if absent.
func (s *ArticleStore) GetWorkingDraft(ctx context.Context, articleRef, actorAccountID string) (api.Article, api.WorkingDraft, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, api.WorkingDraft{}, err
	}
	art, err := s.GetArticle(ctx, articleRef)
	if err != nil {
		return api.Article{}, api.WorkingDraft{}, err
	}
	if art.AuthorAccountID != actorAccountID {
		return api.Article{}, api.WorkingDraft{}, api.ErrForbidden
	}
	var doc workingDraftDoc
	err = ds.Collection(workingDraftsCollection).FindOne(ctx, datastore.Eq("articleId", art.ArticleID), datastore.FindOneOptions{}, &doc)
	if err == nil {
		return art, fromWorkingDraftDoc(doc), nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return api.Article{}, api.WorkingDraft{}, err
	}
	return art, seedWorkingDraftFromArticle(art, art.UpdatedAt), nil
}

// SaveWorkingDraft atomically updates the isolated working draft with optimistic CAS on ExpectedDraftVersion.
// When the article is already published, live articles content and currentRevision remain untouched!
// On version mismatch, returns (WorkingDraft{}, latestServerDraft, api.ErrDraftVersionConflict).
func (s *ArticleStore) SaveWorkingDraft(ctx context.Context, in api.SaveWorkingDraftInput) (api.WorkingDraft, api.WorkingDraft, error) {
	ds, err := s.store()
	if err != nil {
		return api.WorkingDraft{}, api.WorkingDraft{}, err
	}
	filter, ok := articleRefFilter(in.ArticleID)
	if !ok {
		return api.WorkingDraft{}, api.WorkingDraft{}, api.ErrNotFound
	}
	now := s.nowMillis(in.Now)
	var (
		saved    api.WorkingDraft
		conflict api.WorkingDraft
	)

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		draftCol := ds.Collection(workingDraftsCollection)

		var artDoc articleDoc
		if err := artCol.FindOne(txCtx, filter, datastore.FindOneOptions{}, &artDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		art := fromArticleDoc(artDoc)
		if art.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		normalizeArticleSlices(&art)

		var curDraft api.WorkingDraft
		var existingDoc workingDraftDoc
		findErr := draftCol.FindOne(txCtx, datastore.Eq("articleId", art.ArticleID), datastore.FindOneOptions{}, &existingDoc)
		switch {
		case findErr == nil:
			curDraft = fromWorkingDraftDoc(existingDoc)
		case errors.Is(findErr, datastore.ErrNotFound):
			curDraft = seedWorkingDraftFromArticle(art, now)
			curDraft.DraftVersion = 1
		default:
			return findErr
		}

		if in.ExpectedDraftVersion > 0 && in.ExpectedDraftVersion != curDraft.DraftVersion {
			conflict = curDraft
			return api.ErrDraftVersionConflict
		}

		next := curDraft
		if findErr == nil {
			next.DraftVersion = curDraft.DraftVersion + 1
		} else if in.ExpectedDraftVersion == 1 {
			next.DraftVersion = 2
		}
		next.BaseRevision = art.CurrentRevision
		next.UpdatedAt = now

		if in.Title != nil {
			next.Title = *in.Title
		}
		if in.Subtitle != nil {
			next.Subtitle = *in.Subtitle
		}
		if in.Summary != nil {
			next.Summary = *in.Summary
		}
		if in.Cover != nil {
			next.Cover = *in.Cover
		}
		if in.Format != nil {
			next.Format = *in.Format
		}
		if in.Markdown != nil {
			next.Markdown = *in.Markdown
		}
		if in.ASTBlocksSet {
			next.ASTBlocks = slices.Clone(in.ASTBlocks)
		}
		if in.EmbeddedRefsSet {
			next.EmbeddedRefs = slices.Clone(in.EmbeddedRefs)
		}
		if in.Partition != nil {
			next.Partition = *in.Partition
		}
		if in.SubPartition != nil {
			next.SubPartition = *in.SubPartition
		}
		if in.TagsSet {
			next.Tags = slices.Clone(in.Tags)
		}
		if in.TagIDsSet {
			next.TagIDs = slices.Clone(in.TagIDs)
		}
		if in.CircleID != nil {
			next.CircleID = *in.CircleID
		}
		if in.FlairID != nil {
			next.FlairID = *in.FlairID
		}
		if in.TemplateValuesSet {
			next.TemplateValues = maps.Clone(in.TemplateValues)
		}
		if in.CircleOnly != nil {
			next.CircleOnly = *in.CircleOnly
		}
		if in.Visibility != nil {
			next.Visibility = *in.Visibility
		}
		if in.PasswordHash != nil {
			next.PasswordHash = *in.PasswordHash
		}
		if in.RequiredTierID != nil {
			next.RequiredTierID = *in.RequiredTierID
		}
		if in.IsTrialPreview != nil {
			next.IsTrialPreview = *in.IsTrialPreview
		}
		if in.ContainsCommercialPromotion != nil {
			next.ContainsCommercialPromotion = *in.ContainsCommercialPromotion
		}
		if in.DisclosureLabel != nil {
			next.DisclosureLabel = *in.DisclosureLabel
		}
		if in.AgeRating != nil {
			next.AgeRating = *in.AgeRating
		}
		if in.CommentPolicy != nil {
			next.CommentPolicy = *in.CommentPolicy
		}
		if in.ChangeSummary != nil {
			next.ChangeSummary = *in.ChangeSummary
		}

		if _, err := draftCol.ReplaceOne(txCtx, datastore.Eq("articleId", art.ArticleID), toWorkingDraftDoc(next), true); err != nil {
			return err
		}

		// For unpublished drafts (status=="draft"), mirror lightweight list metadata (title/summary/cover/updatedAt)
		// so Studio draft lists show the latest title, while NEVER mutating live published articles!
		artMut := datastore.NewMutation().Set("hasUnpublishedDraft", true)
		if art.Status == api.StatusDraft {
			artMut = artMut.
				Set("title", next.Title).
				Set("subtitle", next.Subtitle).
				Set("summary", next.Summary).
				Set("cover", next.Cover).
				Set("format", next.Format).
				Set("circleId", next.CircleID).
				Set("flairId", next.FlairID).
				Set("visibility", next.Visibility).
				Set("updatedAt", now)
		}
		if _, err := artCol.UpdateOne(txCtx, datastore.Eq("articleId", art.ArticleID), artMut, false); err != nil {
			return err
		}

		saved = next
		return nil
	})
	if errors.Is(err, api.ErrDraftVersionConflict) {
		return api.WorkingDraft{}, conflict, api.ErrDraftVersionConflict
	}
	if err != nil {
		return api.WorkingDraft{}, api.WorkingDraft{}, err
	}
	return saved, api.WorkingDraft{}, nil
}

// DiscardWorkingDraft deletes an unpublished working-draft copy for an article without touching live content.
func (s *ArticleStore) DiscardWorkingDraft(ctx context.Context, articleRef, actorAccountID string, now int64) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	filter, ok := articleRefFilter(articleRef)
	if !ok {
		return api.Article{}, api.ErrNotFound
	}
	ts := s.nowMillis(now)
	var out api.Article
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := artCol.FindOne(txCtx, filter, datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		_, _ = ds.Collection(workingDraftsCollection).DeleteOne(txCtx, datastore.Eq("articleId", cur.ArticleID))
		var outDoc articleDoc
		if err := artCol.FindOneAndUpdate(
			txCtx,
			datastore.Eq("articleId", cur.ArticleID),
			datastore.NewMutation().Set("hasUnpublishedDraft", false).Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			return err
		}
		out = fromArticleDoc(outDoc)
		normalizeArticleSlices(&out)
		return nil
	})
	return out, err
}

// BindAttachment attaches a verified controlled non-image document/archive asset to an article.
func (s *ArticleStore) BindAttachment(ctx context.Context, in api.BindAttachmentInput) (api.Attachment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Attachment{}, err
	}
	now := s.nowMillis(in.Now)
	attachmentID, err := s.newUUID(now)
	if err != nil {
		return api.Attachment{}, err
	}
	maxPerArticle := in.MaxPerArticle
	if maxPerArticle <= 0 {
		maxPerArticle = 16
	}
	att := api.Attachment{
		AttachmentID:      attachmentID,
		ArticleID:         in.ArticleID,
		UploaderAccountID: in.UploaderAccountID,
		AssetKey:          in.AssetKey,
		Filename:          in.Filename,
		MIMEType:          in.MIMEType,
		SizeBytes:         in.SizeBytes,
		SHA256:            in.SHA256,
		Description:       in.Description,
		SortOrder:         in.SortOrder,
		DownloadCount:     0,
		CreatedAt:         now,
	}

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := artCol.FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.UploaderAccountID {
			return api.ErrForbidden
		}
		cnt, err := ds.Collection(attachmentsCollection).Count(txCtx, datastore.Eq("articleId", in.ArticleID))
		if err != nil {
			return err
		}
		if int(cnt) >= maxPerArticle {
			return api.ErrAttachmentLimitReached
		}
		if err := ds.Collection(attachmentsCollection).InsertOne(txCtx, toAttachmentDoc(att)); err != nil {
			return err
		}
		_, err = artCol.UpdateOne(
			txCtx,
			datastore.Eq("articleId", in.ArticleID),
			datastore.NewMutation().Set("attachmentCount", int(cnt)+1).Set("updatedAt", now),
			false,
		)
		return err
	})
	if err != nil {
		return api.Attachment{}, err
	}

	if s.References != nil && att.AssetKey != "" {
		detached := ds.DetachTx(ctx)
		if rErr := s.References.Attach(detached, in.UploaderAccountID, api.PurposeArticleAttachment, "article/"+in.ArticleID, "attachment/"+attachmentID, att.AssetKey); rErr != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				_, _ = ds.Collection(attachmentsCollection).DeleteOne(txCtx, datastore.Eq("attachmentId", attachmentID))
				cnt, _ := ds.Collection(attachmentsCollection).Count(txCtx, datastore.Eq("articleId", in.ArticleID))
				_, _ = ds.Collection(articlesCollection).UpdateOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.NewMutation().Set("attachmentCount", int(cnt)), false)
				return nil
			})
			return api.Attachment{}, mapAssetRefError(rErr)
		}
	}
	return att, nil
}

// ListAttachments lists bound attachments for articleID ordered by sortOrder ASC, createdAt ASC.
func (s *ArticleStore) ListAttachments(ctx context.Context, articleID string) ([]api.Attachment, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []attachmentDoc
	if err := ds.Collection(attachmentsCollection).Find(
		ctx,
		datastore.Eq("articleId", articleID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("sortOrder"), datastore.Asc("createdAt")}},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.Attachment, len(docs))
	for i, d := range docs {
		out[i] = fromAttachmentDoc(d)
	}
	return out, nil
}

// GetAttachment fetches one attachment scoped to articleID.
func (s *ArticleStore) GetAttachment(ctx context.Context, articleID, attachmentID string) (api.Attachment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Attachment{}, err
	}
	var doc attachmentDoc
	if err := ds.Collection(attachmentsCollection).FindOne(
		ctx,
		datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("attachmentId", attachmentID)),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Attachment{}, api.ErrAttachmentNotFound
		}
		return api.Attachment{}, err
	}
	return fromAttachmentDoc(doc), nil
}

// DeleteAttachment removes an attachment from an owned article and detaches its asset reference.
func (s *ArticleStore) DeleteAttachment(ctx context.Context, articleID, attachmentID, actorAccountID string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	var prev attachmentDoc
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := artCol.FindOne(txCtx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		attCol := ds.Collection(attachmentsCollection)
		if err := attCol.FindOne(txCtx, datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("attachmentId", attachmentID)), datastore.FindOneOptions{}, &prev); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAttachmentNotFound
			}
			return err
		}
		if _, err := attCol.DeleteOne(txCtx, datastore.Eq("attachmentId", attachmentID)); err != nil {
			return err
		}
		cnt, err := attCol.Count(txCtx, datastore.Eq("articleId", articleID))
		if err != nil {
			return err
		}
		_, err = artCol.UpdateOne(txCtx, datastore.Eq("articleId", articleID), datastore.NewMutation().Set("attachmentCount", int(cnt)).Set("updatedAt", ts), false)
		return err
	})
	if err != nil {
		return err
	}
	if s.References != nil && prev.AssetKey != "" {
		_ = s.References.Detach(s.detachTx(ctx), prev.UploaderAccountID, api.PurposeArticleAttachment, "article/"+articleID, "attachment/"+attachmentID)
	}
	return nil
}

// IncrementAttachmentDownload atomically increments downloadCount on a gate-verified download.
func (s *ArticleStore) IncrementAttachmentDownload(ctx context.Context, articleID, attachmentID string) (api.Attachment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Attachment{}, err
	}
	var outDoc attachmentDoc
	if err := ds.Collection(attachmentsCollection).FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("attachmentId", attachmentID)),
		datastore.NewMutation().Inc("downloadCount", int64(1)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&outDoc,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Attachment{}, api.ErrAttachmentNotFound
		}
		return api.Attachment{}, err
	}
	return fromAttachmentDoc(outDoc), nil
}

// ListCollaborators lists co-authors for articleID (only accepted for public viewers; all non-revoked for author).
func (s *ArticleStore) ListCollaborators(ctx context.Context, articleID string, includePending bool) ([]api.Collaborator, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	filter := datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("status", api.CollabStatusAccepted))
	if includePending {
		filter = datastore.And(
			datastore.Eq("articleId", articleID),
			datastore.In("status", []string{api.CollabStatusPending, api.CollabStatusAccepted, api.CollabStatusDeclined}),
		)
	}
	var docs []collaboratorDoc
	if err := ds.Collection(collaboratorsCollection).Find(
		ctx,
		filter,
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("sortOrder"), datastore.Asc("createdAt")}},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.Collaborator, len(docs))
	for i, d := range docs {
		out[i] = fromCollaboratorDoc(d)
	}
	return out, nil
}

// InviteCollaborator invites a user to co-author an article (pending handshake).
func (s *ArticleStore) InviteCollaborator(ctx context.Context, in api.InviteCollaboratorInput) (api.Collaborator, error) {
	ds, err := s.store()
	if err != nil {
		return api.Collaborator{}, err
	}
	now := s.nowMillis(in.Now)
	var (
		out      api.Collaborator
		artTitle string
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var cur articleDoc
		if err := ds.Collection(articlesCollection).FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		if in.TargetAccount == cur.AuthorAccountID {
			return api.ErrCollaboratorConflict
		}
		artTitle = cur.Title
		rec := api.Collaborator{
			ArticleID: in.ArticleID,
			AccountID: in.TargetAccount,
			UID:       in.TargetUID,
			RoleLabel: in.RoleLabel,
			SortOrder: in.SortOrder,
			Status:    api.CollabStatusPending,
			InvitedBy: in.ActorAccountID,
			CreatedAt: now,
		}
		if _, err := ds.Collection(collaboratorsCollection).ReplaceOne(
			txCtx,
			datastore.And(datastore.Eq("articleId", in.ArticleID), datastore.Eq("accountId", in.TargetAccount)),
			toCollaboratorDoc(rec),
			true,
		); err != nil {
			return err
		}
		out = rec
		return nil
	})
	if err == nil && s.Notifications != nil {
		_ = s.Notifications.Notify(s.detachTx(ctx), domain.NoticeEvent{
			RecipientAccountID: in.TargetAccount,
			Category:           "mention",
			EventType:          "mention",
			ActorAccountID:     in.ActorAccountID,
			TargetKind:         "article",
			TargetID:           in.ArticleID,
			Title:              artTitle,
			Summary:            in.RoleLabel,
			LinkPath:           "/studio/articles",
			Priority:           "normal",
		})
	}
	return out, err
}

func rebuildAcceptedCollaboratorLists(txCtx context.Context, ds datastore.Store, articleID string, now int64) ([]string, []int64, error) {
	var accepted []collaboratorDoc
	if err := ds.Collection(collaboratorsCollection).Find(
		txCtx,
		datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("status", api.CollabStatusAccepted)),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("sortOrder"), datastore.Asc("createdAt")}},
		&accepted,
	); err != nil {
		return nil, nil, err
	}
	accIDs := make([]string, 0, len(accepted))
	uids := make([]int64, 0, len(accepted))
	for _, c := range accepted {
		if !slices.Contains(accIDs, c.AccountID) {
			accIDs = append(accIDs, c.AccountID)
			uids = append(uids, c.UID)
		}
	}
	_, err := ds.Collection(articlesCollection).UpdateOne(
		txCtx,
		datastore.Eq("articleId", articleID),
		datastore.NewMutation().
			Set("collaboratorAccountIds", accIDs).
			Set("collaboratorUids", uids).
			Set("updatedAt", now),
		false,
	)
	return accIDs, uids, err
}

// RemoveCollaborator revokes a co-author (callable by primary author or by the collaborator leaving voluntarily).
func (s *ArticleStore) RemoveCollaborator(ctx context.Context, articleID, actorAccountID string, targetUID int64, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		var cur articleDoc
		if err := ds.Collection(articlesCollection).FindOne(txCtx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		col := ds.Collection(collaboratorsCollection)
		var target collaboratorDoc
		if err := col.FindOne(txCtx, datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("uid", targetUID)), datastore.FindOneOptions{}, &target); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrCollaboratorNotFound
			}
			return err
		}
		if actorAccountID != cur.AuthorAccountID && actorAccountID != target.AccountID {
			return api.ErrForbidden
		}
		if _, err := col.UpdateOne(
			txCtx,
			datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("accountId", target.AccountID)),
			datastore.NewMutation().Set("status", api.CollabStatusRevoked).Set("respondedAt", ts),
			false,
		); err != nil {
			return err
		}
		_, _, err := rebuildAcceptedCollaboratorLists(txCtx, ds, articleID, ts)
		return err
	})
}

// ListMyCollaborations lists co-author invitations and memberships targeting accountID.
func (s *ArticleStore) ListMyCollaborations(ctx context.Context, accountID, status string, page, pageSize int) ([]api.Collaborator, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("accountId", accountID)}
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(collaboratorsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Collaborator{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	var docs []collaboratorDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Collaborator, len(docs))
	for i, d := range docs {
		out[i] = fromCollaboratorDoc(d)
	}
	return out, total, nil
}

// RespondCollaboration accepts or declines a pending co-author invitation and syncs article collaborator projections.
func (s *ArticleStore) RespondCollaboration(ctx context.Context, articleID, accountID string, accept bool, now int64) (api.Collaborator, api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Collaborator{}, api.Article{}, err
	}
	ts := s.nowMillis(now)
	nextStatus := api.CollabStatusDeclined
	if accept {
		nextStatus = api.CollabStatusAccepted
	}
	var (
		outCollab api.Collaborator
		outArt    api.Article
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(collaboratorsCollection)
		var cur collaboratorDoc
		if err := col.FindOne(txCtx, datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("accountId", accountID)), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrCollaboratorNotFound
			}
			return err
		}
		if cur.Status != api.CollabStatusPending {
			return api.ErrCollaboratorConflict
		}
		var updatedCollab collaboratorDoc
		if err := col.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("articleId", articleID), datastore.Eq("accountId", accountID)),
			datastore.NewMutation().Set("status", nextStatus).Set("respondedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedCollab,
		); err != nil {
			return err
		}
		outCollab = fromCollaboratorDoc(updatedCollab)
		if _, _, err := rebuildAcceptedCollaboratorLists(txCtx, ds, articleID, ts); err != nil {
			return err
		}
		var artDoc articleDoc
		if err := ds.Collection(articlesCollection).FindOne(txCtx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &artDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		outArt = fromArticleDoc(artDoc)
		normalizeArticleSlices(&outArt)
		return nil
	})
	return outCollab, outArt, err
}

// MountToCircle attaches an owned article to a single circle (clamping invite_private circles to circle_members_only).
func (s *ArticleStore) MountToCircle(ctx context.Context, in api.CircleMountInput) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	now := s.nowMillis(in.Now)
	var (
		oldCircle string
		wasPub    bool
		out       api.Article
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := col.FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		oldCircle = cur.CircleID
		wasPub = cur.Status == api.StatusPublished

		vis := cur.Visibility
		if in.PrivateCircle {
			vis = api.VisibilityCircleMembersOnly
		} else if vis == api.VisibilityCircleMembersOnly {
			vis = api.VisibilityPublic
		}
		mut := datastore.NewMutation().
			Set("circleId", in.CircleID).
			Set("flairId", in.FlairID).
			Set("templateValues", maps.Clone(in.TemplateValues)).
			Set("circleOnly", in.CircleOnly).
			Set("visibility", vis).
			Set("updatedAt", now)
		if oldCircle != in.CircleID {
			mut = mut.
				Set("circlePinned", false).
				Set("circleEssence", false).
				Set("circleEssenceCategory", "").
				Set("circleLocked", false)
		}
		var outDoc articleDoc
		if err := col.FindOneAndUpdate(txCtx, datastore.Eq("articleId", in.ArticleID), mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &outDoc); err != nil {
			return err
		}
		out = fromArticleDoc(outDoc)
		normalizeArticleSlices(&out)
		return nil
	})
	if err != nil {
		return api.Article{}, err
	}

	detached := ds.DetachTx(ctx)
	if wasPub && oldCircle != in.CircleID && s.Venue != nil {
		if oldCircle != "" {
			_ = s.Venue.IncrementPostCount(detached, oldCircle, -1, now)
		}
		if in.CircleID != "" {
			_ = s.Venue.IncrementPostCount(detached, in.CircleID, 1, now)
		}
	}
	s.syncExternalProjections(detached, out, false)
	return out, nil
}

// UnmountFromCircle detaches an article's circleId non-destructively (by the author OR by a circle moderator+).
// Private-circle posts (visibility==circle_members_only) atomically revert to private so secret content never leaks!
func (s *ArticleStore) UnmountFromCircle(ctx context.Context, in api.CircleUnmountInput) (api.Article, string, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, "", err
	}
	now := s.nowMillis(in.Now)
	var (
		detachedCircle string
		wasPub         bool
		out            api.Article
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := col.FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.CircleID == "" {
			return api.ErrCircleNotMounted
		}
		if !in.IsModerator && cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		detachedCircle = cur.CircleID
		wasPub = cur.Status == api.StatusPublished

		nextVis := cur.Visibility
		if cur.Visibility == api.VisibilityCircleMembersOnly || in.WasPrivateVenue {
			nextVis = api.VisibilityPrivate
		}

		var outDoc articleDoc
		if err := col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("articleId", in.ArticleID),
			datastore.NewMutation().
				Set("circleId", "").
				Set("flairId", "").
				Set("templateValues", map[string]string{}).
				Set("circleOnly", false).
				Set("circlePinned", false).
				Set("circleEssence", false).
				Set("circleEssenceCategory", "").
				Set("circleLocked", false).
				Set("visibility", nextVis).
				Set("updatedAt", now),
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
		return api.Article{}, "", err
	}

	detached := ds.DetachTx(ctx)
	if s.Venue != nil && detachedCircle != "" {
		if wasPub {
			_ = s.Venue.IncrementPostCount(detached, detachedCircle, -1, now)
		}
		if in.IsModerator && in.ActorAccountID != out.AuthorAccountID {
			_ = s.Venue.RecordExternalModLog(detached, domain.CircleModAuditRecord{
				CircleID:       detachedCircle,
				ActorAccountID: in.ActorAccountID,
				ActorUID:       in.ActorUID,
				Action:         "remove_post",
				TargetType:     "post",
				TargetID:       out.ArticleID,
				TargetUID:      out.AuthorUID,
				Reason:         in.Reason,
				Detail:         out.Title,
				Now:            now,
			})
		}
	}
	if in.IsModerator && in.ActorAccountID != out.AuthorAccountID && s.Notifications != nil {
		linkRef := out.ShortCode
		if linkRef == "" {
			linkRef = out.ArticleID
		}
		_ = s.Notifications.Notify(detached, domain.NoticeEvent{
			RecipientAccountID: out.AuthorAccountID,
			Category:           "system",
			EventType:          "system_notice",
			ActorAccountID:     in.ActorAccountID,
			ActorUID:           in.ActorUID,
			TargetKind:         "article",
			TargetID:           out.ArticleID,
			Title:              out.Title,
			Summary:            in.Reason,
			LinkPath:           "/articles/" + linkRef,
			Priority:           "normal",
		})
	}
	s.syncExternalProjections(detached, out, false)
	return out, detachedCircle, nil
}

// ApplyCommentCommit updates article replyCount/lastRepliedAt/hotScore on main-floor comments
// (skipping bump when Sage==true) and updates annotationCount independently on margin annotations.
func (s *ArticleStore) ApplyCommentCommit(ctx context.Context, ev content.CommentCommitEvent, hotGravity float64) error {
	if ev.Delta == 0 || strings.TrimSpace(ev.TargetID) == "" {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(ev.CommittedAt)
	isAnnotation := strings.TrimSpace(ev.BlockID) != "" || strings.TrimSpace(ev.ParagraphHash) != ""

	return ds.WithinTx(s.detachTx(ctx), func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := col.FindOne(txCtx, datastore.Eq("articleId", ev.TargetID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return nil
			}
			return err
		}
		mut := datastore.NewMutation()
		if isAnnotation {
			nextAnn := max(int64(0), cur.AnnotationCount+ev.Delta)
			mut = mut.Set("annotationCount", nextAnn)
		} else {
			nextReplies := max(int64(0), cur.ReplyCount+ev.Delta)
			mut = mut.Set("replyCount", nextReplies)
			if ev.Delta > 0 && !ev.Sage {
				pubAt := cur.PublishedAt
				if pubAt == 0 {
					pubAt = cur.CreatedAt
				}
				hot := computeArticleHotScore(nextReplies, cur.LikeCount, cur.ViewCount, pubAt, hotGravity)
				if ts > cur.LastRepliedAt {
					mut = mut.Set("lastRepliedAt", ts)
				}
				mut = mut.Set("hotScore", hot)
			}
		}
		_, err := col.UpdateOne(txCtx, datastore.Eq("articleId", cur.ArticleID), mut, false)
		return err
	})
}

// FlushViewDeltas coalesces buffered view increments into datastore outside request latency paths.
func (s *ArticleStore) FlushViewDeltas(ctx context.Context, deltas map[string]int64) error {
	if len(deltas) == 0 {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	col := ds.Collection(articlesCollection)
	for articleID, delta := range deltas {
		if articleID == "" || delta <= 0 {
			continue
		}
		if _, uErr := col.UpdateOne(ctx, datastore.Eq("articleId", articleID), datastore.NewMutation().Inc("viewCount", delta), false); uErr != nil {
			return uErr
		}
	}
	return nil
}

// RollbackViews subtracts fraudulent view spikes for risk.rollback-hooks@1, clamping at zero.
func (s *ArticleStore) RollbackViews(ctx context.Context, articleRef string, delta int64) error {
	if delta <= 0 {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	filter, ok := articleRefFilter(articleRef)
	if !ok {
		return nil
	}
	return ds.WithinTx(s.detachTx(ctx), func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := col.FindOne(txCtx, filter, datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return nil
			}
			return err
		}
		next := max(int64(0), cur.ViewCount-delta)
		_, err := col.UpdateOne(txCtx, datastore.Eq("articleId", cur.ArticleID), datastore.NewMutation().Set("viewCount", next), false)
		return err
	})
}

// SearchLocalArticles provides federated local search fallback for search.sources@1 (Kind "article").
func (s *ArticleStore) SearchLocalArticles(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.Eq("circleOnly", false),
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("summary", kw, true),
			datastore.Contains("tags", kw, true),
		))
	}
	if q.Partition != "" {
		clauses = append(clauses, datastore.Eq("partition", q.Partition))
	}
	if q.PublishedFrom != nil && *q.PublishedFrom > 0 {
		clauses = append(clauses, datastore.Gte("publishedAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil && *q.PublishedTo > 0 {
		clauses = append(clauses, datastore.Lte("publishedAt", *q.PublishedTo))
	}
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	sortSpec := []datastore.SortField{datastore.Desc("publishedAt"), datastore.Desc("articleId")}
	switch q.SortBy {
	case "views":
		sortSpec = []datastore.SortField{datastore.Desc("viewCount"), datastore.Desc("publishedAt")}
	case "favorites":
		sortSpec = []datastore.SortField{datastore.Desc("favoriteCount"), datastore.Desc("publishedAt")}
	}
	var docs []articleDoc
	if err := ds.Collection(articlesCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{Sort: sortSpec, Limit: int64(limit)},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]content.SearchItem, 0, len(docs))
	for _, d := range docs {
		snippet := d.Summary
		if snippet == "" && len(d.Paragraphs) > 0 {
			snippet = d.Paragraphs[0].Preview
		}
		pubAt := d.PublishedAt
		if pubAt == 0 {
			pubAt = d.CreatedAt
		}
		out = append(out, content.SearchItem{
			Kind:            "article",
			ID:              d.ArticleID,
			ShortCode:       shortcode.MustEncode(d.ArticleNo),
			Title:           d.Title,
			Snippet:         snippet,
			CoverURL:        d.Cover,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
			Partition:       d.Partition,
			Tags:            slices.Clone(d.Tags),
			Views:           d.ViewCount,
			FavoriteCount:   d.FavoriteCount,
			PublishedAt:     pubAt,
			Score:           d.HotScore,
		})
	}
	return out, nil
}

// ModerationSnapshot captures an immutable point-in-time snapshot of a reported article for moderation.targets@1.
func (s *ArticleStore) ModerationSnapshot(ctx context.Context, articleRef string) (content.ModerationSnapshot, bool, error) {
	art, err := s.GetAdminArticle(ctx, articleRef)
	if errors.Is(err, api.ErrNotFound) {
		return content.ModerationSnapshot{}, false, nil
	}
	if err != nil {
		return content.ModerationSnapshot{}, false, err
	}
	var mediaKeys []string
	if art.Cover != "" {
		mediaKeys = append(mediaKeys, art.Cover)
	}
	mediaKeys = append(mediaKeys, art.ImageKeys...)
	return content.ModerationSnapshot{
		TargetType:      "article",
		TargetID:        art.ArticleID,
		AuthorAccountID: art.AuthorAccountID,
		AuthorUID:       art.AuthorUID,
		Title:           art.Title,
		Body:            art.Markdown,
		MediaKeys:       mediaKeys,
		Status:          art.Status,
		CreatedAt:       art.CreatedAt,
	}, true, nil
}

// ModerationRemove archives an article on moderation removal for moderation.targets@1.
func (s *ArticleStore) ModerationRemove(ctx context.Context, articleRef, moderatorID, _ string) error {
	return s.DeleteArticle(ctx, articleRef, moderatorID, true, 0)
}

// ModerationRestore restores a previously removed article from removed-articles on successful appeal for moderation.targets@1.
func (s *ArticleStore) ModerationRestore(ctx context.Context, articleRef, _, _ string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	filter, ok := articleRefFilter(articleRef)
	if !ok {
		return api.ErrNotFound
	}
	ts := s.nowMillis(0)
	var restored api.Article
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var archived removedArticleDoc
		if err := ds.Collection(removedArticlesCollection).FindOne(txCtx, filter, datastore.FindOneOptions{}, &archived); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		doc := archived.Article
		doc.UpdatedAt = ts
		if _, err := ds.Collection(articlesCollection).ReplaceOne(txCtx, datastore.Eq("articleId", doc.ArticleID), doc, true); err != nil {
			return err
		}
		if _, err := ds.Collection(removedArticlesCollection).DeleteOne(txCtx, datastore.Eq("articleId", doc.ArticleID)); err != nil {
			return err
		}
		restored = fromArticleDoc(doc)
		normalizeArticleSlices(&restored)
		return nil
	})
	if err != nil {
		return err
	}
	detached := ds.DetachTx(ctx)
	if s.References != nil {
		_ = s.References.Mark(detached, "article/"+restored.ArticleID, "approved")
	}
	if restored.CircleID != "" && restored.Status == api.StatusPublished && s.Venue != nil {
		_ = s.Venue.IncrementPostCount(detached, restored.CircleID, 1, ts)
	}
	s.syncExternalProjections(detached, restored, false)
	return nil
}

// ListAnthologySubscriberIDs resolves all subscriber accountIDs across anthologies containing articleID.
func (s *ArticleStore) ListAnthologySubscriberIDs(ctx context.Context, articleID string) ([]string, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var anthRows []struct {
		AnthologyID string `store:"anthologyId"`
	}
	if err := ds.Collection(anthologiesCollection).Find(
		ctx,
		datastore.Eq("items.articleId", articleID),
		datastore.FindOptions{Projection: []string{"anthologyId"}},
		&anthRows,
	); err != nil || len(anthRows) == 0 {
		return nil, err
	}
	anthIDs := make([]string, 0, len(anthRows))
	for _, r := range anthRows {
		if r.AnthologyID != "" {
			anthIDs = append(anthIDs, r.AnthologyID)
		}
	}
	if len(anthIDs) == 0 {
		return nil, nil
	}
	var subs []anthologySubscriptionDoc
	if err := ds.Collection(anthologySubscriptionsCollection).Find(
		ctx,
		datastore.In("anthologyId", anthIDs),
		datastore.FindOptions{},
		&subs,
	); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(subs))
	out := make([]string, 0, len(subs))
	for _, sub := range subs {
		if sub.AccountID != "" {
			if _, dup := seen[sub.AccountID]; !dup {
				seen[sub.AccountID] = struct{}{}
				out = append(out, sub.AccountID)
			}
		}
	}
	return out, nil
}

// FetchSyndication builds RSS 2.0 / Atom 1.0 / JSON Feed items for syndication.sources@1 ("user", "anthology", "circle").
func (s *ArticleStore) FetchSyndication(ctx context.Context, scope, ref string, limit int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error) {
	ds, err := s.store()
	if err != nil {
		return content.SyndicationFeedMeta{}, nil, false, err
	}
	cleanRef := strings.TrimSpace(ref)
	if cleanRef == "" {
		return content.SyndicationFeedMeta{}, nil, false, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	toItem := func(d articleDoc) content.SyndicationItem {
		code := shortcode.MustEncode(d.ArticleNo)
		linkID := code
		if linkID == "" {
			linkID = d.ArticleID
		}
		created := d.PublishedAt
		if created == 0 {
			created = d.CreatedAt
		}
		return content.SyndicationItem{
			ID:          d.ArticleID,
			Title:       d.Title,
			Summary:     d.Summary,
			ContentHTML: d.SanitizedHTML,
			LinkPath:    "/articles/" + linkID,
			CreatedAt:   created,
			UpdatedAt:   d.UpdatedAt,
		}
	}

	switch scope {
	case "user":
		uid, pErr := strconv.ParseInt(cleanRef, 10, 64)
		var authorFilter datastore.Filter
		if pErr == nil && uid > 0 {
			authorFilter = datastore.Eq("authorUid", uid)
		} else {
			authorFilter = datastore.Eq("authorAccountId", cleanRef)
		}
		var docs []articleDoc
		if err := ds.Collection(articlesCollection).Find(
			ctx,
			datastore.And(
				authorFilter,
				datastore.Eq("status", api.StatusPublished),
				datastore.Eq("visibility", api.VisibilityPublic),
				datastore.Eq("circleOnly", false),
			),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("publishedAt"), datastore.Desc("articleId")},
				Limit: int64(limit),
			},
			&docs,
		); err != nil {
			return content.SyndicationFeedMeta{}, nil, false, err
		}
		items := make([]content.SyndicationItem, 0, len(docs))
		for _, d := range docs {
			items = append(items, toItem(d))
		}
		return content.SyndicationFeedMeta{
			Title:    cleanRef,
			LinkPath: "/space/" + cleanRef,
		}, items, true, nil

	case "anthology":
		anth, aErr := s.GetAnthology(ctx, cleanRef)
		if errors.Is(aErr, api.ErrAnthologyNotFound) {
			return content.SyndicationFeedMeta{}, nil, false, nil
		}
		if aErr != nil {
			return content.SyndicationFeedMeta{}, nil, false, aErr
		}
		ids := make([]string, 0, len(anth.Items))
		for _, it := range anth.Items {
			if it.ArticleID != "" {
				ids = append(ids, it.ArticleID)
			}
		}
		var items []content.SyndicationItem
		if len(ids) > 0 {
			var docs []articleDoc
			if err := ds.Collection(articlesCollection).Find(
				ctx,
				datastore.And(
					datastore.In("articleId", ids),
					datastore.Eq("status", api.StatusPublished),
					datastore.Eq("visibility", api.VisibilityPublic),
				),
				datastore.FindOptions{},
				&docs,
			); err != nil {
				return content.SyndicationFeedMeta{}, nil, false, err
			}
			byID := make(map[string]articleDoc, len(docs))
			for _, d := range docs {
				byID[d.ArticleID] = d
			}
			for _, id := range ids {
				if d, ok := byID[id]; ok {
					items = append(items, toItem(d))
					if len(items) >= limit {
						break
					}
				}
			}
		}
		return content.SyndicationFeedMeta{
			Title:       anth.Title,
			Description: anth.Description,
			LinkPath:    "/anthologies/" + anth.AnthologyID,
		}, items, true, nil

	case "circle":
		circleID := cleanRef
		circleTitle := cleanRef
		if s.Venue != nil {
			va, vErr := s.Venue.InspectVenueAndValidateFlair(ctx, cleanRef, "", "", nil, 0)
			if vErr != nil {
				return content.SyndicationFeedMeta{}, nil, false, vErr
			}
			if !va.Found || va.Status != "active" || va.JoinMode == "invite_private" {
				return content.SyndicationFeedMeta{}, nil, false, nil
			}
			circleID = va.CircleID
			if va.Name != "" {
				circleTitle = va.Name
			}
		}
		var docs []articleDoc
		if err := ds.Collection(articlesCollection).Find(
			ctx,
			datastore.And(
				datastore.Eq("circleId", circleID),
				datastore.Eq("status", api.StatusPublished),
				datastore.Eq("visibility", api.VisibilityPublic),
			),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("publishedAt"), datastore.Desc("articleId")},
				Limit: int64(limit),
			},
			&docs,
		); err != nil {
			return content.SyndicationFeedMeta{}, nil, false, err
		}
		items := make([]content.SyndicationItem, 0, len(docs))
		for _, d := range docs {
			items = append(items, toItem(d))
		}
		return content.SyndicationFeedMeta{
			Title:    circleTitle,
			LinkPath: "/circles/" + cleanRef,
		}, items, true, nil
	default:
		return content.SyndicationFeedMeta{}, nil, false, nil
	}
}

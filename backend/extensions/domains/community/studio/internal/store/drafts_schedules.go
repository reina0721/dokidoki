package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *StudioStore) CreateDraft(ctx context.Context, in api.SaveDraftInput) (api.Draft, error) {
	kind, ok := api.NormalizeDraftKind(in.Kind)
	if !ok || strings.TrimSpace(in.AuthorAccountID) == "" {
		return api.Draft{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.Draft{}, err
	}
	now := s.nowMillis(in.Now)
	draftID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	verID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	tags := sanitizeStringSlice(in.Tags)
	mediaKeys := sanitizeStringSlice(in.MediaKeys)
	vis := strings.TrimSpace(in.Visibility)
	if vis == "" {
		vis = "public"
	}
	doc := draftDoc{
		DraftID:         draftID,
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Kind:            kind,
		Title:           strings.TrimSpace(in.Title),
		Summary:         strings.TrimSpace(in.Summary),
		Body:            in.Body,
		CoverAssetKey:   strings.TrimSpace(in.CoverAssetKey),
		Partition:       strings.TrimSpace(in.Partition),
		SubPartition:    strings.TrimSpace(in.SubPartition),
		Visibility:      vis,
		Tags:            tags,
		MediaKeys:       mediaKeys,
		Metadata:        in.Metadata,
		Status:          api.DraftStatusDraft,
		CurrentVersion:  1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	ver := draftVersionDoc{
		VersionID:       verID,
		DraftID:         draftID,
		AuthorAccountID: doc.AuthorAccountID,
		VersionNumber:   1,
		Title:           doc.Title,
		Summary:         doc.Summary,
		Body:            doc.Body,
		CoverAssetKey:   doc.CoverAssetKey,
		Partition:       doc.Partition,
		SubPartition:    doc.SubPartition,
		Visibility:      doc.Visibility,
		Tags:            tags,
		MediaKeys:       mediaKeys,
		Metadata:        doc.Metadata,
		ChangeNote:      strings.TrimSpace(in.ChangeNote),
		CreatedAt:       now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if _, err := s.primaryCol(db, colDrafts).InsertOne(tx, doc); err != nil {
			return err
		}
		_, err := s.primaryCol(db, colDraftVersions).InsertOne(tx, ver)
		return err
	})
	if err != nil {
		return api.Draft{}, err
	}
	return toAPIDraft(doc), nil
}

func (s *StudioStore) UpdateDraft(ctx context.Context, in api.SaveDraftInput) (api.Draft, error) {
	draftID := strings.TrimSpace(in.DraftID)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if draftID == "" || authorID == "" {
		return api.Draft{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.Draft{}, err
	}
	now := s.nowMillis(in.Now)
	verID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	maxVersions := in.MaxVersions
	if maxVersions < 1 {
		maxVersions = 30
	}
	var updated draftDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := s.primaryCol(db, colDrafts)
		var cur draftDoc
		if err := col.FindOne(tx, bson.M{"draftId": draftID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != authorID {
			return api.ErrForbidden
		}
		kind := cur.Kind
		if strings.TrimSpace(in.Kind) != "" {
			normKind, ok := api.NormalizeDraftKind(in.Kind)
			if !ok {
				return api.ErrInvalidInput
			}
			kind = normKind
		}
		vis := strings.TrimSpace(in.Visibility)
		if vis == "" {
			vis = cur.Visibility
		}
		tags := sanitizeStringSlice(in.Tags)
		mediaKeys := sanitizeStringSlice(in.MediaKeys)
		nextVersion := cur.CurrentVersion + 1

		err := col.FindOneAndUpdate(
			tx,
			bson.M{"draftId": draftID, "authorAccountId": authorID},
			bson.M{"$set": bson.M{
				"kind":           kind,
				"title":          strings.TrimSpace(in.Title),
				"summary":        strings.TrimSpace(in.Summary),
				"body":           in.Body,
				"coverAssetKey":  strings.TrimSpace(in.CoverAssetKey),
				"partition":      strings.TrimSpace(in.Partition),
				"subPartition":   strings.TrimSpace(in.SubPartition),
				"visibility":     vis,
				"tags":           tags,
				"mediaKeys":      mediaKeys,
				"metadata":       in.Metadata,
				"currentVersion": nextVersion,
				"updatedAt":      now,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if err != nil {
			return err
		}

		verCol := s.primaryCol(db, colDraftVersions)
		ver := draftVersionDoc{
			VersionID:       verID,
			DraftID:         draftID,
			AuthorAccountID: authorID,
			VersionNumber:   nextVersion,
			Title:           updated.Title,
			Summary:         updated.Summary,
			Body:            updated.Body,
			CoverAssetKey:   updated.CoverAssetKey,
			Partition:       updated.Partition,
			SubPartition:    updated.SubPartition,
			Visibility:      updated.Visibility,
			Tags:            tags,
			MediaKeys:       mediaKeys,
			Metadata:        updated.Metadata,
			ChangeNote:      strings.TrimSpace(in.ChangeNote),
			CreatedAt:       now,
		}
		if _, err := verCol.InsertOne(tx, ver); err != nil {
			return err
		}
		if nextVersion > maxVersions {
			cutoff := nextVersion - maxVersions
			if _, err := verCol.DeleteMany(tx, bson.M{"draftId": draftID, "versionNumber": bson.M{"$lte": cutoff}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Draft{}, err
	}
	return toAPIDraft(updated), nil
}

func (s *StudioStore) GetDraft(ctx context.Context, draftID, authorAccountID string) (api.Draft, error) {
	db, err := s.database()
	if err != nil {
		return api.Draft{}, err
	}
	var doc draftDoc
	err = s.primaryCol(db, colDrafts).FindOne(ctx, bson.M{"draftId": strings.TrimSpace(draftID)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Draft{}, api.ErrNotFound
	}
	if err != nil {
		return api.Draft{}, err
	}
	if doc.AuthorAccountID != strings.TrimSpace(authorAccountID) {
		return api.Draft{}, api.ErrForbidden
	}
	return toAPIDraft(doc), nil
}

func (s *StudioStore) ListDrafts(ctx context.Context, authorAccountID, kind, status string, page, pageSize int) ([]api.Draft, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"authorAccountId": strings.TrimSpace(authorAccountID)}
	if k, ok := api.NormalizeDraftKind(kind); ok {
		filter["kind"] = k
	}
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		filter["status"] = st
	}
	col := s.primaryCol(db, colDrafts)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Draft{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "draftId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after listing drafts does not affect decoded rows.
		_ = cur.Close(ctx)
	}()
	var docs []draftDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Draft, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDraft(d))
	}
	return out, total, nil
}

func (s *StudioStore) DeleteDraft(ctx context.Context, draftID, authorAccountID string) error {
	draftID = strings.TrimSpace(draftID)
	authorAccountID = strings.TrimSpace(authorAccountID)
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		col := s.primaryCol(db, colDrafts)
		var doc draftDoc
		if err := col.FindOne(tx, bson.M{"draftId": draftID}).Decode(&doc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if doc.AuthorAccountID != authorAccountID {
			return api.ErrForbidden
		}
		if _, err := col.DeleteOne(tx, bson.M{"draftId": draftID, "authorAccountId": authorAccountID}); err != nil {
			return err
		}
		_, err := s.primaryCol(db, colDraftVersions).DeleteMany(tx, bson.M{"draftId": draftID})
		return err
	})
}

func (s *StudioStore) ListDraftVersions(ctx context.Context, draftID, authorAccountID string, page, pageSize int) ([]api.DraftVersion, int64, error) {
	if _, err := s.GetDraft(ctx, draftID, authorAccountID); err != nil {
		return nil, 0, err
	}
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := s.primaryCol(db, colDraftVersions)
	filter := bson.M{"draftId": strings.TrimSpace(draftID), "authorAccountId": strings.TrimSpace(authorAccountID)}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.DraftVersion{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "versionNumber", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after reading draft versions does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []draftVersionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.DraftVersion, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIDraftVersion(d))
	}
	return out, total, nil
}

func (s *StudioStore) RollbackDraft(ctx context.Context, draftID, authorAccountID string, targetVersion, maxVersions int, now int64) (api.Draft, error) {
	draftID = strings.TrimSpace(draftID)
	authorAccountID = strings.TrimSpace(authorAccountID)
	if draftID == "" || authorAccountID == "" || targetVersion < 1 {
		return api.Draft{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.Draft{}, err
	}
	now = s.nowMillis(now)
	verID, err := s.newID(now)
	if err != nil {
		return api.Draft{}, err
	}
	if maxVersions < 1 {
		maxVersions = 30
	}
	var updated draftDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := s.primaryCol(db, colDrafts)
		verCol := s.primaryCol(db, colDraftVersions)
		var cur draftDoc
		if err := col.FindOne(tx, bson.M{"draftId": draftID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != authorAccountID {
			return api.ErrForbidden
		}
		var snap draftVersionDoc
		if err := verCol.FindOne(tx, bson.M{"draftId": draftID, "versionNumber": targetVersion}).Decode(&snap); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		nextVersion := cur.CurrentVersion + 1
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"draftId": draftID, "authorAccountId": authorAccountID},
			bson.M{"$set": bson.M{
				"title":          snap.Title,
				"summary":        snap.Summary,
				"body":           snap.Body,
				"coverAssetKey":  snap.CoverAssetKey,
				"partition":      snap.Partition,
				"subPartition":   snap.SubPartition,
				"visibility":     snap.Visibility,
				"tags":           snap.Tags,
				"mediaKeys":      snap.MediaKeys,
				"metadata":       snap.Metadata,
				"currentVersion": nextVersion,
				"updatedAt":      now,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return err
		}
		newSnap := draftVersionDoc{
			VersionID:           verID,
			DraftID:             draftID,
			AuthorAccountID:     authorAccountID,
			VersionNumber:       nextVersion,
			Title:               snap.Title,
			Summary:             snap.Summary,
			Body:                snap.Body,
			CoverAssetKey:       snap.CoverAssetKey,
			Partition:           snap.Partition,
			SubPartition:        snap.SubPartition,
			Visibility:          snap.Visibility,
			Tags:                snap.Tags,
			MediaKeys:           snap.MediaKeys,
			Metadata:            snap.Metadata,
			RestoredFromVersion: targetVersion,
			CreatedAt:           now,
		}
		if _, err := verCol.InsertOne(tx, newSnap); err != nil {
			return err
		}
		if nextVersion > maxVersions {
			cutoff := nextVersion - maxVersions
			if _, err := verCol.DeleteMany(tx, bson.M{"draftId": draftID, "versionNumber": bson.M{"$lte": cutoff}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Draft{}, err
	}
	return toAPIDraft(updated), nil
}

func (s *StudioStore) MarkDraftPublished(ctx context.Context, draftID, authorAccountID string, now int64) error {
	draftID = strings.TrimSpace(draftID)
	if draftID == "" {
		return nil
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = s.primaryCol(db, colDrafts).UpdateOne(
		ctx,
		bson.M{"draftId": draftID, "authorAccountId": strings.TrimSpace(authorAccountID)},
		bson.M{"$set": bson.M{"status": api.DraftStatusPublished, "updatedAt": s.nowMillis(now)}},
	)
	return err
}

func (s *StudioStore) CreateSchedule(ctx context.Context, in api.CreateScheduleInput) (api.Schedule, error) {
	kind, ok := api.NormalizeDraftKind(in.Kind)
	if !ok || strings.TrimSpace(in.AuthorAccountID) == "" {
		return api.Schedule{}, api.ErrInvalidInput
	}
	targetID := strings.TrimSpace(in.TargetID)
	draftID := strings.TrimSpace(in.DraftID)
	if targetID == "" && draftID == "" {
		return api.Schedule{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	schedAt := TruncateToMinute(in.ScheduledAt)
	if schedAt <= 0 {
		return api.Schedule{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.Schedule{}, err
	}
	schedID, err := s.newID(now)
	if err != nil {
		return api.Schedule{}, err
	}
	doc := scheduleDoc{
		ScheduleID:      schedID,
		AuthorAccountID: strings.TrimSpace(in.AuthorAccountID),
		AuthorUID:       in.AuthorUID,
		Kind:            kind,
		TargetID:        targetID,
		DraftID:         draftID,
		Title:           strings.TrimSpace(in.Title),
		ScheduledAt:     schedAt,
		Status:          api.ScheduleStatusPending,
		Payload:         in.Payload,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if draftID != "" {
			var dr draftDoc
			if err := s.primaryCol(db, colDrafts).FindOne(tx, bson.M{"draftId": draftID}).Decode(&dr); err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					return api.ErrNotFound
				}
				return err
			}
			if dr.AuthorAccountID != doc.AuthorAccountID {
				return api.ErrForbidden
			}
			if doc.Title == "" {
				doc.Title = dr.Title
			}
			if _, err := s.primaryCol(db, colDrafts).UpdateOne(
				tx,
				bson.M{"draftId": draftID},
				bson.M{"$set": bson.M{"status": api.DraftStatusScheduled, "updatedAt": now}},
			); err != nil {
				return err
			}
		}
		_, err := s.primaryCol(db, colSchedules).InsertOne(tx, doc)
		return err
	})
	if err != nil {
		return api.Schedule{}, err
	}
	return toAPISchedule(doc), nil
}

func (s *StudioStore) ListSchedules(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]api.Schedule, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"authorAccountId": strings.TrimSpace(authorAccountID)}
	if st := strings.TrimSpace(status); st != "" && st != "all" {
		filter["status"] = st
	}
	col := s.primaryCol(db, colSchedules)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Schedule{}, 0, nil
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "scheduledAt", Value: -1}, {Key: "scheduleId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close failure after reading schedules does not invalidate decoded items.
		_ = cur.Close(ctx)
	}()
	var docs []scheduleDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Schedule, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISchedule(d))
	}
	return out, total, nil
}

func (s *StudioStore) UpdateSchedule(ctx context.Context, in api.UpdateScheduleInput) (api.Schedule, error) {
	scheduleID := strings.TrimSpace(in.ScheduleID)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if scheduleID == "" || authorID == "" {
		return api.Schedule{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.Schedule{}, err
	}
	col := s.primaryCol(db, colSchedules)
	var cur scheduleDoc
	if err := col.FindOne(ctx, bson.M{"scheduleId": scheduleID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Schedule{}, api.ErrNotFound
		}
		return api.Schedule{}, err
	}
	if cur.AuthorAccountID != authorID {
		return api.Schedule{}, api.ErrForbidden
	}
	if cur.Status != api.ScheduleStatusPending {
		return api.Schedule{}, api.ErrInvalidState
	}
	set := bson.M{"updatedAt": s.nowMillis(in.Now)}
	if in.ScheduledAt != nil {
		trunc := TruncateToMinute(*in.ScheduledAt)
		if trunc <= 0 {
			return api.Schedule{}, api.ErrInvalidInput
		}
		set["scheduledAt"] = trunc
	}
	if in.Title != nil {
		set["title"] = strings.TrimSpace(*in.Title)
	}
	if in.HasPayload {
		set["payload"] = in.Payload
	}
	var updated scheduleDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"scheduleId": scheduleID, "authorAccountId": authorID, "status": api.ScheduleStatusPending},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Schedule{}, api.ErrInvalidState
	}
	if err != nil {
		return api.Schedule{}, err
	}
	return toAPISchedule(updated), nil
}

func (s *StudioStore) DeleteSchedule(ctx context.Context, scheduleID, authorAccountID string, now int64) error {
	scheduleID = strings.TrimSpace(scheduleID)
	authorAccountID = strings.TrimSpace(authorAccountID)
	db, err := s.database()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	return s.withTx(ctx, func(tx context.Context) error {
		col := s.primaryCol(db, colSchedules)
		var cur scheduleDoc
		if err := col.FindOne(tx, bson.M{"scheduleId": scheduleID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != authorAccountID {
			return api.ErrForbidden
		}
		if cur.Status == api.ScheduleStatusPublished {
			return api.ErrInvalidState
		}
		if _, err := col.UpdateOne(
			tx,
			bson.M{"scheduleId": scheduleID, "authorAccountId": authorAccountID},
			bson.M{"$set": bson.M{"status": api.ScheduleStatusCanceled, "updatedAt": now}},
		); err != nil {
			return err
		}
		if cur.DraftID != "" {
			_, _ = s.primaryCol(db, colDrafts).UpdateOne(
				tx,
				bson.M{"draftId": cur.DraftID, "status": api.DraftStatusScheduled},
				bson.M{"$set": bson.M{"status": api.DraftStatusDraft, "updatedAt": now}},
			)
		}
		return nil
	})
}

// ClaimDueSchedules atomically claims up to limit pending schedules whose scheduledAt <= now.
func (s *StudioStore) ClaimDueSchedules(ctx context.Context, now int64, limit int) ([]api.Schedule, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	now = s.nowMillis(now)
	if limit <= 0 {
		limit = 50
	}
	col := s.primaryCol(db, colSchedules)
	claimed := make([]api.Schedule, 0, limit)
	for range limit {
		var doc scheduleDoc
		err := col.FindOneAndUpdate(
			ctx,
			bson.M{
				"status":      api.ScheduleStatusPending,
				"scheduledAt": bson.M{"$lte": now},
			},
			bson.M{"$set": bson.M{
				"status":    api.ScheduleStatusRunning,
				"updatedAt": now,
			}},
			options.FindOneAndUpdate().
				SetSort(bson.D{{Key: "scheduledAt", Value: 1}, {Key: "scheduleId", Value: 1}}).
				SetReturnDocument(options.After),
		).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			break
		}
		if err != nil {
			return claimed, err
		}
		claimed = append(claimed, toAPISchedule(doc))
	}
	return claimed, nil
}

func (s *StudioStore) CompleteSchedule(ctx context.Context, scheduleID, publishedID string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	_, err = s.primaryCol(db, colSchedules).UpdateOne(
		ctx,
		bson.M{"scheduleId": strings.TrimSpace(scheduleID)},
		bson.M{
			"$set": bson.M{
				"status":      api.ScheduleStatusPublished,
				"publishedId": strings.TrimSpace(publishedID),
				"publishedAt": now,
				"updatedAt":   now,
			},
			"$unset": bson.M{"failureCode": ""},
		},
	)
	return err
}

func (s *StudioStore) FailSchedule(ctx context.Context, scheduleID, failureCode string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = s.primaryCol(db, colSchedules).UpdateOne(
		ctx,
		bson.M{"scheduleId": strings.TrimSpace(scheduleID)},
		bson.M{"$set": bson.M{
			"status":      api.ScheduleStatusFailed,
			"failureCode": strings.TrimSpace(failureCode),
			"updatedAt":   s.nowMillis(now),
		}},
	)
	return err
}

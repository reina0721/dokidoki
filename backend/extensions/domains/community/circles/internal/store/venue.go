package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
)

// InspectVenueAndValidateFlair resolves circle status, actor membership/ban state,
// and optional sub-flair template values without mutating persistence.
func (s *CircleStore) InspectVenueAndValidateFlair(
	ctx context.Context,
	circleRef, actorAccountID, flairID string,
	rawValues map[string]string,
	now int64,
) (domain.CircleVenueAccess, error) {
	ref := strings.TrimSpace(circleRef)
	if ref == "" {
		return domain.CircleVenueAccess{Found: false}, nil
	}
	circle, err := s.GetCircle(ctx, ref)
	if errors.Is(err, api.ErrCircleNotFound) {
		return domain.CircleVenueAccess{Found: false}, nil
	}
	if err != nil {
		return domain.CircleVenueAccess{}, err
	}

	ts := s.nowMillis(now)
	out := domain.CircleVenueAccess{
		Found:          true,
		CircleID:       circle.CircleID,
		Slug:           circle.Slug,
		Name:           circle.Name,
		Icon:           circle.Icon,
		JoinMode:       circle.JoinMode,
		Status:         circle.Status,
		OwnerAccountID: circle.OwnerAccountID,
		TemplateValid:  true,
		ValidatedProps: map[string]string{},
	}

	if actor := strings.TrimSpace(actorAccountID); actor != "" {
		mem, isMem, mErr := s.GetMember(ctx, circle.CircleID, actor)
		if mErr != nil {
			return domain.CircleVenueAccess{}, mErr
		}
		if isMem {
			out.IsMember = true
			out.MemberRole = mem.Role
		}
		ban, hasBan, bErr := s.ActiveBan(ctx, circle.CircleID, actor, ts)
		if bErr != nil {
			return domain.CircleVenueAccess{}, bErr
		}
		if hasBan {
			if ban.Kind == api.BanKindBan {
				out.IsBanned = true
			} else {
				out.IsMuted = true
			}
		}
	}

	cleanFlair := strings.TrimSpace(flairID)
	if cleanFlair != "" {
		out.FlairID = cleanFlair
		flair, fErr := s.GetFlair(ctx, circle.CircleID, cleanFlair)
		if errors.Is(fErr, api.ErrFlairNotFound) {
			out.FlairExists = false
			out.TemplateValid = false
			return out, nil
		}
		if fErr != nil {
			return domain.CircleVenueAccess{}, fErr
		}
		out.FlairExists = true
		out.FlairName = flair.Name
		out.FlairColor = flair.Color
		validated, issues := template.ValidateValues(flair.TemplateFields, rawValues)
		if len(issues) > 0 {
			out.TemplateValid = false
			out.TemplateIssues = make([]domain.CircleTemplateIssue, len(issues))
			for i, iss := range issues {
				out.TemplateIssues[i] = domain.CircleTemplateIssue{
					Field: iss.Field,
					Code:  iss.Code,
				}
			}
		} else {
			out.ValidatedProps = validated
		}
	} else if len(rawValues) > 0 {
		out.TemplateValid = false
		out.TemplateIssues = []domain.CircleTemplateIssue{{
			Field: "flairId",
			Code:  "validation.required",
		}}
	}

	return out, nil
}

// BatchGetCircleCards resolves compact circle metadata cards keyed by circleId.
func (s *CircleStore) BatchGetCircleCards(ctx context.Context, circleIDs []string) (map[string]domain.CircleVenueAccess, error) {
	out := make(map[string]domain.CircleVenueAccess, len(circleIDs))
	if len(circleIDs) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(circleIDs))
	for _, raw := range circleIDs {
		id := strings.TrimSpace(raw)
		if id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return out, nil
	}
	circles, err := s.BatchGetCircles(ctx, unique)
	if err != nil {
		return nil, err
	}
	for id, c := range circles {
		out[id] = domain.CircleVenueAccess{
			Found:          true,
			CircleID:       c.CircleID,
			Slug:           c.Slug,
			Name:           c.Name,
			Icon:           c.Icon,
			JoinMode:       c.JoinMode,
			Status:         c.Status,
			OwnerAccountID: c.OwnerAccountID,
		}
	}
	return out, nil
}

// RecordExternalModLog appends an immutable circle moderation audit record for unified circle-mounted articles.
func (s *CircleStore) RecordExternalModLog(ctx context.Context, rec domain.CircleModAuditRecord) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(rec.Now)
	logID, err := s.newUUID(ts)
	if err != nil {
		return err
	}
	doc := modLogDoc{
		LogID:          logID,
		CircleID:       strings.TrimSpace(rec.CircleID),
		ActorAccountID: strings.TrimSpace(rec.ActorAccountID),
		ActorUID:       rec.ActorUID,
		Action:         strings.TrimSpace(rec.Action),
		TargetType:     strings.TrimSpace(rec.TargetType),
		TargetID:       strings.TrimSpace(rec.TargetID),
		TargetUID:      rec.TargetUID,
		Reason:         strings.TrimSpace(rec.Reason),
		Detail:         strings.TrimSpace(rec.Detail),
		CreatedAt:      ts,
	}
	return ds.Collection(circleModLogsCollection).InsertOne(s.detachTx(ctx), doc)
}

// IncrementPostCount adjusts a circle's postCount counter outside any foreign leaf transaction, clamping at zero.
func (s *CircleStore) IncrementPostCount(ctx context.Context, circleID string, delta int64, now int64) error {
	id := strings.TrimSpace(circleID)
	if id == "" || delta == 0 {
		return nil
	}
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	extCtx := s.detachTx(ctx)
	return ds.WithinTx(extCtx, func(txCtx context.Context) error {
		col := ds.Collection(circlesCollection)
		var cur circleDoc
		if err := col.FindOne(txCtx, datastore.Eq("circleId", id), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return nil
			}
			return err
		}
		next := cur.PostCount + delta
		if next < 0 {
			next = 0
		}
		_, err := col.UpdateOne(
			txCtx,
			datastore.Eq("circleId", id),
			datastore.NewMutation().Set("postCount", next).Set("updatedAt", ts),
			false,
		)
		return err
	})
}

package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/visibility"
)

// AssetReferences structurally matches assets.references@1.0.0.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// ImageVariantRecord structurally matches assets.metadata@1.0.0 variant rows.
type ImageVariantRecord = struct {
	Preset string
	Format string
	Width  int
	Height int
	Key    string
	Bytes  int64
}

// AssetMetadata structurally matches assets.metadata@1.0.0 records.
type AssetMetadata = struct {
	AssetKey  string
	Owner     string
	Purpose   string
	Width     int
	Height    int
	BlurHash  string
	Status    string
	Variants  []ImageVariantRecord
	UpdatedAt int64
}

// AssetMetadataReader structurally matches assets.metadata@1.0.0.
type AssetMetadataReader interface {
	BatchMetadata(ctx context.Context, assetKeys []string) (map[string]AssetMetadata, error)
}

// MomentStore owns datastore persistence for community-moments, removed-moments, and moment-votes.
type MomentStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
	AssetMeta  AssetMetadataReader
	Visibility visibility.Checker
}

type mediaAnchorDoc struct {
	AnchorID  string         `store:"anchorId"`
	X         float64        `store:"x"`
	Y         float64        `store:"y"`
	Kind      string         `store:"kind"`
	TargetUID int64          `store:"targetUid,omitempty"`
	Label     string         `store:"label,omitempty"`
	RefID     string         `store:"refId,omitempty"`
	Metadata  map[string]any `store:"metadata,omitempty"`
}

type mediaItemDoc struct {
	MediaID        string           `store:"mediaId"`
	Kind           string           `store:"kind"`
	ImageKey       string           `store:"imageKey"`
	MotionVideoKey string           `store:"motionVideoKey,omitempty"`
	Width          int              `store:"width,omitempty"`
	Height         int              `store:"height,omitempty"`
	AspectRatio    float64          `store:"aspectRatio,omitempty"`
	BlurHash       string           `store:"blurhash,omitempty"`
	Anchors        []mediaAnchorDoc `store:"anchors,omitempty"`
}

type poiDoc struct {
	Name    string  `store:"name"`
	Address string  `store:"address,omitempty"`
	Lat     float64 `store:"lat"`
	Lng     float64 `store:"lng"`
}

type attachmentDoc struct {
	Kind  string  `store:"kind"`
	RefID string  `store:"refId,omitempty"`
	POI   *poiDoc `store:"poi,omitempty"`
}

type repostDoc struct {
	Mode           string `store:"mode"`
	ParentMomentID string `store:"parentMomentId"`
	RootMomentID   string `store:"rootMomentId"`
}

type commentPolicyDoc struct {
	Mode          string `store:"mode"`
	MinFollowDays int    `store:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
}

type momentDoc struct {
	MomentID                    string           `store:"momentId"`
	AuthorAccountID             string           `store:"authorAccountId"`
	AuthorUID                   int64            `store:"authorUid"`
	Kind                        string           `store:"kind"`
	Title                       string           `store:"title,omitempty"`
	Body                        string           `store:"body,omitempty"`
	Topics                      []string         `store:"topics,omitempty"`
	TagIDs                      []int64          `store:"tagIds,omitempty"`
	Media                       []mediaItemDoc   `store:"media,omitempty"`
	Attachments                 []attachmentDoc  `store:"attachments,omitempty"`
	Repost                      *repostDoc       `store:"repost,omitempty"`
	Visibility                  string           `store:"visibility"`
	AllowedGroupIDs             []string         `store:"allowedGroupIds,omitempty"`
	RequiredTierID              string           `store:"requiredTierId,omitempty"`
	IsTrialPreview              bool             `store:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion bool             `store:"containsCommercialPromotion,omitempty"`
	DisclosureLabel             string           `store:"disclosureLabel,omitempty"`
	Status                      string           `store:"status"`
	RejectReason                string           `store:"rejectReason,omitempty"`
	AgeRating                   string           `store:"ageRating,omitempty"`
	YouthPoolApproved           bool             `store:"youthPoolApproved"`
	CommentPolicy               commentPolicyDoc `store:"commentPolicy"`
	IPRegion                    *ipRegionDoc     `store:"ipRegion,omitempty"`
	RepostCount                 int64            `store:"repostCount"`
	LikeCount                   int64            `store:"likeCount"`
	CommentCount                int64            `store:"commentCount"`
	CreatedAt                   int64            `store:"createdAt"`
	UpdatedAt                   int64            `store:"updatedAt"`
	DeletedAt                   *int64           `store:"deletedAt,omitempty"`
}

type voteDoc struct {
	MomentID  string `store:"momentId"`
	AccountID string `store:"accountId"`
	CreatedAt int64  `store:"createdAt"`
}

func (s *MomentStore) store() (datastore.Store, error) {
	if s.Store == nil {
		return nil, errors.New("moments datastore unavailable")
	}
	return s.Store, nil
}

func (s *MomentStore) newID(nowMillis int64) (string, error) {
	ts := time.UnixMilli(nowMillis).UTC()
	if nowMillis <= 0 {
		ts = clock.Now(s.Clock).UTC()
	}
	return entropy.UUIDv7At(entropy.Reader(s.Random), ts)
}

func (s *MomentStore) hydrateMediaMetadata(ctx context.Context, items []api.MediaItem, nowMillis int64) ([]mediaItemDoc, error) {
	if len(items) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, it := range items {
		if it.ImageKey != "" {
			if _, ok := seen[it.ImageKey]; !ok {
				seen[it.ImageKey] = struct{}{}
				keys = append(keys, it.ImageKey)
			}
		}
	}
	var metaByKey map[string]AssetMetadata
	if s.AssetMeta != nil && len(keys) > 0 {
		if meta, err := s.AssetMeta.BatchMetadata(ctx, keys); err == nil {
			metaByKey = meta
		}
	}
	out := make([]mediaItemDoc, 0, len(items))
	for _, it := range items {
		mediaID := strings.TrimSpace(it.MediaID)
		if mediaID == "" {
			id, err := s.newID(nowMillis)
			if err != nil {
				return nil, err
			}
			mediaID = id
		}
		w, h, bh := it.Width, it.Height, it.BlurHash
		if m, ok := metaByKey[it.ImageKey]; ok {
			if m.Width > 0 && m.Height > 0 {
				w, h = m.Width, m.Height
			}
			if m.BlurHash != "" {
				bh = m.BlurHash
			}
		}
		ar := it.AspectRatio
		if w > 0 && h > 0 {
			ar = float64(w) / float64(h)
		}
		anchors := make([]mediaAnchorDoc, 0, len(it.Anchors))
		for _, a := range it.Anchors {
			aid := strings.TrimSpace(a.AnchorID)
			if aid == "" {
				id, err := s.newID(nowMillis)
				if err != nil {
					return nil, err
				}
				aid = id
			}
			anchors = append(anchors, mediaAnchorDoc{
				AnchorID:  aid,
				X:         a.X,
				Y:         a.Y,
				Kind:      a.Kind,
				TargetUID: a.TargetUID,
				Label:     a.Label,
				RefID:     a.RefID,
				Metadata:  a.Metadata,
			})
		}
		out = append(out, mediaItemDoc{
			MediaID:        mediaID,
			Kind:           it.Kind,
			ImageKey:       it.ImageKey,
			MotionVideoKey: it.MotionVideoKey,
			Width:          w,
			Height:         h,
			AspectRatio:    ar,
			BlurHash:       bh,
			Anchors:        anchors,
		})
	}
	return out, nil
}

func toAttachmentDocs(items []api.Attachment) []attachmentDoc {
	if len(items) == 0 {
		return nil
	}
	out := make([]attachmentDoc, 0, len(items))
	for _, a := range items {
		doc := attachmentDoc{Kind: a.Kind, RefID: a.RefID}
		if a.POI != nil {
			doc.POI = &poiDoc{
				Name:    a.POI.Name,
				Address: a.POI.Address,
				Lat:     a.POI.Lat,
				Lng:     a.POI.Lng,
			}
		}
		out = append(out, doc)
	}
	return out
}

func toAPIMoment(d momentDoc) api.Moment {
	topics := d.Topics
	if topics == nil {
		topics = []string{}
	}
	tagIDs := slices.Clone(d.TagIDs)
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	allowedGroups := d.AllowedGroupIDs
	if allowedGroups == nil {
		allowedGroups = []string{}
	}
	media := make([]api.MediaItem, 0, len(d.Media))
	for _, m := range d.Media {
		anchors := make([]api.MediaAnchor, 0, len(m.Anchors))
		for _, a := range m.Anchors {
			anchors = append(anchors, api.MediaAnchor{
				AnchorID:  a.AnchorID,
				X:         a.X,
				Y:         a.Y,
				Kind:      a.Kind,
				TargetUID: a.TargetUID,
				Label:     a.Label,
				RefID:     a.RefID,
				Metadata:  a.Metadata,
			})
		}
		media = append(media, api.MediaItem{
			MediaID:        m.MediaID,
			Kind:           m.Kind,
			ImageKey:       m.ImageKey,
			MotionVideoKey: m.MotionVideoKey,
			Width:          m.Width,
			Height:         m.Height,
			AspectRatio:    m.AspectRatio,
			BlurHash:       m.BlurHash,
			Anchors:        anchors,
		})
	}
	attachments := make([]api.Attachment, 0, len(d.Attachments))
	for _, a := range d.Attachments {
		att := api.Attachment{Kind: a.Kind, RefID: a.RefID}
		if a.POI != nil {
			att.POI = &api.POI{
				Name:    a.POI.Name,
				Address: a.POI.Address,
				Lat:     a.POI.Lat,
				Lng:     a.POI.Lng,
			}
		}
		attachments = append(attachments, att)
	}
	var repost *api.RepostInfo
	if d.Repost != nil {
		repost = &api.RepostInfo{
			Mode:           d.Repost.Mode,
			ParentMomentID: d.Repost.ParentMomentID,
			RootMomentID:   d.Repost.RootMomentID,
		}
	}
	var ipRegion *api.IPRegion
	if d.IPRegion != nil && (d.IPRegion.CountryCode != "" || d.IPRegion.RegionName != "") {
		ipRegion = &api.IPRegion{
			CountryCode: d.IPRegion.CountryCode,
			RegionName:  d.IPRegion.RegionName,
		}
	}
	vis := d.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	status := d.Status
	if status == "" {
		status = api.StatusPublished
	}
	ageRating := d.AgeRating
	if ageRating == "" {
		ageRating = "all"
	}
	cpMode := d.CommentPolicy.Mode
	if cpMode == "" {
		cpMode = api.CommentPolicyOpen
	}
	return api.Moment{
		MomentID:                    d.MomentID,
		AuthorAccountID:             d.AuthorAccountID,
		AuthorUID:                   d.AuthorUID,
		Kind:                        d.Kind,
		Title:                       d.Title,
		Body:                        d.Body,
		Topics:                      topics,
		TagIDs:                      tagIDs,
		Media:                       media,
		Attachments:                 attachments,
		Repost:                      repost,
		Visibility:                  vis,
		AllowedGroupIDs:             allowedGroups,
		RequiredTierID:              d.RequiredTierID,
		IsTrialPreview:              d.IsTrialPreview,
		ContainsCommercialPromotion: d.ContainsCommercialPromotion,
		DisclosureLabel:             d.DisclosureLabel,
		Status:                      status,
		RejectReason:                d.RejectReason,
		AgeRating:                   ageRating,
		YouthPoolApproved:           d.YouthPoolApproved,
		CommentPolicy:               api.CommentPolicy{Mode: cpMode, MinFollowDays: d.CommentPolicy.MinFollowDays},
		IPRegion:                    ipRegion,
		RepostCount:                 d.RepostCount,
		LikeCount:                   d.LikeCount,
		CommentCount:                d.CommentCount,
		CreatedAt:                   d.CreatedAt,
		UpdatedAt:                   d.UpdatedAt,
		DeletedAt:                   d.DeletedAt,
	}
}

func firstMediaImageKey(media []api.MediaItem) string {
	for _, m := range media {
		if m.ImageKey != "" {
			return m.ImageKey
		}
	}
	return ""
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	b.Grow(maxRunes * 3)
	n := 0
	for _, r := range s {
		if n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func (s *MomentStore) attachMediaRefs(ctx context.Context, owner, momentID string, media []mediaItemDoc) error {
	if s.References == nil {
		return nil
	}
	entity := "moment/" + momentID
	for i, m := range media {
		idx := strconv.Itoa(i)
		if m.ImageKey != "" {
			if err := s.References.Attach(ctx, owner, "moment-image", entity, "media/"+idx+"/image", m.ImageKey); err != nil {
				return err
			}
		}
		if m.Kind == api.MediaKindLivePhoto && m.MotionVideoKey != "" {
			if err := s.References.Attach(ctx, owner, "moment-live-video", entity, "media/"+idx+"/motion", m.MotionVideoKey); err != nil {
				return err
			}
		}
	}
	return nil
}

// Create persists a new moment (short, note, fast repost, or quote repost) atomically
// with parent/root repost counter increments and compensating cross-domain asset attachment.
func (s *MomentStore) Create(ctx context.Context, in api.CreateInput) (api.Moment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Moment{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	momentID, err := s.newID(now)
	if err != nil {
		return api.Moment{}, err
	}
	mediaDocs, err := s.hydrateMediaMetadata(ctx, in.Media, now)
	if err != nil {
		return api.Moment{}, err
	}

	var ipDoc *ipRegionDoc
	if in.IPRegion != nil && (in.IPRegion.CountryCode != "" || in.IPRegion.RegionName != "") {
		ipDoc = &ipRegionDoc{
			CountryCode: in.IPRegion.CountryCode,
			RegionName:  in.IPRegion.RegionName,
		}
	}
	status := in.Status
	if status == "" {
		status = api.StatusPublished
	}
	vis := in.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	ageRating := in.AgeRating
	if ageRating == "" {
		ageRating = "all"
	}
	cpMode := in.CommentPolicy.Mode
	if cpMode == "" {
		cpMode = api.CommentPolicyOpen
	}

	doc := momentDoc{
		MomentID:                    momentID,
		AuthorAccountID:             in.AuthorAccountID,
		AuthorUID:                   in.AuthorUID,
		Kind:                        in.Kind,
		Title:                       in.Title,
		Body:                        in.Body,
		Topics:                      in.Topics,
		TagIDs:                      slices.Clone(in.TagIDs),
		Media:                       mediaDocs,
		Attachments:                 toAttachmentDocs(in.Attachments),
		Visibility:                  vis,
		AllowedGroupIDs:             in.AllowedGroupIDs,
		RequiredTierID:              in.RequiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             in.DisclosureLabel,
		Status:                      status,
		AgeRating:                   ageRating,
		YouthPoolApproved:           false,
		CommentPolicy:               commentPolicyDoc{Mode: cpMode, MinFollowDays: in.CommentPolicy.MinFollowDays},
		IPRegion:                    ipDoc,
		CreatedAt:                   now,
		UpdatedAt:                   now,
	}

	// Perform cross-domain visibility check outside local datastore transaction.
	if in.Repost != nil {
		var parentDoc momentDoc
		if err := ds.Collection(colMoments).FindOne(ctx, datastore.Eq("momentId", in.Repost.ParentMomentID), datastore.FindOneOptions{}, &parentDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.Moment{}, api.ErrRepostTargetUnavailable
			}
			return api.Moment{}, err
		}
		parent := toAPIMoment(parentDoc)
		if parent.Status != api.StatusPublished {
			return api.Moment{}, api.ErrRepostTargetUnavailable
		}
		if parent.Visibility == api.VisibilityPrivate {
			return api.Moment{}, api.ErrRepostForbidden
		}
		allowed, _, visErr := s.Visibility.CanView(ctx, in.AuthorAccountID, parent, false)
		if visErr != nil {
			return api.Moment{}, visErr
		}
		if !allowed {
			return api.Moment{}, api.ErrRepostTargetUnavailable
		}
	}

	var repostedParentID, repostedRootID string
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		if in.Repost != nil {
			var parentDoc momentDoc
			if err := col.FindOne(txCtx, datastore.Eq("momentId", in.Repost.ParentMomentID), datastore.FindOneOptions{}, &parentDoc); err != nil {
				if errors.Is(err, datastore.ErrNotFound) {
					return api.ErrRepostTargetUnavailable
				}
				return err
			}
			parent := toAPIMoment(parentDoc)
			if parent.Status != api.StatusPublished {
				return api.ErrRepostTargetUnavailable
			}
			if parent.Visibility == api.VisibilityPrivate {
				return api.ErrRepostForbidden
			}
			rootID := parent.MomentID
			if parent.Repost != nil && parent.Repost.RootMomentID != "" {
				rootID = parent.Repost.RootMomentID
			}
			doc.Repost = &repostDoc{
				Mode:           in.Repost.Mode,
				ParentMomentID: parent.MomentID,
				RootMomentID:   rootID,
			}
			repostedParentID = parent.MomentID
			repostedRootID = rootID
			if _, err := col.UpdateOne(txCtx, datastore.Eq("momentId", parent.MomentID), datastore.NewMutation().Inc("repostCount", int64(1)), false); err != nil {
				return err
			}
			if rootID != parent.MomentID {
				if _, err := col.UpdateOne(txCtx, datastore.Eq("momentId", rootID), datastore.NewMutation().Inc("repostCount", int64(1)), false); err != nil {
					return err
				}
			}
		}
		return col.InsertOne(txCtx, doc)
	})
	if err != nil {
		return api.Moment{}, err
	}

	if s.References != nil && len(mediaDocs) > 0 {
		detached := ds.DetachTx(ctx)
		refErr := s.attachMediaRefs(detached, in.AuthorAccountID, momentID, mediaDocs)
		if refErr == nil && status == api.StatusPublished {
			refErr = s.References.Mark(detached, "moment/"+momentID, "approved")
		}
		if refErr != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				col := ds.Collection(colMoments)
				_, _ = col.DeleteOne(txCtx, datastore.Eq("momentId", momentID))
				if repostedParentID != "" {
					_, _ = col.UpdateOne(txCtx, datastore.And(datastore.Eq("momentId", repostedParentID), datastore.Gt("repostCount", int64(0))), datastore.NewMutation().Inc("repostCount", int64(-1)), false)
				}
				if repostedRootID != "" && repostedRootID != repostedParentID {
					_, _ = col.UpdateOne(txCtx, datastore.And(datastore.Eq("momentId", repostedRootID), datastore.Gt("repostCount", int64(0))), datastore.NewMutation().Inc("repostCount", int64(-1)), false)
				}
				return nil
			})
			return api.Moment{}, refErr
		}
	}
	return toAPIMoment(doc), nil
}

// Update modifies mutable fields on an author-owned moment inside a local transaction,
// then detaches removed media slots and attaches new/updated media slots outside the tx.
func (s *MomentStore) Update(ctx context.Context, in api.UpdateInput) (api.Moment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Moment{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	var newMediaDocs []mediaItemDoc
	if in.Media != nil {
		newMediaDocs, err = s.hydrateMediaMetadata(ctx, *in.Media, now)
		if err != nil {
			return api.Moment{}, err
		}
	}

	var cur momentDoc
	var updated momentDoc
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		if err := col.FindOne(txCtx, datastore.Eq("momentId", in.MomentID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		if cur.Status == api.StatusArchived {
			return api.ErrNotFound
		}

		mut := datastore.NewMutation().Set("updatedAt", now)
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Body != nil {
			mut = mut.Set("body", *in.Body)
		}
		if in.Topics != nil {
			mut = mut.Set("topics", *in.Topics)
		}
		if in.TagIDs != nil {
			if len(*in.TagIDs) == 0 {
				mut = mut.Unset("tagIds")
			} else {
				mut = mut.Set("tagIds", slices.Clone(*in.TagIDs))
			}
		}
		if in.Media != nil {
			mut = mut.Set("media", newMediaDocs)
		}
		if in.Attachments != nil {
			mut = mut.Set("attachments", toAttachmentDocs(*in.Attachments))
		}
		if in.Visibility != nil {
			mut = mut.Set("visibility", *in.Visibility)
			if *in.Visibility != api.VisibilityGroupsOnly {
				mut = mut.Unset("allowedGroupIds")
			}
		}
		if in.AllowedGroupIDs != nil {
			effVis := cur.Visibility
			if in.Visibility != nil {
				effVis = *in.Visibility
			}
			if effVis == api.VisibilityGroupsOnly {
				mut = mut.Set("allowedGroupIds", *in.AllowedGroupIDs)
			}
		}
		if in.RequiredTierID != nil {
			if *in.RequiredTierID == "" {
				mut = mut.Unset("requiredTierId")
			} else {
				mut = mut.Set("requiredTierId", *in.RequiredTierID)
			}
		}
		if in.IsTrialPreview != nil {
			mut = mut.Set("isTrialPreview", *in.IsTrialPreview)
		}
		if in.ContainsCommercialPromotion != nil {
			mut = mut.Set("containsCommercialPromotion", *in.ContainsCommercialPromotion)
		}
		if in.DisclosureLabel != nil {
			if *in.DisclosureLabel == "" {
				mut = mut.Unset("disclosureLabel")
			} else {
				mut = mut.Set("disclosureLabel", *in.DisclosureLabel)
			}
		}
		if in.AgeRating != nil {
			mut = mut.Set("ageRating", *in.AgeRating)
		}
		if in.CommentPolicy != nil {
			mut = mut.Set("commentPolicy", commentPolicyDoc{
				Mode:          in.CommentPolicy.Mode,
				MinFollowDays: in.CommentPolicy.MinFollowDays,
			})
		}
		if cur.Status == api.StatusRejected {
			mut = mut.Set("status", api.StatusPending).Unset("rejectReason")
		}

		return col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("momentId", in.MomentID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Moment{}, err
	}

	if in.Media != nil && s.References != nil {
		detached := ds.DetachTx(ctx)
		entity := "moment/" + in.MomentID
		owner := cur.AuthorAccountID
		var refErr error
		for i, oldItem := range cur.Media {
			idx := strconv.Itoa(i)
			if i >= len(newMediaDocs) {
				if oldItem.ImageKey != "" {
					if err := s.References.Detach(detached, owner, "moment-image", entity, "media/"+idx+"/image"); err != nil {
						refErr = err
						break
					}
				}
				if oldItem.MotionVideoKey != "" {
					if err := s.References.Detach(detached, owner, "moment-live-video", entity, "media/"+idx+"/motion"); err != nil {
						refErr = err
						break
					}
				}
				continue
			}
			if oldItem.MotionVideoKey != "" && (newMediaDocs[i].Kind != api.MediaKindLivePhoto || newMediaDocs[i].MotionVideoKey == "") {
				if err := s.References.Detach(detached, owner, "moment-live-video", entity, "media/"+idx+"/motion"); err != nil {
					refErr = err
					break
				}
			}
		}
		if refErr == nil {
			refErr = s.attachMediaRefs(detached, owner, in.MomentID, newMediaDocs)
		}
		if refErr == nil && updated.Status == api.StatusPublished && len(newMediaDocs) > 0 {
			refErr = s.References.Mark(detached, entity, "approved")
		}
		if refErr != nil {
			_, _ = ds.Collection(colMoments).ReplaceOne(detached, datastore.Eq("momentId", in.MomentID), cur, false)
			return api.Moment{}, refErr
		}
	}
	return toAPIMoment(updated), nil
}

// Delete soft-deletes a moment by archiving it into removed-moments, removing it from
// community-moments, decrementing parent/root repost counters with a non-negative floor,
// and marking asset references archived outside the local transaction.
func (s *MomentStore) Delete(ctx context.Context, momentID, actorAccountID string, isAdmin bool, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	var prev momentDoc
	var decParent, decRoot bool
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		var cur momentDoc
		if err := col.FindOne(txCtx, datastore.Eq("momentId", momentID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		prev = cur
		cur.Status = api.StatusArchived
		cur.UpdatedAt = now
		cur.DeletedAt = &now

		removedCol := ds.Collection(colRemovedMoments)
		if _, err := removedCol.ReplaceOne(txCtx, datastore.Eq("momentId", momentID), cur, true); err != nil {
			return err
		}
		if _, err := col.DeleteOne(txCtx, datastore.Eq("momentId", momentID)); err != nil {
			return err
		}

		if cur.Repost != nil {
			if cur.Repost.ParentMomentID != "" {
				res, err := col.UpdateOne(
					txCtx,
					datastore.And(datastore.Eq("momentId", cur.Repost.ParentMomentID), datastore.Gt("repostCount", int64(0))),
					datastore.NewMutation().Inc("repostCount", int64(-1)),
					false,
				)
				if err != nil {
					return err
				}
				decParent = res.Modified > 0
			}
			if cur.Repost.RootMomentID != "" && cur.Repost.RootMomentID != cur.Repost.ParentMomentID {
				res, err := col.UpdateOne(
					txCtx,
					datastore.And(datastore.Eq("momentId", cur.Repost.RootMomentID), datastore.Gt("repostCount", int64(0))),
					datastore.NewMutation().Inc("repostCount", int64(-1)),
					false,
				)
				if err != nil {
					return err
				}
				decRoot = res.Modified > 0
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if s.References != nil {
		detached := ds.DetachTx(ctx)
		if err := s.References.Mark(detached, "moment/"+momentID, "archived"); err != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				col := ds.Collection(colMoments)
				_, _ = col.ReplaceOne(txCtx, datastore.Eq("momentId", momentID), prev, true)
				_, _ = ds.Collection(colRemovedMoments).DeleteOne(txCtx, datastore.Eq("momentId", momentID))
				if prev.Repost != nil {
					if decParent && prev.Repost.ParentMomentID != "" {
						_, _ = col.UpdateOne(txCtx, datastore.Eq("momentId", prev.Repost.ParentMomentID), datastore.NewMutation().Inc("repostCount", int64(1)), false)
					}
					if decRoot && prev.Repost.RootMomentID != "" && prev.Repost.RootMomentID != prev.Repost.ParentMomentID {
						_, _ = col.UpdateOne(txCtx, datastore.Eq("momentId", prev.Repost.RootMomentID), datastore.NewMutation().Inc("repostCount", int64(1)), false)
					}
				}
				return nil
			})
			return err
		}
	}
	return nil
}

func (s *MomentStore) GetByID(ctx context.Context, momentID string) (api.Moment, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.Moment{}, false, err
	}
	var doc momentDoc
	err = ds.Collection(colMoments).FindOne(ctx, datastore.Eq("momentId", momentID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Moment{}, false, nil
	}
	if err != nil {
		return api.Moment{}, false, err
	}
	return toAPIMoment(doc), true, nil
}

func (s *MomentStore) BatchGetByIDs(ctx context.Context, momentIDs []string) (map[string]api.Moment, error) {
	out := make(map[string]api.Moment, len(momentIDs))
	if len(momentIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []momentDoc
	if err := ds.Collection(colMoments).Find(ctx, datastore.In("momentId", momentIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, doc := range docs {
		out[doc.MomentID] = toAPIMoment(doc)
	}
	return out, nil
}

func (s *MomentStore) ListPublic(ctx context.Context, q api.PublicListQuery) ([]api.Moment, bool, error) {
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
	}
	if q.Topic != "" {
		clauses = append(clauses, datastore.Eq("topics", q.Topic))
	}
	if q.Kind != "" {
		clauses = append(clauses, datastore.Eq("kind", q.Kind))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
		clauses = append(clauses, datastore.Or(
			datastore.Eq("ageRating", ""),
			datastore.Eq("ageRating", "all"),
			datastore.Exists("ageRating", false),
		))
	}
	if len(q.ExcludedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.ExcludedAuthors))
	}
	if len(q.ExcludedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.ExcludedTagIDs))
	}
	if q.HasCursor {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("createdAt", q.BeforeTime),
			datastore.And(
				datastore.Eq("createdAt", q.BeforeTime),
				datastore.Lt("momentId", q.BeforeID),
			),
		))
	}
	var docs []momentDoc
	if err := ds.Collection(colMoments).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("momentId")},
			Limit: int64(limit) + 1,
		},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	out := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIMoment(d))
	}
	return out, hasMore, nil
}

func (s *MomentStore) SetLike(ctx context.Context, momentID, viewerAccountID string, now int64) (api.LikeResult, error) {
	ds, err := s.store()
	if err != nil {
		return api.LikeResult{}, err
	}
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}

	// Cross-domain visibility check runs outside local datastore transaction.
	var preDoc momentDoc
	if err := ds.Collection(colMoments).FindOne(ctx, datastore.Eq("momentId", momentID), datastore.FindOneOptions{}, &preDoc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.LikeResult{}, api.ErrNotFound
		}
		return api.LikeResult{}, err
	}
	allowed, _, visErr := s.Visibility.CanView(ctx, viewerAccountID, toAPIMoment(preDoc), false)
	if visErr != nil {
		return api.LikeResult{}, visErr
	}
	if !allowed {
		return api.LikeResult{}, api.ErrForbidden
	}

	var res api.LikeResult
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		var cur momentDoc
		if err := col.FindOne(txCtx, datastore.Eq("momentId", momentID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		upRes, upErr := ds.Collection(colMomentVotes).UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("momentId", momentID),
				datastore.Eq("accountId", viewerAccountID),
			),
			datastore.NewMutation().
				SetOnInsert("momentId", momentID).
				SetOnInsert("accountId", viewerAccountID).
				SetOnInsert("createdAt", now),
			true,
		)
		if upErr != nil {
			return upErr
		}
		if upRes.Upserted == 0 {
			res = api.LikeResult{Liked: true, LikeCount: cur.LikeCount}
			return nil
		}
		var updated struct {
			LikeCount int64 `store:"likeCount"`
		}
		if err := col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("momentId", momentID),
			datastore.NewMutation().Inc("likeCount", int64(1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true, Projection: []string{"likeCount"}},
			&updated,
		); err != nil {
			return err
		}
		res = api.LikeResult{Liked: true, LikeCount: updated.LikeCount}
		return nil
	})
	return res, err
}

func (s *MomentStore) RemoveLike(ctx context.Context, momentID, viewerAccountID string) (api.LikeResult, error) {
	ds, err := s.store()
	if err != nil {
		return api.LikeResult{}, err
	}
	var res api.LikeResult
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		var cur momentDoc
		if err := col.FindOne(txCtx, datastore.Eq("momentId", momentID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		deleted, err := ds.Collection(colMomentVotes).DeleteOne(txCtx, datastore.And(
			datastore.Eq("momentId", momentID),
			datastore.Eq("accountId", viewerAccountID),
		))
		if err != nil {
			return err
		}
		if deleted == 0 {
			res = api.LikeResult{Liked: false, LikeCount: cur.LikeCount}
			return nil
		}
		var updated struct {
			LikeCount int64 `store:"likeCount"`
		}
		err = col.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("momentId", momentID), datastore.Gt("likeCount", int64(0))),
			datastore.NewMutation().Inc("likeCount", int64(-1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true, Projection: []string{"likeCount"}},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			if _, clampErr := col.UpdateOne(txCtx, datastore.Eq("momentId", momentID), datastore.NewMutation().Set("likeCount", int64(0)), false); clampErr != nil {
				return clampErr
			}
			res = api.LikeResult{Liked: false, LikeCount: 0}
			return nil
		}
		if err != nil {
			return err
		}
		res = api.LikeResult{Liked: false, LikeCount: updated.LikeCount}
		return nil
	})
	return res, err
}

func (s *MomentStore) BatchViewerLikes(ctx context.Context, viewerAccountID string, momentIDs []string) (map[string]bool, error) {
	out := make(map[string]bool, len(momentIDs))
	if viewerAccountID == "" || len(momentIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		MomentID string `store:"momentId"`
	}
	if err := ds.Collection(colMomentVotes).Find(
		ctx,
		datastore.And(
			datastore.Eq("accountId", viewerAccountID),
			datastore.In("momentId", momentIDs),
		),
		datastore.FindOptions{Projection: []string{"momentId"}},
		&rows,
	); err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.MomentID] = true
	}
	return out, nil
}

func (s *MomentStore) ListPending(ctx context.Context, page, pageSize int) ([]api.Moment, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	col := ds.Collection(colMoments)
	filter := datastore.Eq("status", api.StatusPending)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Moment{}, 0, nil
	}
	var docs []momentDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("momentId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIMoment(d))
	}
	return out, total, nil
}

func (s *MomentStore) Approve(ctx context.Context, in api.ApproveInput) (api.Moment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Moment{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	var cur momentDoc
	var updated momentDoc
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		if err := col.FindOne(txCtx, datastore.Eq("momentId", in.MomentID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.Status == api.StatusPublished {
			return api.ErrAlreadyPublished
		}
		if cur.Status == api.StatusArchived {
			return api.ErrNotFound
		}
		mut := datastore.NewMutation().
			Set("status", api.StatusPublished).
			Set("updatedAt", now).
			Unset("rejectReason")
		if in.AgeRating != nil {
			mut = mut.Set("ageRating", *in.AgeRating)
		}
		if in.YouthPoolApproved != nil {
			mut = mut.Set("youthPoolApproved", *in.YouthPoolApproved)
		}
		return col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("momentId", in.MomentID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Moment{}, err
	}
	if s.References != nil {
		detached := ds.DetachTx(ctx)
		if err := s.References.Mark(detached, "moment/"+in.MomentID, "approved"); err != nil {
			_, _ = ds.Collection(colMoments).ReplaceOne(detached, datastore.Eq("momentId", in.MomentID), cur, false)
			return api.Moment{}, err
		}
	}
	return toAPIMoment(updated), nil
}

func (s *MomentStore) Reject(ctx context.Context, in api.RejectInput) (api.Moment, error) {
	ds, err := s.store()
	if err != nil {
		return api.Moment{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	col := ds.Collection(colMoments)
	var cur momentDoc
	if err := col.FindOne(ctx, datastore.Eq("momentId", in.MomentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Moment{}, api.ErrNotFound
		}
		return api.Moment{}, err
	}
	if cur.Status == api.StatusPublished {
		return api.Moment{}, api.ErrAlreadyPublished
	}
	if cur.Status == api.StatusArchived {
		return api.Moment{}, api.ErrNotFound
	}
	var updated momentDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("momentId", in.MomentID), datastore.Eq("status", api.StatusPending)),
		datastore.NewMutation().
			Set("status", api.StatusRejected).
			Set("rejectReason", in.Reason).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Moment{}, api.ErrAlreadyPublished
	}
	if err != nil {
		return api.Moment{}, err
	}
	return toAPIMoment(updated), nil
}

// CursorByAuthors implements api.MomentAuthorFeed (moments.author-feed@1.0.0),
// scanning author moments sorted by (createdAt DESC, momentId DESC) while uniformly
// enforcing fine-grained visibility and blocking checks for viewerAccountID.
func (s *MomentStore) CursorByAuthors(ctx context.Context, viewerAccountID string, authorAccountIDs []string, beforeTime int64, beforeID string, limit int) ([]api.MomentFeedItem, bool, error) {
	if len(authorAccountIDs) == 0 || limit <= 0 {
		return []api.MomentFeedItem{}, false, nil
	}
	if limit > 100 {
		limit = 100
	}
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	col := ds.Collection(colMoments)

	curTime := beforeTime
	curID := strings.TrimSpace(beforeID)
	hasCursor := curTime > 0 || curID != ""

	batchSize := limit * 2
	if batchSize < limit+1 {
		batchSize = limit + 1
	}
	if batchSize > 200 {
		batchSize = 200
	}

	visible := make([]api.MomentFeedItem, 0, limit+1)
	const maxRounds = 8
	moreInDB := false

	for round := 0; round < maxRounds && len(visible) <= limit; round++ {
		clauses := []datastore.Filter{
			datastore.In("authorAccountId", authorAccountIDs),
			datastore.Eq("status", api.StatusPublished),
		}
		if hasCursor {
			switch {
			case curTime > 0 && curID != "":
				clauses = append(clauses, datastore.Or(
					datastore.Lt("createdAt", curTime),
					datastore.And(
						datastore.Eq("createdAt", curTime),
						datastore.Lt("momentId", curID),
					),
				))
			case curTime > 0:
				clauses = append(clauses, datastore.Lt("createdAt", curTime))
			default:
				clauses = append(clauses, datastore.Lt("momentId", curID))
			}
		}

		var docs []momentDoc
		if err := col.Find(
			ctx,
			datastore.And(clauses...),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("momentId")},
				Limit: int64(batchSize) + 1,
			},
			&docs,
		); err != nil {
			return nil, false, err
		}
		moreInDB = len(docs) > batchSize
		if moreInDB {
			docs = docs[:batchSize]
		}
		if len(docs) == 0 {
			moreInDB = false
			break
		}
		for _, d := range docs {
			curTime = d.CreatedAt
			curID = d.MomentID
			hasCursor = true

			m := toAPIMoment(d)
			allowed, _, visErr := s.Visibility.CanView(ctx, viewerAccountID, m, false)
			if visErr != nil {
				return nil, false, visErr
			}
			if !allowed {
				continue
			}
			visible = append(visible, api.MomentFeedItem{
				MomentID:        m.MomentID,
				AuthorAccountID: m.AuthorAccountID,
				AuthorUID:       m.AuthorUID,
				Kind:            m.Kind,
				Title:           m.Title,
				Body:            m.Body,
				CoverURL:        firstMediaImageKey(m.Media),
				MediaCount:      len(m.Media),
				Visibility:      m.Visibility,
				RepostCount:     m.RepostCount,
				CommentCount:    m.CommentCount,
				CreatedAt:       m.CreatedAt,
			})
			if len(visible) > limit {
				break
			}
		}
		if !moreInDB {
			break
		}
	}

	hasMore := len(visible) > limit || moreInDB
	if len(visible) > limit {
		visible = visible[:limit]
	}
	return visible, hasMore, nil
}

func spaceBaseClauses(q content.SpaceQuery) []datastore.Filter {
	clauses := []datastore.Filter{
		datastore.Eq("authorAccountId", q.AuthorAccountID),
		datastore.Eq("status", api.StatusPublished),
	}
	if q.MinCreatedAt > 0 {
		clauses = append(clauses, datastore.Gte("createdAt", q.MinCreatedAt))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
		clauses = append(clauses, datastore.Or(
			datastore.Eq("ageRating", ""),
			datastore.Eq("ageRating", "all"),
			datastore.Exists("ageRating", false),
		))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("body", kw, true),
			datastore.Contains("topics", kw, true),
		))
	}
	return clauses
}

func toWorkSummary(m api.Moment) content.WorkSummary {
	return content.WorkSummary{
		Kind:            "moment",
		ID:              m.MomentID,
		Title:           m.Title,
		Summary:         truncateRunes(m.Body, 200),
		CoverURL:        firstMediaImageKey(m.Media),
		AuthorAccountID: m.AuthorAccountID,
		AuthorUID:       m.AuthorUID,
		Visibility:      m.Visibility,
		AgeRating:       m.AgeRating,
		YouthApproved:   m.YouthPoolApproved,
		Popularity:      m.LikeCount + m.RepostCount + m.CommentCount,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

func (s *MomentStore) ListSpaceWorks(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
	if q.AuthorAccountID == "" {
		return []content.WorkSummary{}, false, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	col := ds.Collection(colMoments)
	clauses := spaceBaseClauses(q)

	isPopular := strings.EqualFold(strings.TrimSpace(q.Sort), "popular")
	hasCursor := q.CursorID != "" || q.CursorTime > 0
	batchLimit := limit * 2
	if batchLimit < limit+1 {
		batchLimit = limit + 1
	}

	var docs []momentDoc
	if isPopular {
		var rolled []struct {
			MomentID     string `store:"momentId"`
			LikeCount    int64  `store:"likeCount"`
			RepostCount  int64  `store:"repostCount"`
			CommentCount int64  `store:"commentCount"`
		}
		if err := col.AggregateGroup(ctx, datastore.GroupQuery{
			Match:   datastore.And(clauses...),
			GroupBy: []string{"momentId"},
			Metrics: []datastore.GroupMetric{
				{As: "likeCount", Func: datastore.AggSum, Field: "likeCount"},
				{As: "repostCount", Func: datastore.AggSum, Field: "repostCount"},
				{As: "commentCount", Func: datastore.AggSum, Field: "commentCount"},
			},
		}, &rolled); err != nil {
			return nil, false, err
		}
		type scoredMoment struct {
			id  string
			pop int64
		}
		scored := make([]scoredMoment, 0, len(rolled))
		for _, r := range rolled {
			if r.MomentID == "" {
				continue
			}
			pop := r.LikeCount + r.RepostCount + r.CommentCount
			if hasCursor {
				if pop > q.CursorTime || (pop == q.CursorTime && r.MomentID >= q.CursorID) {
					continue
				}
			}
			scored = append(scored, scoredMoment{id: r.MomentID, pop: pop})
		}
		slices.SortFunc(scored, func(a, b scoredMoment) int {
			if a.pop != b.pop {
				if a.pop > b.pop {
					return -1
				}
				return 1
			}
			return strings.Compare(b.id, a.id)
		})
		if len(scored) > batchLimit+1 {
			scored = scored[:batchLimit+1]
		}
		if len(scored) > 0 {
			ids := make([]string, len(scored))
			for i, sc := range scored {
				ids[i] = sc.id
			}
			var fetched []momentDoc
			if err := col.Find(ctx, datastore.In("momentId", ids), datastore.FindOptions{}, &fetched); err != nil {
				return nil, false, err
			}
			byID := make(map[string]momentDoc, len(fetched))
			for _, f := range fetched {
				byID[f.MomentID] = f
			}
			docs = make([]momentDoc, 0, len(scored))
			for _, sc := range scored {
				if d, ok := byID[sc.id]; ok {
					docs = append(docs, d)
				}
			}
		}
	} else {
		if hasCursor {
			clauses = append(clauses, datastore.Or(
				datastore.Lt("createdAt", q.CursorTime),
				datastore.And(
					datastore.Eq("createdAt", q.CursorTime),
					datastore.Lt("momentId", q.CursorID),
				),
			))
		}
		if err := col.Find(
			ctx,
			datastore.And(clauses...),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("momentId")},
				Limit: int64(batchLimit) + 1,
			},
			&docs,
		); err != nil {
			return nil, false, err
		}
	}

	moreFromDB := len(docs) > batchLimit
	if moreFromDB {
		docs = docs[:batchLimit]
	}
	out := make([]content.WorkSummary, 0, limit+1)
	for _, d := range docs {
		m := toAPIMoment(d)
		allowed, _, visErr := s.Visibility.CanView(ctx, q.ViewerAccountID, m, false)
		if visErr != nil {
			return nil, false, visErr
		}
		if !allowed {
			continue
		}
		out = append(out, toWorkSummary(m))
		if len(out) > limit {
			break
		}
	}
	hasMore := len(out) > limit || moreFromDB
	if len(out) > limit {
		out = out[:limit]
	}
	return out, hasMore, nil
}

func (s *MomentStore) CountSpaceWorks(ctx context.Context, q content.SpaceQuery) (int64, error) {
	if q.AuthorAccountID == "" {
		return 0, nil
	}
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	col := ds.Collection(colMoments)
	clauses := spaceBaseClauses(q)

	if q.ViewerAccountID != "" && q.ViewerAccountID == q.AuthorAccountID {
		return col.Count(ctx, datastore.And(clauses...))
	}
	if q.ViewerAccountID == "" {
		clauses = append(clauses, datastore.Eq("visibility", api.VisibilityPublic))
		return col.Count(ctx, datastore.And(clauses...))
	}

	// Authenticated non-owner: scan visibility metadata bounded by author's works.
	var docs []momentDoc
	if err := col.Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Projection: []string{
				"momentId",
				"authorAccountId",
				"authorUid",
				"visibility",
				"allowedGroupIds",
				"requiredTierId",
				"isTrialPreview",
				"status",
			},
		},
		&docs,
	); err != nil {
		return 0, err
	}
	var count int64
	for _, d := range docs {
		allowed, _, visErr := s.Visibility.CanView(ctx, q.ViewerAccountID, toAPIMoment(d), false)
		if visErr != nil {
			return 0, visErr
		}
		if allowed {
			count++
		}
	}
	return count, nil
}

func (s *MomentStore) ResolveSpaceWorks(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.WorkSummary, error) {
	out := make(map[string]content.WorkSummary, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	byID, err := s.BatchGetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		m, ok := byID[id]
		if !ok || m.Status != api.StatusPublished {
			continue
		}
		allowed, _, visErr := s.Visibility.CanView(ctx, viewerAccountID, m, false)
		if visErr != nil {
			return nil, visErr
		}
		if !allowed {
			continue
		}
		out[id] = toWorkSummary(m)
	}
	return out, nil
}

// ListMomentsByTagIDs lists public published moments tagged with any of q.TagIDs for tags.content-sources@1.
func (s *MomentStore) ListMomentsByTagIDs(ctx context.Context, q content.TagContentQuery) ([]api.Moment, bool, error) {
	if len(q.TagIDs) == 0 {
		return []api.Moment{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.In("tagIds", q.TagIDs),
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
		clauses = append(clauses, datastore.Or(
			datastore.Eq("ageRating", ""),
			datastore.Eq("ageRating", "all"),
			datastore.Exists("ageRating", false),
		))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.BlockedAuthors))
	}
	if len(q.BlockedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTagIDs))
	}
	if q.HasCursor && q.BeforeTime > 0 {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("createdAt", q.BeforeTime),
			datastore.And(
				datastore.Eq("createdAt", q.BeforeTime),
				datastore.Lt("momentId", q.BeforeID),
			),
		))
	}
	sortSpec := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("momentId")}
	if q.Sort == "hot" {
		sortSpec = []datastore.SortField{
			datastore.Desc("likeCount"),
			datastore.Desc("repostCount"),
			datastore.Desc("commentCount"),
			datastore.Desc("createdAt"),
			datastore.Desc("momentId"),
		}
	}
	var docs []momentDoc
	if err := ds.Collection(colMoments).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  sortSpec,
			Limit: int64(limit) + 1,
		},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	out := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIMoment(d))
	}
	return out, hasMore, nil
}

// CountMomentsByTagIDs counts public published moments tagged with any of tagIDs for tags.content-sources@1.
func (s *MomentStore) CountMomentsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	return ds.Collection(colMoments).Count(ctx, datastore.And(
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.In("tagIds", tagIDs),
	))
}

// ExportAccountData serializes the user's authored moments and likes for dataexport.sources@1.
func (s *MomentStore) ExportAccountData(ctx context.Context, accountID string) ([]byte, error) {
	if accountID == "" {
		return []byte("{}"), nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []momentDoc
	if err := ds.Collection(colMoments).Find(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: 5000,
		},
		&docs,
	); err != nil {
		return nil, err
	}
	moments := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		moments = append(moments, toAPIMoment(d))
	}

	var votes []voteDoc
	if err := ds.Collection(colMomentVotes).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: 5000,
		},
		&votes,
	); err != nil {
		return nil, err
	}

	type exportedVote struct {
		MomentID  string `json:"momentId"`
		CreatedAt int64  `json:"createdAt"`
	}
	ev := make([]exportedVote, 0, len(votes))
	for _, v := range votes {
		ev = append(ev, exportedVote{MomentID: v.MomentID, CreatedAt: v.CreatedAt})
	}
	return json.Marshal(struct {
		Moments []api.Moment   `json:"moments"`
		Likes   []exportedVote `json:"likes"`
	}{
		Moments: moments,
		Likes:   ev,
	})
}

// AnonymizeAccount removes private, pending, rejected, and draft moments authored by accountID
// upon account anonymization (accounts.cleanup@1).
func (s *MomentStore) AnonymizeAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	filter := datastore.And(
		datastore.Eq("authorAccountId", accountID),
		datastore.Or(
			datastore.Eq("visibility", api.VisibilityPrivate),
			datastore.In("status", []string{api.StatusPending, api.StatusRejected, "draft"}),
		),
	)
	var ids []string
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colMoments)
		var rows []struct {
			MomentID string `store:"momentId"`
		}
		if err := col.Find(txCtx, filter, datastore.FindOptions{Projection: []string{"momentId"}}, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.MomentID != "" {
				ids = append(ids, row.MomentID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		_, err := col.DeleteMany(txCtx, datastore.In("momentId", ids))
		return err
	})
	if err != nil {
		return err
	}
	if s.References != nil && len(ids) > 0 {
		detached := ds.DetachTx(ctx)
		for _, id := range ids {
			if err := s.References.Mark(detached, "moment/"+id, "archived"); err != nil {
				return err
			}
		}
	}
	return nil
}

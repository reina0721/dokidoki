package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/visibility"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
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

// MomentStore owns MongoDB persistence for community-moments, removed-moments, and moment-votes.
type MomentStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
	AssetMeta  AssetMetadataReader
	Visibility visibility.Checker
}

type mediaAnchorDoc struct {
	AnchorID  string         `bson:"anchorId"`
	X         float64        `bson:"x"`
	Y         float64        `bson:"y"`
	Kind      string         `bson:"kind"`
	TargetUID int64          `bson:"targetUid,omitempty"`
	Label     string         `bson:"label,omitempty"`
	RefID     string         `bson:"refId,omitempty"`
	Metadata  map[string]any `bson:"metadata,omitempty"`
}

type mediaItemDoc struct {
	MediaID        string           `bson:"mediaId"`
	Kind           string           `bson:"kind"`
	ImageKey       string           `bson:"imageKey"`
	MotionVideoKey string           `bson:"motionVideoKey,omitempty"`
	Width          int              `bson:"width,omitempty"`
	Height         int              `bson:"height,omitempty"`
	AspectRatio    float64          `bson:"aspectRatio,omitempty"`
	BlurHash       string           `bson:"blurhash,omitempty"`
	Anchors        []mediaAnchorDoc `bson:"anchors,omitempty"`
}

type poiDoc struct {
	Name    string  `bson:"name"`
	Address string  `bson:"address,omitempty"`
	Lat     float64 `bson:"lat"`
	Lng     float64 `bson:"lng"`
}

type attachmentDoc struct {
	Kind  string  `bson:"kind"`
	RefID string  `bson:"refId,omitempty"`
	POI   *poiDoc `bson:"poi,omitempty"`
}

type repostDoc struct {
	Mode           string `bson:"mode"`
	ParentMomentID string `bson:"parentMomentId"`
	RootMomentID   string `bson:"rootMomentId"`
}

type commentPolicyDoc struct {
	Mode          string `bson:"mode"`
	MinFollowDays int    `bson:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `bson:"countryCode,omitempty"`
	RegionName  string `bson:"regionName,omitempty"`
}

type momentDoc struct {
	MomentID          string           `bson:"momentId"`
	AuthorAccountID   string           `bson:"authorAccountId"`
	AuthorUID         int64            `bson:"authorUid"`
	Kind              string           `bson:"kind"`
	Title             string           `bson:"title,omitempty"`
	Body              string           `bson:"body,omitempty"`
	Topics            []string         `bson:"topics,omitempty"`
	Media             []mediaItemDoc   `bson:"media,omitempty"`
	Attachments       []attachmentDoc  `bson:"attachments,omitempty"`
	Repost            *repostDoc       `bson:"repost,omitempty"`
	Visibility        string           `bson:"visibility"`
	AllowedGroupIDs   []string         `bson:"allowedGroupIds,omitempty"`
	Status            string           `bson:"status"`
	RejectReason      string           `bson:"rejectReason,omitempty"`
	AgeRating         string           `bson:"ageRating,omitempty"`
	YouthPoolApproved bool             `bson:"youthPoolApproved"`
	CommentPolicy     commentPolicyDoc `bson:"commentPolicy"`
	IPRegion          *ipRegionDoc     `bson:"ipRegion,omitempty"`
	RepostCount       int64            `bson:"repostCount"`
	LikeCount         int64            `bson:"likeCount"`
	CommentCount      int64            `bson:"commentCount"`
	CreatedAt         int64            `bson:"createdAt"`
	UpdatedAt         int64            `bson:"updatedAt"`
	DeletedAt         *int64           `bson:"deletedAt,omitempty"`
}

type voteDoc struct {
	MomentID  string `bson:"momentId"`
	AccountID string `bson:"accountId"`
	CreatedAt int64  `bson:"createdAt"`
}

func (s *MomentStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("moments database unavailable")
	}
	return db, nil
}

func (s *MomentStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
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
		MomentID:          d.MomentID,
		AuthorAccountID:   d.AuthorAccountID,
		AuthorUID:         d.AuthorUID,
		Kind:              d.Kind,
		Title:             d.Title,
		Body:              d.Body,
		Topics:            topics,
		Media:             media,
		Attachments:       attachments,
		Repost:            repost,
		Visibility:        vis,
		AllowedGroupIDs:   allowedGroups,
		Status:            status,
		RejectReason:      d.RejectReason,
		AgeRating:         ageRating,
		YouthPoolApproved: d.YouthPoolApproved,
		CommentPolicy:     api.CommentPolicy{Mode: cpMode, MinFollowDays: d.CommentPolicy.MinFollowDays},
		IPRegion:          ipRegion,
		RepostCount:       d.RepostCount,
		LikeCount:         d.LikeCount,
		CommentCount:      d.CommentCount,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		DeletedAt:         d.DeletedAt,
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

func (s *MomentStore) attachMediaRefs(tx context.Context, owner, momentID string, media []mediaItemDoc) error {
	if s.References == nil {
		return nil
	}
	entity := "moment/" + momentID
	for i, m := range media {
		idx := strconv.Itoa(i)
		if m.ImageKey != "" {
			if err := s.References.Attach(tx, owner, "moment-image", entity, "media/"+idx+"/image", m.ImageKey); err != nil {
				return err
			}
		}
		if m.Kind == api.MediaKindLivePhoto && m.MotionVideoKey != "" {
			if err := s.References.Attach(tx, owner, "moment-live-video", entity, "media/"+idx+"/motion", m.MotionVideoKey); err != nil {
				return err
			}
		}
	}
	return nil
}

// Create persists a new moment (short, note, fast repost, or quote repost) atomically
// with media asset references and parent/root repost counter increments.
func (s *MomentStore) Create(ctx context.Context, in api.CreateInput) (api.Moment, error) {
	db, err := s.database()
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
		MomentID:          momentID,
		AuthorAccountID:   in.AuthorAccountID,
		AuthorUID:         in.AuthorUID,
		Kind:              in.Kind,
		Title:             in.Title,
		Body:              in.Body,
		Topics:            in.Topics,
		Media:             mediaDocs,
		Attachments:       toAttachmentDocs(in.Attachments),
		Visibility:        vis,
		AllowedGroupIDs:   in.AllowedGroupIDs,
		Status:            status,
		AgeRating:         ageRating,
		YouthPoolApproved: false,
		CommentPolicy:     commentPolicyDoc{Mode: cpMode, MinFollowDays: in.CommentPolicy.MinFollowDays},
		IPRegion:          ipDoc,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		if in.Repost != nil {
			var parentDoc momentDoc
			if err := col.FindOne(tx, bson.M{"momentId": in.Repost.ParentMomentID}).Decode(&parentDoc); err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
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
			allowed, _, visErr := s.Visibility.CanView(tx, in.AuthorAccountID, parent, false)
			if visErr != nil {
				return visErr
			}
			if !allowed {
				return api.ErrRepostTargetUnavailable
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
			if _, err := col.UpdateOne(tx, bson.M{"momentId": parent.MomentID}, bson.M{"$inc": bson.M{"repostCount": int64(1)}}); err != nil {
				return err
			}
			if rootID != parent.MomentID {
				if _, err := col.UpdateOne(tx, bson.M{"momentId": rootID}, bson.M{"$inc": bson.M{"repostCount": int64(1)}}); err != nil {
					return err
				}
			}
		}

		if _, err := col.InsertOne(tx, doc); err != nil {
			return err
		}
		if err := s.attachMediaRefs(tx, in.AuthorAccountID, momentID, mediaDocs); err != nil {
			return err
		}
		if status == api.StatusPublished && s.References != nil && len(mediaDocs) > 0 {
			if err := s.References.Mark(tx, "moment/"+momentID, "approved"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Moment{}, err
	}
	return toAPIMoment(doc), nil
}

// Update modifies mutable fields on an author-owned moment inside a transaction,
// detaching removed media slots and attaching new/updated media slots.
func (s *MomentStore) Update(ctx context.Context, in api.UpdateInput) (api.Moment, error) {
	db, err := s.database()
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

	var updated momentDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		var cur momentDoc
		if err := col.FindOne(tx, bson.M{"momentId": in.MomentID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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

		set := bson.M{"updatedAt": now}
		unset := bson.M{}
		if in.Title != nil {
			set["title"] = *in.Title
		}
		if in.Body != nil {
			set["body"] = *in.Body
		}
		if in.Topics != nil {
			set["topics"] = *in.Topics
		}
		if in.Media != nil {
			set["media"] = newMediaDocs
		}
		if in.Attachments != nil {
			set["attachments"] = toAttachmentDocs(*in.Attachments)
		}
		if in.Visibility != nil {
			set["visibility"] = *in.Visibility
			if *in.Visibility != api.VisibilityGroupsOnly {
				unset["allowedGroupIds"] = ""
			}
		}
		if in.AllowedGroupIDs != nil {
			effVis := cur.Visibility
			if in.Visibility != nil {
				effVis = *in.Visibility
			}
			if effVis == api.VisibilityGroupsOnly {
				set["allowedGroupIds"] = *in.AllowedGroupIDs
			}
		}
		if in.AgeRating != nil {
			set["ageRating"] = *in.AgeRating
		}
		if in.CommentPolicy != nil {
			set["commentPolicy"] = commentPolicyDoc{
				Mode:          in.CommentPolicy.Mode,
				MinFollowDays: in.CommentPolicy.MinFollowDays,
			}
		}
		if cur.Status == api.StatusRejected {
			set["status"] = api.StatusPending
			unset["rejectReason"] = ""
		}

		update := bson.M{"$set": set}
		if len(unset) > 0 {
			update["$unset"] = unset
		}
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"momentId": in.MomentID},
			update,
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return err
		}

		if in.Media != nil && s.References != nil {
			entity := "moment/" + in.MomentID
			owner := cur.AuthorAccountID
			for i, oldItem := range cur.Media {
				idx := strconv.Itoa(i)
				if i >= len(newMediaDocs) {
					if oldItem.ImageKey != "" {
						if err := s.References.Detach(tx, owner, "moment-image", entity, "media/"+idx+"/image"); err != nil {
							return err
						}
					}
					if oldItem.MotionVideoKey != "" {
						if err := s.References.Detach(tx, owner, "moment-live-video", entity, "media/"+idx+"/motion"); err != nil {
							return err
						}
					}
					continue
				}
				if oldItem.MotionVideoKey != "" && (newMediaDocs[i].Kind != api.MediaKindLivePhoto || newMediaDocs[i].MotionVideoKey == "") {
					if err := s.References.Detach(tx, owner, "moment-live-video", entity, "media/"+idx+"/motion"); err != nil {
						return err
					}
				}
			}
			if err := s.attachMediaRefs(tx, owner, in.MomentID, newMediaDocs); err != nil {
				return err
			}
			if updated.Status == api.StatusPublished && len(newMediaDocs) > 0 {
				if err := s.References.Mark(tx, entity, "approved"); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return api.Moment{}, err
	}
	return toAPIMoment(updated), nil
}

// Delete soft-deletes a moment by archiving it into removed-moments, removing it from
// community-moments, decrementing parent/root repost counters with a non-negative floor,
// and marking asset references archived inside a single MongoDB transaction.
func (s *MomentStore) Delete(ctx context.Context, momentID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	return s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		var cur momentDoc
		if err := col.FindOne(tx, bson.M{"momentId": momentID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		cur.Status = api.StatusArchived
		cur.UpdatedAt = now
		cur.DeletedAt = &now

		removedCol := db.Collection(colRemovedMoments)
		if _, err := removedCol.ReplaceOne(
			tx,
			bson.M{"momentId": momentID},
			cur,
			options.Replace().SetUpsert(true),
		); err != nil {
			return err
		}
		if _, err := col.DeleteOne(tx, bson.M{"momentId": momentID}); err != nil {
			return err
		}

		if cur.Repost != nil {
			decPipeline := bson.A{
				bson.M{"$set": bson.M{
					"repostCount": bson.M{"$max": bson.A{int64(0), bson.M{"$subtract": bson.A{bson.M{"$ifNull": bson.A{"$repostCount", int64(0)}}, int64(1)}}}},
				}},
			}
			if cur.Repost.ParentMomentID != "" {
				if _, err := col.UpdateOne(tx, bson.M{"momentId": cur.Repost.ParentMomentID}, decPipeline); err != nil {
					return err
				}
			}
			if cur.Repost.RootMomentID != "" && cur.Repost.RootMomentID != cur.Repost.ParentMomentID {
				if _, err := col.UpdateOne(tx, bson.M{"momentId": cur.Repost.RootMomentID}, decPipeline); err != nil {
					return err
				}
			}
		}

		if s.References != nil {
			if err := s.References.Mark(tx, "moment/"+momentID, "archived"); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *MomentStore) GetByID(ctx context.Context, momentID string) (api.Moment, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Moment{}, false, err
	}
	var doc momentDoc
	err = db.Collection(colMoments).FindOne(ctx, bson.M{"momentId": momentID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(colMoments).Find(ctx, bson.M{"momentId": bson.M{"$in": momentIDs}})
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Closing cursor after batch read frees server cursor resources.
	}()
	for cur.Next(ctx) {
		var doc momentDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out[doc.MomentID] = toAPIMoment(doc)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MomentStore) ListPublic(ctx context.Context, q api.PublicListQuery) ([]api.Moment, bool, error) {
	db, err := s.database()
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
	clauses := bson.A{
		bson.M{"status": api.StatusPublished},
		bson.M{"visibility": api.VisibilityPublic},
	}
	if q.Topic != "" {
		clauses = append(clauses, bson.M{"topics": q.Topic})
	}
	if q.Kind != "" {
		clauses = append(clauses, bson.M{"kind": q.Kind})
	}
	if q.YouthOnly {
		clauses = append(clauses, bson.M{"youthPoolApproved": true})
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"ageRating": ""},
			bson.M{"ageRating": "all"},
			bson.M{"ageRating": bson.M{"$exists": false}},
		}})
	}
	if len(q.ExcludedAuthors) > 0 {
		clauses = append(clauses, bson.M{"authorAccountId": bson.M{"$nin": q.ExcludedAuthors}})
	}
	if q.HasCursor {
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"createdAt": bson.M{"$lt": q.BeforeTime}},
			bson.M{"createdAt": q.BeforeTime, "momentId": bson.M{"$lt": q.BeforeID}},
		}})
	}
	cur, err := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).Find(
		ctx,
		bson.M{"$and": clauses},
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "momentId", Value: -1}}).
			SetLimit(int64(limit)+1),
	)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		_ = cur.Close(ctx) // Closing cursor after public feed query frees server cursor resources.
	}()
	var docs []momentDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.LikeResult{}, err
	}
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	var res api.LikeResult
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		var cur momentDoc
		if err := col.FindOne(tx, bson.M{"momentId": momentID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		m := toAPIMoment(cur)
		allowed, _, visErr := s.Visibility.CanView(tx, viewerAccountID, m, false)
		if visErr != nil {
			return visErr
		}
		if !allowed {
			return api.ErrForbidden
		}
		upRes, upErr := db.Collection(colMomentVotes).UpdateOne(
			tx,
			bson.M{"momentId": momentID, "accountId": viewerAccountID},
			bson.M{"$setOnInsert": voteDoc{
				MomentID:  momentID,
				AccountID: viewerAccountID,
				CreatedAt: now,
			}},
			options.UpdateOne().SetUpsert(true),
		)
		if upErr != nil {
			return upErr
		}
		if upRes.UpsertedCount == 0 {
			res = api.LikeResult{Liked: true, LikeCount: cur.LikeCount}
			return nil
		}
		var updated struct {
			LikeCount int64 `bson:"likeCount"`
		}
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"momentId": momentID},
			bson.M{"$inc": bson.M{"likeCount": int64(1)}},
			options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"likeCount": 1}),
		).Decode(&updated); err != nil {
			return err
		}
		res = api.LikeResult{Liked: true, LikeCount: updated.LikeCount}
		return nil
	})
	return res, err
}

func (s *MomentStore) RemoveLike(ctx context.Context, momentID, viewerAccountID string) (api.LikeResult, error) {
	db, err := s.database()
	if err != nil {
		return api.LikeResult{}, err
	}
	var res api.LikeResult
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		var cur momentDoc
		if err := col.FindOne(tx, bson.M{"momentId": momentID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		delRes, err := db.Collection(colMomentVotes).DeleteOne(tx, bson.M{
			"momentId":  momentID,
			"accountId": viewerAccountID,
		})
		if err != nil {
			return err
		}
		if delRes.DeletedCount == 0 {
			res = api.LikeResult{Liked: false, LikeCount: cur.LikeCount}
			return nil
		}
		var updated struct {
			LikeCount int64 `bson:"likeCount"`
		}
		decPipeline := bson.A{
			bson.M{"$set": bson.M{
				"likeCount": bson.M{"$max": bson.A{int64(0), bson.M{"$subtract": bson.A{bson.M{"$ifNull": bson.A{"$likeCount", int64(0)}}, int64(1)}}}},
			}},
		}
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"momentId": momentID},
			decPipeline,
			options.FindOneAndUpdate().SetReturnDocument(options.After).SetProjection(bson.M{"likeCount": 1}),
		).Decode(&updated); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(colMomentVotes).Find(
		ctx,
		bson.M{"accountId": viewerAccountID, "momentId": bson.M{"$in": momentIDs}},
		options.Find().SetProjection(bson.M{"momentId": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Closing cursor after batch viewer likes read frees server cursor resources.
	}()
	for cur.Next(ctx) {
		var row struct {
			MomentID string `bson:"momentId"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out[row.MomentID] = true
	}
	return out, cur.Err()
}

func (s *MomentStore) ListPending(ctx context.Context, page, pageSize int) ([]api.Moment, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
	filter := bson.M{"status": api.StatusPending}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Moment{}, 0, nil
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "momentId", Value: -1}}).
			SetSkip(int64(page-1)*int64(pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Closing cursor after admin pending query frees server cursor resources.
	}()
	var docs []momentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIMoment(d))
	}
	return out, total, nil
}

func (s *MomentStore) Approve(ctx context.Context, in api.ApproveInput) (api.Moment, error) {
	db, err := s.database()
	if err != nil {
		return api.Moment{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	var updated momentDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		var cur momentDoc
		if err := col.FindOne(tx, bson.M{"momentId": in.MomentID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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
		set := bson.M{
			"status":    api.StatusPublished,
			"updatedAt": now,
		}
		if in.AgeRating != nil {
			set["ageRating"] = *in.AgeRating
		}
		if in.YouthPoolApproved != nil {
			set["youthPoolApproved"] = *in.YouthPoolApproved
		}
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"momentId": in.MomentID},
			bson.M{"$set": set, "$unset": bson.M{"rejectReason": ""}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return err
		}
		if s.References != nil {
			if err := s.References.Mark(tx, "moment/"+in.MomentID, "approved"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Moment{}, err
	}
	return toAPIMoment(updated), nil
}

func (s *MomentStore) Reject(ctx context.Context, in api.RejectInput) (api.Moment, error) {
	db, err := s.database()
	if err != nil {
		return api.Moment{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
	var cur momentDoc
	if err := col.FindOne(ctx, bson.M{"momentId": in.MomentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
		bson.M{"momentId": in.MomentID, "status": api.StatusPending},
		bson.M{"$set": bson.M{
			"status":       api.StatusRejected,
			"rejectReason": in.Reason,
			"updatedAt":    now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))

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
		clauses := bson.A{
			bson.M{"authorAccountId": bson.M{"$in": authorAccountIDs}},
			bson.M{"status": api.StatusPublished},
		}
		if hasCursor {
			switch {
			case curTime > 0 && curID != "":
				clauses = append(clauses, bson.M{"$or": bson.A{
					bson.M{"createdAt": bson.M{"$lt": curTime}},
					bson.M{"createdAt": curTime, "momentId": bson.M{"$lt": curID}},
				}})
			case curTime > 0:
				clauses = append(clauses, bson.M{"createdAt": bson.M{"$lt": curTime}})
			default:
				clauses = append(clauses, bson.M{"momentId": bson.M{"$lt": curID}})
			}
		}

		cur, err := col.Find(
			ctx,
			bson.M{"$and": clauses},
			options.Find().
				SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "momentId", Value: -1}}).
				SetLimit(int64(batchSize)+1),
		)
		if err != nil {
			return nil, false, err
		}
		var docs []momentDoc
		decodeErr := cur.All(ctx, &docs)
		_ = cur.Close(ctx) // Closing cursor immediately after draining batch releases server cursor resources.
		if decodeErr != nil {
			return nil, false, decodeErr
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

func spaceBaseClauses(q content.SpaceQuery) bson.A {
	clauses := bson.A{
		bson.M{"authorAccountId": q.AuthorAccountID},
		bson.M{"status": api.StatusPublished},
	}
	if q.MinCreatedAt > 0 {
		clauses = append(clauses, bson.M{"createdAt": bson.M{"$gte": q.MinCreatedAt}})
	}
	if q.YouthOnly {
		clauses = append(clauses, bson.M{"youthPoolApproved": true})
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"ageRating": ""},
			bson.M{"ageRating": "all"},
			bson.M{"ageRating": bson.M{"$exists": false}},
		}})
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		pat := bson.Regex{Pattern: regexp.QuoteMeta(kw), Options: "i"}
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"title": pat},
			bson.M{"body": pat},
			bson.M{"topics": pat},
		}})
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
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	clauses := spaceBaseClauses(q)

	isPopular := strings.EqualFold(strings.TrimSpace(q.Sort), "popular")
	hasCursor := q.CursorID != "" || q.CursorTime > 0
	batchLimit := limit * 2
	if batchLimit < limit+1 {
		batchLimit = limit + 1
	}

	var docs []momentDoc
	if isPopular {
		pipeline := bson.A{
			bson.M{"$match": bson.M{"$and": clauses}},
			bson.M{"$addFields": bson.M{
				"_popularity": bson.M{"$add": bson.A{
					bson.M{"$ifNull": bson.A{"$likeCount", int64(0)}},
					bson.M{"$ifNull": bson.A{"$repostCount", int64(0)}},
					bson.M{"$ifNull": bson.A{"$commentCount", int64(0)}},
				}},
			}},
		}
		if hasCursor {
			pipeline = append(pipeline, bson.M{"$match": bson.M{"$or": bson.A{
				bson.M{"_popularity": bson.M{"$lt": q.CursorTime}},
				bson.M{"_popularity": q.CursorTime, "momentId": bson.M{"$lt": q.CursorID}},
			}}})
		}
		pipeline = append(pipeline,
			bson.M{"$sort": bson.D{{Key: "_popularity", Value: -1}, {Key: "momentId", Value: -1}}},
			bson.M{"$limit": int64(batchLimit) + 1},
		)
		cur, err := col.Aggregate(ctx, pipeline)
		if err != nil {
			return nil, false, err
		}
		err = cur.All(ctx, &docs)
		_ = cur.Close(ctx) // Closing aggregate cursor after reading popular space works releases server cursor resources.
		if err != nil {
			return nil, false, err
		}
	} else {
		if hasCursor {
			clauses = append(clauses, bson.M{"$or": bson.A{
				bson.M{"createdAt": bson.M{"$lt": q.CursorTime}},
				bson.M{"createdAt": q.CursorTime, "momentId": bson.M{"$lt": q.CursorID}},
			}})
		}
		cur, err := col.Find(
			ctx,
			bson.M{"$and": clauses},
			options.Find().
				SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "momentId", Value: -1}}).
				SetLimit(int64(batchLimit)+1),
		)
		if err != nil {
			return nil, false, err
		}
		err = cur.All(ctx, &docs)
		_ = cur.Close(ctx) // Closing cursor after reading latest space works releases server cursor resources.
		if err != nil {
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
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	clauses := spaceBaseClauses(q)

	if q.ViewerAccountID != "" && q.ViewerAccountID == q.AuthorAccountID {
		return col.CountDocuments(ctx, bson.M{"$and": clauses})
	}
	if q.ViewerAccountID == "" {
		clauses = append(clauses, bson.M{"visibility": api.VisibilityPublic})
		return col.CountDocuments(ctx, bson.M{"$and": clauses})
	}

	// Authenticated non-owner: scan visibility metadata bounded by author's works.
	cur, err := col.Find(
		ctx,
		bson.M{"$and": clauses},
		options.Find().SetProjection(bson.M{
			"momentId":        1,
			"authorAccountId": 1,
			"authorUid":       1,
			"visibility":      1,
			"allowedGroupIds": 1,
			"status":          1,
		}),
	)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Closing cursor after counting visible space works frees server cursor resources.
	}()
	var count int64
	for cur.Next(ctx) {
		var d momentDoc
		if err := cur.Decode(&d); err != nil {
			return 0, err
		}
		allowed, _, visErr := s.Visibility.CanView(ctx, q.ViewerAccountID, toAPIMoment(d), false)
		if visErr != nil {
			return 0, visErr
		}
		if allowed {
			count++
		}
	}
	return count, cur.Err()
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

// ExportAccountData serializes the user's authored moments and likes for dataexport.sources@1.
func (s *MomentStore) ExportAccountData(ctx context.Context, accountID string) ([]byte, error) {
	if accountID == "" {
		return []byte("{}"), nil
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(colMoments).Find(
		ctx,
		bson.M{"authorAccountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(5000),
	)
	if err != nil {
		return nil, err
	}
	var docs []momentDoc
	err = cur.All(ctx, &docs)
	_ = cur.Close(ctx) // Closing cursor after exporting moments releases server cursor resources.
	if err != nil {
		return nil, err
	}
	moments := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		moments = append(moments, toAPIMoment(d))
	}

	vCur, err := db.Collection(colMomentVotes).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(5000),
	)
	if err != nil {
		return nil, err
	}
	var votes []voteDoc
	err = vCur.All(ctx, &votes)
	_ = vCur.Close(ctx) // Closing cursor after exporting moment votes releases server cursor resources.
	if err != nil {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	filter := bson.M{
		"authorAccountId": accountID,
		"$or": bson.A{
			bson.M{"visibility": api.VisibilityPrivate},
			bson.M{"status": bson.M{"$in": bson.A{api.StatusPending, api.StatusRejected, "draft"}}},
		},
	}
	return s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(colMoments, options.Collection().SetReadPreference(readpref.Primary()))
		cur, err := col.Find(tx, filter, options.Find().SetProjection(bson.M{"momentId": 1}))
		if err != nil {
			return err
		}
		var ids []string
		for cur.Next(tx) {
			var row struct {
				MomentID string `bson:"momentId"`
			}
			if err := cur.Decode(&row); err != nil {
				_ = cur.Close(tx) // Closing cursor on decode error releases server cursor resources.
				return err
			}
			if row.MomentID != "" {
				ids = append(ids, row.MomentID)
			}
		}
		curErr := cur.Err()
		_ = cur.Close(tx) // Closing cursor after collecting cleanup target IDs frees server cursor resources.
		if curErr != nil {
			return curErr
		}
		if len(ids) == 0 {
			return nil
		}
		if _, err := col.DeleteMany(tx, bson.M{"momentId": bson.M{"$in": ids}}); err != nil {
			return err
		}
		if s.References != nil {
			for _, id := range ids {
				if err := s.References.Mark(tx, "moment/"+id, "archived"); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
)

const (
	detailCacheName       = "videos-detail"
	detailCacheTTL        = 30 * time.Second
	detailCacheMaxEntries = 8192
)

type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type SearchProjection = struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}

type SearchWriter interface {
	Enabled() bool
	Publish(context.Context, SearchProjection) error
	Delete(context.Context, int64) error
}

type IndexIntents interface {
	Intent(ctx context.Context, id int64) (int64, error)
	Confirm(ctx context.Context, id, generation int64) (bool, error)
	Fence(ctx context.Context, id int64) error
	Recheck(ctx context.Context, id int64) error
}

type TagTerms interface {
	BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error)
}

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
}

type accountDirectoryHolder struct {
	dir AccountDirectory
}

type VideoStore struct {
	Store       datastore.Store
	Clock       clock.Source
	References  AssetReferences
	Index       SearchWriter
	Intents     IndexIntents
	Tags        TagTerms
	JumpPolicy  identifier.IDJumpPolicy
	detailCache hotcache.Namespace
	accounts    atomic.Value
}

func (s *VideoStore) SetAccountDirectory(dir AccountDirectory) {
	if s == nil || dir == nil {
		return
	}
	s.accounts.Store(accountDirectoryHolder{dir: dir})
}

func (s *VideoStore) ResolveAccountIDByUID(ctx context.Context, uid int64) string {
	if s == nil || uid <= 0 {
		return ""
	}
	holder, ok := s.accounts.Load().(accountDirectoryHolder)
	if !ok || holder.dir == nil {
		return ""
	}
	acc, found, err := holder.dir.ByUID(ctx, uid)
	if err != nil || !found {
		return ""
	}
	return strings.TrimSpace(acc.AccountID)
}

func authorIdentityFilter(authorAccountID string, authorUID *int64) datastore.Filter {
	if authorAccountID != "" {
		orFilters := []datastore.Filter{
			datastore.Eq("uploaderUUID", authorAccountID),
			datastore.Eq("acceptedParticipantAccountIds", authorAccountID),
		}
		if authorUID != nil {
			orFilters = append(orFilters, datastore.And(
				datastore.Or(
					datastore.Exists("uploaderUUID", false),
					datastore.Eq("uploaderUUID", ""),
				),
				datastore.Eq("uploaderId", *authorUID),
			))
		}
		return datastore.Or(orFilters...)
	}
	return datastore.Or(
		datastore.Eq("uploaderId", *authorUID),
		datastore.Eq("acceptedParticipantUids", *authorUID),
	)
}

func (s *VideoStore) nowMillis() int64 {
	return clock.Now(s.Clock).UnixMilli()
}

func (s *VideoStore) InitCache(factory hotcache.Factory) error {
	if factory == nil {
		return nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       detailCacheName,
		MaxEntries: detailCacheMaxEntries,
		DefaultTTL: detailCacheTTL,
	})
	if err != nil {
		return err
	}
	s.detailCache = ns
	return nil
}

func (s *VideoStore) invalidateCache(videoUUID string, videoID int64) {
	if s.detailCache == nil {
		return
	}
	if videoUUID != "" {
		s.detailCache.Delete("uuid:" + strings.ToLower(videoUUID))
	}
	if videoID > 0 {
		s.detailCache.Delete("id:" + strconv.FormatInt(videoID, 10))
	}
}

type chapterDoc struct {
	Title        string  `store:"title"`
	StartSeconds float64 `store:"startSeconds"`
	EndSeconds   float64 `store:"endSeconds"`
}

type partSegmentsDoc struct {
	IntroStartSeconds *float64 `store:"introStartSeconds,omitempty"`
	IntroEndSeconds   *float64 `store:"introEndSeconds,omitempty"`
	OutroStartSeconds *float64 `store:"outroStartSeconds,omitempty"`
	OutroEndSeconds   *float64 `store:"outroEndSeconds,omitempty"`
}

type videoPartDoc struct {
	PartID   int              `store:"id"`
	Title    string           `store:"videoPartTitle"`
	Link     string           `store:"link"`
	Duration float64          `store:"duration,omitempty"`
	Chapters []chapterDoc     `store:"chapters,omitempty"`
	Segments *partSegmentsDoc `store:"segments,omitempty"`
}

type commentPolicyDoc struct {
	Mode          string `store:"mode,omitempty"`
	MinFollowDays int    `store:"minFollowDays,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
}

type collaboratorDoc struct {
	AccountID   string `store:"accountId"`
	UID         int64  `store:"uid"`
	Role        string `store:"role"`
	Status      string `store:"status"`
	InvitedAt   int64  `store:"invitedAt"`
	RespondedAt int64  `store:"respondedAt,omitempty"`
}

type videoDoc struct {
	VideoUUID                     string            `store:"videoUuid"`
	VideoID                       int64             `store:"videoId,omitempty"`
	PendingReview                 bool              `store:"pendingReview"`
	Status                        string            `store:"status"`
	RejectReason                  string            `store:"rejectReason,omitempty"`
	ScheduledPublishAt            int64             `store:"scheduledPublishAt,omitempty"`
	Visibility                    string            `store:"visibility,omitempty"`
	RequiredTierID                string            `store:"requiredTierId,omitempty"`
	IsTrialPreview                bool              `store:"isTrialPreview,omitempty"`
	ContainsCommercialPromotion   bool              `store:"containsCommercialPromotion,omitempty"`
	DisclosureLabel               string            `store:"disclosureLabel,omitempty"`
	AccessPasswordHash            string            `store:"accessPasswordHash,omitempty"`
	UnlockSecret                  string            `store:"unlockSecret,omitempty"`
	AgeRating                     string            `store:"ageRating,omitempty"`
	YouthPoolApproved             bool              `store:"youthPoolApproved,omitempty"`
	CommentPolicy                 *commentPolicyDoc `store:"commentPolicy,omitempty"`
	IPRegion                      *ipRegionDoc      `store:"ipRegion,omitempty"`
	Format                        string            `store:"format,omitempty"`
	AspectWidth                   int               `store:"aspectWidth,omitempty"`
	AspectHeight                  int               `store:"aspectHeight,omitempty"`
	ExpiresAt                     int64             `store:"expiresAt,omitempty"`
	StoryArchivedAt               int64             `store:"storyArchivedAt,omitempty"`
	Collaborators                 []collaboratorDoc `store:"collaborators,omitempty"`
	AcceptedParticipantAccountIDs []string          `store:"acceptedParticipantAccountIds,omitempty"`
	AcceptedParticipantUIDs       []int64           `store:"acceptedParticipantUids,omitempty"`
	Title                         string            `store:"title"`
	Description                   string            `store:"description,omitempty"`
	Cover                         string            `store:"image,omitempty"`
	Category                      string            `store:"videoCategory,omitempty"`
	Partition                     string            `store:"partition,omitempty"`
	SubPartition                  string            `store:"subPartition,omitempty"`
	Copyright                     string            `store:"copyright,omitempty"`
	OriginalAuthor                string            `store:"originalAuthor,omitempty"`
	OriginalLink                  string            `store:"originalLink,omitempty"`
	Duration                      float64           `store:"duration"`
	TagIDs                        []int64           `store:"tagIds,omitempty"`
	Parts                         []videoPartDoc    `store:"videoPart"`
	AuthorAccountID               string            `store:"uploaderUUID"`
	AuthorUID                     int64             `store:"uploaderId"`
	WatchedCount                  int64             `store:"watchedCount"`
	UploadedAt                    int64             `store:"uploadDate"`
	UpdatedAt                     int64             `store:"editDateTime"`
}

func effectiveStatus(d videoDoc) string {
	if d.Status != "" {
		return d.Status
	}
	if d.PendingReview {
		return api.StatusPending
	}
	return api.StatusPublished
}

func effectiveVisibility(d videoDoc) string {
	if v := NormalizeVisibility(d.Visibility); v != "" {
		return v
	}
	return api.VisibilityPublic
}

func effectiveFormat(d videoDoc) string {
	if f := NormalizeFormat(d.Format); f != "" {
		return f
	}
	return api.FormatStandard
}

func effectiveAgeRating(d videoDoc) string {
	if r := NormalizeAgeRating(d.AgeRating); r != "" {
		return r
	}
	return "all"
}

func isStoryExpired(d videoDoc, now int64) bool {
	return effectiveFormat(d) == api.FormatStory && d.ExpiresAt > 0 && d.ExpiresAt <= now
}

func isSearchIndexable(d videoDoc, now int64) bool {
	return effectiveStatus(d) == api.StatusPublished &&
		d.VideoID > 0 &&
		effectiveVisibility(d) == api.VisibilityPublic &&
		!isStoryExpired(d, now)
}

func publishedStatusFilter() datastore.Filter {
	return datastore.Or(
		datastore.Eq("status", api.StatusPublished),
		datastore.And(datastore.Exists("status", false), datastore.Eq("pendingReview", false)),
		datastore.And(datastore.Eq("status", ""), datastore.Eq("pendingReview", false)),
	)
}

func publicVisibilityFilter() datastore.Filter {
	return datastore.Or(
		datastore.Exists("visibility", false),
		datastore.Eq("visibility", ""),
		datastore.Eq("visibility", api.VisibilityPublic),
	)
}

func activeStoryFilter(now int64) datastore.Filter {
	return datastore.Or(
		datastore.Ne("format", api.FormatStory),
		datastore.Gt("expiresAt", now),
	)
}

func toAPIPart(p videoPartDoc) api.VideoPart {
	out := api.VideoPart{
		PartID:   p.PartID,
		Title:    p.Title,
		Link:     p.Link,
		Duration: p.Duration,
	}
	if len(p.Chapters) > 0 {
		out.Chapters = make([]api.Chapter, 0, len(p.Chapters))
		for _, ch := range p.Chapters {
			out.Chapters = append(out.Chapters, api.Chapter{
				Title:        ch.Title,
				StartSeconds: ch.StartSeconds,
				EndSeconds:   ch.EndSeconds,
			})
		}
	}
	if p.Segments != nil {
		seg := &api.PartSegments{}
		if p.Segments.IntroStartSeconds != nil {
			v := *p.Segments.IntroStartSeconds
			seg.IntroStartSeconds = &v
		}
		if p.Segments.IntroEndSeconds != nil {
			v := *p.Segments.IntroEndSeconds
			seg.IntroEndSeconds = &v
		}
		if p.Segments.OutroStartSeconds != nil {
			v := *p.Segments.OutroStartSeconds
			seg.OutroStartSeconds = &v
		}
		if p.Segments.OutroEndSeconds != nil {
			v := *p.Segments.OutroEndSeconds
			seg.OutroEndSeconds = &v
		}
		out.Segments = seg
	}
	return out
}

func toAPIVideo(d videoDoc) api.Video {
	parts := make([]api.VideoPart, 0, len(d.Parts))
	for _, p := range d.Parts {
		parts = append(parts, toAPIPart(p))
	}
	tagIDs := d.TagIDs
	if tagIDs == nil {
		tagIDs = []int64{}
	}
	status := effectiveStatus(d)
	sc := ""
	if d.VideoID > 0 {
		sc, _ = shortcode.Encode(d.VideoID)
	}
	cp := api.CommentPolicy{Mode: api.CommentPolicyOpen}
	if d.CommentPolicy != nil && d.CommentPolicy.Mode != "" {
		cp.Mode = d.CommentPolicy.Mode
		cp.MinFollowDays = d.CommentPolicy.MinFollowDays
	}
	var ipReg *api.IPRegion
	if d.IPRegion != nil && (d.IPRegion.CountryCode != "" || d.IPRegion.RegionName != "") {
		ipReg = &api.IPRegion{
			CountryCode: d.IPRegion.CountryCode,
			RegionName:  d.IPRegion.RegionName,
		}
	}
	collabs := make([]api.Collaborator, 0, len(d.Collaborators))
	for _, c := range d.Collaborators {
		collabs = append(collabs, api.Collaborator{
			AccountID:   c.AccountID,
			UID:         c.UID,
			Role:        c.Role,
			Status:      c.Status,
			InvitedAt:   c.InvitedAt,
			RespondedAt: c.RespondedAt,
		})
	}
	accIDs := slices.Clone(d.AcceptedParticipantAccountIDs)
	if len(accIDs) == 0 && d.AuthorAccountID != "" {
		accIDs = []string{d.AuthorAccountID}
	}
	accUIDs := slices.Clone(d.AcceptedParticipantUIDs)
	if len(accUIDs) == 0 && d.AuthorUID > 0 {
		accUIDs = []int64{d.AuthorUID}
	}
	partition := d.Partition
	if partition == "" {
		partition = d.Category
	}
	return api.Video{
		VideoUUID:                     d.VideoUUID,
		VideoID:                       d.VideoID,
		ShortCode:                     sc,
		Status:                        status,
		RejectReason:                  d.RejectReason,
		ScheduledPublishAt:            d.ScheduledPublishAt,
		Visibility:                    effectiveVisibility(d),
		RequiredTierID:                d.RequiredTierID,
		IsTrialPreview:                d.IsTrialPreview,
		ContainsCommercialPromotion:   d.ContainsCommercialPromotion,
		DisclosureLabel:               d.DisclosureLabel,
		HasPassword:                   d.AccessPasswordHash != "",
		AgeRating:                     effectiveAgeRating(d),
		YouthPoolApproved:             d.YouthPoolApproved,
		CommentPolicy:                 cp,
		IPRegion:                      ipReg,
		Format:                        effectiveFormat(d),
		AspectWidth:                   d.AspectWidth,
		AspectHeight:                  d.AspectHeight,
		ExpiresAt:                     d.ExpiresAt,
		StoryArchivedAt:               d.StoryArchivedAt,
		Collaborators:                 collabs,
		AcceptedParticipantAccountIDs: accIDs,
		AcceptedParticipantUIDs:       accUIDs,
		Title:                         d.Title,
		Description:                   d.Description,
		Cover:                         d.Cover,
		Category:                      d.Category,
		Partition:                     partition,
		SubPartition:                  d.SubPartition,
		Copyright:                     d.Copyright,
		OriginalAuthor:                d.OriginalAuthor,
		OriginalLink:                  d.OriginalLink,
		Duration:                      d.Duration,
		TagIDs:                        tagIDs,
		Parts:                         parts,
		AuthorAccountID:               d.AuthorAccountID,
		AuthorUID:                     d.AuthorUID,
		WatchedCount:                  d.WatchedCount,
		UploadedAt:                    d.UploadedAt,
		UpdatedAt:                     d.UpdatedAt,
	}
}

func (s *VideoStore) requireStore() (datastore.Store, error) {
	if s.Store == nil {
		return nil, errors.New("videos datastore unavailable")
	}
	return s.Store, nil
}

func (s *VideoStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *VideoStore) allocateVideoID(ctx context.Context, st datastore.Store, specific *int64) (int64, error) {
	if specific != nil {
		id := *specific
		if id <= 0 || id > identifier.MaxVideoID {
			return 0, api.ErrInvalidVideoID
		}
		for _, colName := range []string{"videos", "removed-videos"} {
			n, err := st.Collection(colName).Count(ctx, datastore.Eq("videoId", id))
			if err != nil {
				return 0, err
			}
			if n > 0 {
				return 0, api.ErrVideoIDTaken
			}
		}
		_, err := st.EnsureSequenceAtLeast(ctx, "video", id)
		return id, err
	}
	candidate, err := st.NextSequence(ctx, "video", 1)
	if err != nil {
		return 0, err
	}
	if s.JumpPolicy != nil {
		eligible := s.JumpPolicy.NextEligible(candidate)
		if eligible > candidate {
			if eligible > identifier.MaxVideoID {
				return 0, api.ErrInvalidVideoID
			}
			if _, err := st.EnsureSequenceAtLeast(ctx, "video", eligible); err != nil {
				return 0, err
			}
			candidate = eligible
		}
	}
	return candidate, nil
}

// CreateDraft persists a new video submission bound only to its UUIDv7 videoUuid.
// When SaveAsDraft is true, it is stored as a private draft (pendingReview: false, status: "draft")
// and never enters the moderation queue until submitted.
func (s *VideoStore) CreateDraft(ctx context.Context, in api.CreateDraftInput) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	vis := NormalizeVisibility(in.Visibility)
	if vis == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	format := NormalizeFormat(in.Format)
	if format == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	ageRating := NormalizeAgeRating(in.AgeRating)
	if ageRating == "" {
		return api.Video{}, api.ErrInvalidInput
	}
	cp, cpOK := NormalizeCommentPolicy(in.CommentPolicy)
	if !cpOK {
		return api.Video{}, api.ErrInvalidInput
	}
	var passwordHash, unlockSecret string
	if vis == api.VisibilityPassword {
		if in.Password == "" && !in.SaveAsDraft {
			return api.Video{}, api.ErrInvalidInput
		}
		if in.Password != "" {
			passwordHash, err = HashAccessPassword(in.Password)
			if err != nil {
				return api.Video{}, err
			}
			unlockSecret, err = GenerateUnlockSecret()
			if err != nil {
				return api.Video{}, err
			}
		}
	}
	vidUUID, err := identifier.NewVideoUUID()
	if err != nil {
		return api.Video{}, err
	}
	parts := make([]videoPartDoc, 0, len(in.Parts))
	for i, p := range in.Parts {
		pid := p.PartID
		if pid <= 0 {
			pid = i + 1
		}
		maxDur := p.Duration
		if maxDur <= 0 {
			maxDur = in.Duration
		}
		chDocs, segDoc, vErr := ValidatePartChaptersAndSegments(p.Chapters, p.Segments, maxDur)
		if vErr != nil {
			return api.Video{}, vErr
		}
		parts = append(parts, videoPartDoc{
			PartID:   pid,
			Title:    p.Title,
			Link:     p.Link,
			Duration: p.Duration,
			Chapters: chDocs,
			Segments: segDoc,
		})
	}
	status := api.StatusPending
	pendingReview := true
	if in.SaveAsDraft {
		status = api.StatusDraft
		pendingReview = false
	}
	expiresAt := in.ExpiresAt
	if format == api.FormatStory && expiresAt <= 0 {
		expiresAt = in.Now + int64((24 * time.Hour).Milliseconds())
	}
	var ipReg *ipRegionDoc
	if in.IPRegion != nil && (in.IPRegion.CountryCode != "" || in.IPRegion.RegionName != "") {
		ipReg = &ipRegionDoc{CountryCode: in.IPRegion.CountryCode, RegionName: in.IPRegion.RegionName}
	}
	var accIDs []string
	if in.AuthorAccountID != "" {
		accIDs = []string{in.AuthorAccountID}
	}
	var accUIDs []int64
	if in.AuthorUID > 0 {
		accUIDs = []int64{in.AuthorUID}
	}
	partition := strings.TrimSpace(in.Partition)
	if partition == "" {
		partition = strings.TrimSpace(in.Category)
	}
	doc := videoDoc{
		VideoUUID:                     vidUUID,
		PendingReview:                 pendingReview,
		Status:                        status,
		ScheduledPublishAt:            in.ScheduledPublishAt,
		Visibility:                    vis,
		RequiredTierID:                strings.TrimSpace(in.RequiredTierID),
		IsTrialPreview:                in.IsTrialPreview,
		ContainsCommercialPromotion:   in.ContainsCommercialPromotion,
		DisclosureLabel:               strings.TrimSpace(in.DisclosureLabel),
		AccessPasswordHash:            passwordHash,
		UnlockSecret:                  unlockSecret,
		AgeRating:                     ageRating,
		YouthPoolApproved:             in.YouthPoolApproved,
		CommentPolicy:                 &commentPolicyDoc{Mode: cp.Mode, MinFollowDays: cp.MinFollowDays},
		IPRegion:                      ipReg,
		Format:                        format,
		AspectWidth:                   in.AspectWidth,
		AspectHeight:                  in.AspectHeight,
		ExpiresAt:                     expiresAt,
		AcceptedParticipantAccountIDs: accIDs,
		AcceptedParticipantUIDs:       accUIDs,
		Title:                         in.Title,
		Description:                   in.Description,
		Cover:                         in.Cover,
		Category:                      in.Category,
		Partition:                     partition,
		SubPartition:                  strings.TrimSpace(in.SubPartition),
		Copyright:                     in.Copyright,
		OriginalAuthor:                in.OriginalAuthor,
		OriginalLink:                  in.OriginalLink,
		Duration:                      in.Duration,
		TagIDs:                        in.TagIDs,
		Parts:                         parts,
		AuthorAccountID:               in.AuthorAccountID,
		AuthorUID:                     in.AuthorUID,
		UploadedAt:                    in.Now,
		UpdatedAt:                     in.Now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if err := st.Collection("videos").InsertOne(tx, doc); err != nil {
			return err
		}
		if s.References != nil {
			entity := "video/" + vidUUID
			owner := strconv.FormatInt(in.AuthorUID, 10)
			if in.Cover != "" {
				if err := s.References.Attach(tx, owner, "video-cover", entity, "cover", in.Cover); err != nil {
					return err
				}
			}
			for i, p := range parts {
				if p.Link != "" {
					if err := s.References.Attach(tx, owner, "video-stream", entity, "part/"+strconv.Itoa(i), p.Link); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	return toAPIVideo(doc), nil
}

// UpdateVideo allows an author to edit metadata on drafts, rejected videos (re-submitting
// them to pending review), scheduled, or published videos (reconciling search projection and cache).
func (s *VideoStore) UpdateVideo(ctx context.Context, in api.UpdateVideoInput) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, datastore.Eq("videoUuid", in.VideoUUID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		mut := datastore.NewMutation().Set("editDateTime", in.Now)
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Description != nil {
			mut = mut.Set("description", *in.Description)
		}
		if in.Cover != nil {
			mut = mut.Set("image", *in.Cover)
		}
		if in.Category != nil {
			mut = mut.Set("videoCategory", *in.Category)
			if in.Partition == nil && cur.Partition == "" {
				mut = mut.Set("partition", *in.Category)
			}
		}
		if in.Partition != nil {
			p := strings.TrimSpace(*in.Partition)
			if p == "" {
				if in.Category != nil {
					p = strings.TrimSpace(*in.Category)
				} else {
					p = cur.Category
				}
			}
			mut = mut.Set("partition", p)
		}
		if in.SubPartition != nil {
			mut = mut.Set("subPartition", strings.TrimSpace(*in.SubPartition))
		}
		if in.Copyright != nil {
			mut = mut.Set("copyright", *in.Copyright)
		}
		if in.OriginalAuthor != nil {
			mut = mut.Set("originalAuthor", *in.OriginalAuthor)
		}
		if in.OriginalLink != nil {
			mut = mut.Set("originalLink", *in.OriginalLink)
		}
		if in.Duration != nil {
			mut = mut.Set("duration", *in.Duration)
		}
		if in.TagIDs != nil {
			mut = mut.Set("tagIds", *in.TagIDs)
		}
		targetVis := effectiveVisibility(cur)
		if in.Visibility != nil {
			v := NormalizeVisibility(*in.Visibility)
			if v == "" {
				return api.ErrInvalidInput
			}
			targetVis = v
			mut = mut.Set("visibility", v)
			if v != api.VisibilityPassword {
				mut = mut.Unset("accessPasswordHash", "unlockSecret")
			}
		}
		if in.RequiredTierID != nil {
			mut = mut.Set("requiredTierId", strings.TrimSpace(*in.RequiredTierID))
		}
		if in.IsTrialPreview != nil {
			mut = mut.Set("isTrialPreview", *in.IsTrialPreview)
		}
		if in.ContainsCommercialPromotion != nil {
			mut = mut.Set("containsCommercialPromotion", *in.ContainsCommercialPromotion)
		}
		if in.DisclosureLabel != nil {
			mut = mut.Set("disclosureLabel", strings.TrimSpace(*in.DisclosureLabel))
		}
		if in.Password != nil && *in.Password != "" {
			hash, hErr := HashAccessPassword(*in.Password)
			if hErr != nil {
				return hErr
			}
			secret, sErr := GenerateUnlockSecret()
			if sErr != nil {
				return sErr
			}
			mut = mut.Set("accessPasswordHash", hash).Set("unlockSecret", secret)
		} else if targetVis == api.VisibilityPassword && cur.AccessPasswordHash == "" && effectiveStatus(cur) != api.StatusDraft {
			return api.ErrInvalidInput
		}
		if in.AgeRating != nil {
			r := NormalizeAgeRating(*in.AgeRating)
			if r == "" {
				return api.ErrInvalidInput
			}
			mut = mut.Set("ageRating", r)
		}
		if in.YouthPoolApproved != nil {
			mut = mut.Set("youthPoolApproved", *in.YouthPoolApproved)
		}
		if in.CommentPolicy != nil {
			cp, ok := NormalizeCommentPolicy(in.CommentPolicy)
			if !ok {
				return api.ErrInvalidInput
			}
			mut = mut.Set("commentPolicy", commentPolicyDoc{Mode: cp.Mode, MinFollowDays: cp.MinFollowDays})
		}
		if in.Format != nil {
			f := NormalizeFormat(*in.Format)
			if f == "" {
				return api.ErrInvalidInput
			}
			mut = mut.Set("format", f)
		}
		if in.AspectWidth != nil {
			mut = mut.Set("aspectWidth", *in.AspectWidth)
		}
		if in.AspectHeight != nil {
			mut = mut.Set("aspectHeight", *in.AspectHeight)
		}
		if in.ExpiresAt != nil {
			mut = mut.Set("expiresAt", *in.ExpiresAt)
		}
		if in.Parts != nil {
			parts := make([]videoPartDoc, 0, len(*in.Parts))
			for i, p := range *in.Parts {
				pid := p.PartID
				if pid <= 0 {
					pid = i + 1
				}
				maxDur := p.Duration
				if maxDur <= 0 {
					if in.Duration != nil {
						maxDur = *in.Duration
					} else {
						maxDur = cur.Duration
					}
				}
				chDocs, segDoc, vErr := ValidatePartChaptersAndSegments(p.Chapters, p.Segments, maxDur)
				if vErr != nil {
					return vErr
				}
				parts = append(parts, videoPartDoc{
					PartID:   pid,
					Title:    p.Title,
					Link:     p.Link,
					Duration: p.Duration,
					Chapters: chDocs,
					Segments: segDoc,
				})
			}
			mut = mut.Set("videoPart", parts)
		}
		if cur.Status == api.StatusRejected {
			mut = mut.Set("status", api.StatusPending).Set("pendingReview", true).Unset("rejectReason")
		}
		if err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", in.VideoUUID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			return err
		}
		if s.References != nil && in.Cover != nil && *in.Cover != "" {
			owner := strconv.FormatInt(cur.AuthorUID, 10)
			if err := s.References.Attach(tx, owner, "video-cover", "video/"+in.VideoUUID, "cover", *in.Cover); err != nil {
				return err
			}
		}
		if updated.VideoID > 0 && s.Intents != nil && s.Index != nil && s.Index.Enabled() {
			if err := s.Intents.Fence(tx, updated.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	s.syncSearchIndex(ctx, updated, in.Now)
	return toAPIVideo(updated), nil
}

func (s *VideoStore) syncSearchIndex(ctx context.Context, doc videoDoc, now int64) {
	if s.Index == nil || !s.Index.Enabled() || doc.VideoID <= 0 {
		return
	}
	var gen int64
	if s.Intents != nil {
		gen, _ = s.Intents.Intent(ctx, doc.VideoID)
	}
	var err error
	if isSearchIndexable(doc, now) {
		err = s.Index.Publish(ctx, s.buildProjection(ctx, doc))
	} else {
		err = s.Index.Delete(ctx, doc.VideoID)
	}
	if err == nil && s.Intents != nil && gen > 0 {
		_, _ = s.Intents.Confirm(ctx, doc.VideoID, gen)
	}
}

// ApproveDraft allocates the sequential public videoId inside the approval transaction
// and transitions the submission to published (or scheduled when scheduledPublishAt > now).
func (s *VideoStore) ApproveDraft(ctx context.Context, in api.ApproveInput) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	var updated videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		var cur videoDoc
		if err := col.FindOne(tx, datastore.Eq("videoUuid", in.VideoUUID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		curSt := effectiveStatus(cur)
		if curSt == api.StatusPublished || curSt == api.StatusScheduled {
			return api.ErrAlreadyPublished
		}
		if curSt == api.StatusDraft {
			return api.ErrInvalidState
		}
		vidID := cur.VideoID
		if vidID <= 0 {
			allocated, err := s.allocateVideoID(tx, st, in.AssignVideoID)
			if err != nil {
				return err
			}
			vidID = allocated
		}
		targetStatus := api.StatusPublished
		mut := datastore.NewMutation().
			Set("videoId", vidID).
			Set("pendingReview", false).
			Set("status", targetStatus).
			Set("editDateTime", in.Now).
			Unset("rejectReason")
		if cur.ScheduledPublishAt > in.Now {
			targetStatus = api.StatusScheduled
			mut = datastore.NewMutation().
				Set("videoId", vidID).
				Set("pendingReview", false).
				Set("status", targetStatus).
				Set("editDateTime", in.Now).
				Unset("rejectReason")
		} else if cur.ScheduledPublishAt > 0 {
			mut = mut.Unset("scheduledPublishAt")
		}
		err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("videoUuid", in.VideoUUID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.ErrVideoIDTaken
		}
		if err != nil {
			return err
		}
		if s.References != nil {
			if err := s.References.Mark(tx, "video/"+in.VideoUUID, "approved"); err != nil {
				return err
			}
		}
		if targetStatus == api.StatusPublished && s.Intents != nil && s.Index != nil && s.Index.Enabled() && isSearchIndexable(updated, in.Now) {
			if err := s.Intents.Fence(tx, vidID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	if isSearchIndexable(updated, in.Now) {
		s.syncSearchIndex(ctx, updated, in.Now)
	}
	return toAPIVideo(updated), nil
}

// RejectDraft marks a pending draft as rejected with a moderation reason so the author
// can inspect, edit, and resubmit it.
func (s *VideoStore) RejectDraft(ctx context.Context, in api.RejectInput) (api.Video, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Video{}, err
	}
	col := st.Collection("videos")
	var cur videoDoc
	if err := col.FindOne(ctx, datastore.Eq("videoUuid", in.VideoUUID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Video{}, api.ErrNotFound
		}
		return api.Video{}, err
	}
	curSt := effectiveStatus(cur)
	if curSt == api.StatusPublished || curSt == api.StatusScheduled {
		return api.Video{}, api.ErrAlreadyPublished
	}
	if curSt == api.StatusDraft {
		return api.Video{}, api.ErrInvalidState
	}
	var updated videoDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("videoUuid", in.VideoUUID), datastore.Eq("pendingReview", true)),
		datastore.NewMutation().
			Set("status", api.StatusRejected).
			Set("rejectReason", in.Reason).
			Set("editDateTime", in.Now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Video{}, api.ErrAlreadyPublished
	}
	if err != nil {
		return api.Video{}, err
	}
	s.invalidateCache(updated.VideoUUID, updated.VideoID)
	return toAPIVideo(updated), nil
}

func (s *VideoStore) buildProjection(ctx context.Context, d videoDoc) SearchProjection {
	marshal := func(v any) json.RawMessage {
		b, _ := json.Marshal(v)
		return b
	}
	tagTerms := make([]string, 0, len(d.TagIDs)*2)
	if len(d.TagIDs) > 0 && s.Tags != nil {
		if byID, err := s.Tags.BatchTermsByIDs(ctx, d.TagIDs); err == nil {
			seen := make(map[string]struct{})
			for _, id := range d.TagIDs {
				for _, term := range byID[id] {
					if term == "" {
						continue
					}
					if _, dup := seen[term]; !dup {
						seen[term] = struct{}{}
						tagTerms = append(tagTerms, term)
					}
				}
			}
		}
	}
	return SearchProjection{
		VideoID:     d.VideoID,
		Title:       marshal(d.Title),
		Description: marshal(d.Description),
		Category:    marshal(d.Category),
		Tags:        marshal(tagTerms),
	}
}

func (s *VideoStore) DeleteByUUID(ctx context.Context, videoUUID, actorAccountID string, isAdmin bool, now int64) (int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	var removed videoDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := st.Collection("videos")
		if err := col.FindOne(tx, datastore.Eq("videoUuid", videoUUID), datastore.FindOneOptions{}, &removed); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && removed.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		removed.UpdatedAt = now
		if err := st.Collection("removed-videos").InsertOne(tx, removed); err != nil {
			return err
		}
		if _, err := col.DeleteOne(tx, datastore.Eq("videoUuid", videoUUID)); err != nil {
			return err
		}
		if s.References != nil {
			_ = s.References.Mark(tx, "video/"+videoUUID, "archived") // Archival reference mark is best-effort during delete transaction.
		}
		if s.Intents != nil && s.Index != nil && s.Index.Enabled() && removed.VideoID > 0 {
			if err := s.Intents.Fence(tx, removed.VideoID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateCache(removed.VideoUUID, removed.VideoID)
	if s.Index != nil && s.Index.Enabled() && removed.VideoID > 0 {
		var gen int64
		if s.Intents != nil {
			gen, _ = s.Intents.Intent(ctx, removed.VideoID)
		}
		if err := s.Index.Delete(ctx, removed.VideoID); err == nil && s.Intents != nil && gen > 0 {
			_, _ = s.Intents.Confirm(ctx, removed.VideoID, gen)
		}
	}
	return removed.VideoID, nil
}

func parseVideoRefFilter(ref string) (filter datastore.Filter, cacheKey string, ok bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return datastore.Filter{}, "", false
	}
	if strings.HasPrefix(ref, shortcode.Prefix) {
		id, err := shortcode.Decode(ref)
		if err != nil {
			return datastore.Filter{}, "", false
		}
		return datastore.Eq("videoId", id), "id:" + strconv.FormatInt(id, 10), true
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil && id > 0 {
		return datastore.Eq("videoId", id), "id:" + strconv.FormatInt(id, 10), true
	}
	if len(ref) == 36 && strings.Count(ref, "-") == 4 {
		lower := strings.ToLower(ref)
		return datastore.Eq("videoUuid", lower), "uuid:" + lower, true
	}
	return datastore.Filter{}, "", false
}

func (s *VideoStore) GetByRef(ctx context.Context, ref string, includePending bool) (api.Video, error) {
	filter, cacheKey, ok := parseVideoRefFilter(ref)
	if !ok {
		return api.Video{}, api.ErrNotFound
	}
	load := func(loadCtx context.Context) (api.Video, error) {
		st, err := s.requireStore()
		if err != nil {
			return api.Video{}, err
		}
		q := filter
		if !includePending {
			q = datastore.And(filter, publishedStatusFilter())
		}
		var doc videoDoc
		err = st.Collection("videos").FindOne(loadCtx, q, datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Video{}, api.ErrNotFound
		}
		if err != nil {
			return api.Video{}, err
		}
		return toAPIVideo(doc), nil
	}
	if !includePending && s.detailCache != nil && cacheKey != "" {
		return hotcache.GetOrLoad(ctx, s.detailCache, cacheKey, load)
	}
	return load(ctx)
}

func (s *VideoStore) Resolve(ctx context.Context, ref string) (api.ResolvedVideo, bool, error) {
	v, err := s.GetByRef(ctx, ref, false)
	if errors.Is(err, api.ErrNotFound) {
		v, err = s.GetByRef(ctx, ref, true)
	}
	if errors.Is(err, api.ErrNotFound) {
		return api.ResolvedVideo{}, false, nil
	}
	if err != nil {
		return api.ResolvedVideo{}, false, err
	}
	return api.ResolvedVideo{
		VideoUUID:       v.VideoUUID,
		VideoID:         v.VideoID,
		ShortCode:       v.ShortCode,
		AuthorAccountID: v.AuthorAccountID,
		AuthorUID:       v.AuthorUID,
		Published:       v.Status == api.StatusPublished && v.VideoID > 0,
	}, true, nil
}

func (s *VideoStore) BatchByRefs(ctx context.Context, refs []string) (map[string]api.VideoCard, error) {
	if len(refs) == 0 {
		return map[string]api.VideoCard{}, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var ids []int64
	var uuids []string
	for _, ref := range refs {
		if strings.HasPrefix(ref, shortcode.Prefix) {
			if id, e := shortcode.Decode(ref); e == nil {
				ids = append(ids, id)
			}
		} else if id, e := strconv.ParseInt(ref, 10, 64); e == nil && id > 0 {
			ids = append(ids, id)
		} else if len(ref) == 36 {
			uuids = append(uuids, strings.ToLower(ref))
		}
	}
	var orClauses []datastore.Filter
	if len(ids) > 0 {
		orClauses = append(orClauses, datastore.In("videoId", ids))
	}
	if len(uuids) > 0 {
		orClauses = append(orClauses, datastore.In("videoUuid", uuids))
	}
	if len(orClauses) == 0 {
		return map[string]api.VideoCard{}, nil
	}
	filter := datastore.And(publishedStatusFilter(), datastore.Or(orClauses...))
	var docs []videoDoc
	if err := st.Collection("videos").Find(ctx, filter, datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	out := make(map[string]api.VideoCard, len(docs)*2)
	for _, d := range docs {
		card := api.VideoCard{
			VideoUUID:       d.VideoUUID,
			VideoID:         d.VideoID,
			Title:           d.Title,
			Cover:           d.Cover,
			Duration:        d.Duration,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
		}
		if d.VideoUUID != "" {
			out[d.VideoUUID] = card
		}
		if d.VideoID > 0 {
			out[strconv.FormatInt(d.VideoID, 10)] = card
			if sc, e := shortcode.Encode(d.VideoID); e == nil {
				out[sc] = card
			}
		}
	}
	return out, nil
}

func (s *VideoStore) ListPublished(ctx context.Context, q api.ListQuery) ([]api.Video, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	now := q.Now
	if now <= 0 {
		now = s.nowMillis()
	}
	col := st.Collection("videos")
	clauses := []datastore.Filter{
		publishedStatusFilter(),
		publicVisibilityFilter(),
		activeStoryFilter(now),
	}
	authorAccountID := strings.TrimSpace(q.AuthorAccountID)
	if authorAccountID == "" && q.AuthorUID != nil {
		authorAccountID = s.ResolveAccountIDByUID(ctx, *q.AuthorUID)
	}
	if authorAccountID != "" || q.AuthorUID != nil {
		clauses = append(clauses, authorIdentityFilter(authorAccountID, q.AuthorUID))
	}
	if q.Format != "" {
		clauses = append(clauses, datastore.Eq("format", q.Format))
	}
	if p := strings.TrimSpace(q.Partition); p != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("partition", p),
			datastore.And(datastore.Exists("partition", false), datastore.Eq("videoCategory", p)),
			datastore.And(datastore.Eq("partition", ""), datastore.Eq("videoCategory", p)),
		))
	}
	if sp := strings.TrimSpace(q.SubPartition); sp != "" {
		clauses = append(clauses, datastore.Eq("subPartition", sp))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("videoCategory", cat),
			datastore.Eq("partition", cat),
		))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if q.MinUploadedAt > 0 {
		clauses = append(clauses, datastore.Gte("uploadDate", q.MinUploadedAt))
	}
	if len(q.TagIDs) > 0 {
		clauses = append(clauses, datastore.In("tagIds", q.TagIDs))
	}
	if len(q.BlockedTags) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTags))
	}
	var uniqueCandidateIDs []int64
	if q.CandidateIDs != nil {
		if len(q.CandidateIDs) == 0 {
			return []api.Video{}, 0, nil
		}
		seenCand := make(map[int64]struct{}, len(q.CandidateIDs))
		uniqueCandidateIDs = make([]int64, 0, len(q.CandidateIDs))
		for _, id := range q.CandidateIDs {
			if _, dup := seenCand[id]; dup {
				continue
			}
			seenCand[id] = struct{}{}
			uniqueCandidateIDs = append(uniqueCandidateIDs, id)
		}
		clauses = append(clauses, datastore.In("videoId", uniqueCandidateIDs))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("uploaderUUID", q.BlockedAuthors))
	}
	filter := datastore.And(clauses...)

	// Preserve search engine relevance ordering when candidate IDs are provided,
	// slicing matching IDs to the requested page window BEFORE loading full videoDoc rows.
	if q.SortBy == "relevance" && len(uniqueCandidateIDs) > 0 {
		var idRows []struct {
			VideoID int64 `store:"videoId"`
		}
		if err := col.Find(ctx, filter, datastore.FindOptions{
			Projection: []string{"videoId"},
			Limit:      int64(len(uniqueCandidateIDs)),
		}, &idRows); err != nil {
			return nil, 0, err
		}
		matchedIDs := make(map[int64]struct{}, len(idRows))
		for _, row := range idRows {
			matchedIDs[row.VideoID] = struct{}{}
		}
		orderedIDs := make([]int64, 0, len(idRows))
		for _, id := range uniqueCandidateIDs {
			if _, ok := matchedIDs[id]; ok {
				orderedIDs = append(orderedIDs, id)
				delete(matchedIDs, id)
			}
		}
		total := int64(len(orderedIDs))
		page := q.Page
		if page < 1 {
			page = 1
		}
		pageSize := q.PageSize
		if pageSize < 1 {
			pageSize = 20
		}
		start := (page - 1) * pageSize
		if start >= len(orderedIDs) {
			return []api.Video{}, total, nil
		}
		end := start + pageSize
		if end > len(orderedIDs) {
			end = len(orderedIDs)
		}
		pageIDs := orderedIDs[start:end]

		var docs []videoDoc
		if err := col.Find(ctx, datastore.And(
			publishedStatusFilter(),
			publicVisibilityFilter(),
			activeStoryFilter(now),
			datastore.In("videoId", pageIDs),
		), datastore.FindOptions{
			Limit: int64(len(pageIDs)),
		}, &docs); err != nil {
			return nil, 0, err
		}
		byID := make(map[int64]videoDoc, len(docs))
		for _, d := range docs {
			byID[d.VideoID] = d
		}
		ordered := make([]api.Video, 0, len(pageIDs))
		for _, id := range pageIDs {
			if d, ok := byID[id]; ok {
				ordered = append(ordered, toAPIVideo(d))
			}
		}
		return ordered, total, nil
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	desc := q.SortOrder != "asc"
	sortField := "uploadDate"
	if q.SortBy == "watchedCount" {
		sortField = "watchedCount"
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{{Field: sortField, Desc: desc}, {Field: "videoId", Desc: desc}},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

func (s *VideoStore) ListPending(ctx context.Context, page, pageSize int) ([]api.Video, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection("videos")
	filter := datastore.And(
		datastore.Eq("pendingReview", true),
		datastore.Nin("status", []string{api.StatusRejected, api.StatusDraft}),
	)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("editDateTime"), datastore.Asc("videoUuid")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

func (s *VideoStore) ListByAuthor(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]api.Video, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection("videos")
	clauses := []datastore.Filter{datastore.Eq("uploaderUUID", authorAccountID)}
	switch status {
	case api.StatusDraft:
		clauses = append(clauses, datastore.Eq("status", api.StatusDraft))
	case api.StatusScheduled:
		clauses = append(clauses, datastore.Eq("status", api.StatusScheduled))
	case api.StatusPublished:
		clauses = append(clauses, publishedStatusFilter())
	case api.StatusPending:
		clauses = append(clauses, datastore.Eq("pendingReview", true), datastore.Nin("status", []string{api.StatusRejected, api.StatusDraft}))
	case api.StatusRejected:
		clauses = append(clauses, datastore.Eq("status", api.StatusRejected))
	}
	filter := datastore.And(clauses...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Video{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Video, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVideo(d))
	}
	return out, total, nil
}

// RestoreIndex reconciles the search index projection for one videoId without holding
// a database transaction open across external search index HTTP calls.
func (s *VideoStore) RestoreIndex(ctx context.Context, id int64, fence func(context.Context) error) error {
	if s.Index == nil || !s.Index.Enabled() {
		return errors.New("video search repair unavailable")
	}
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	now := s.nowMillis()
	var shouldPublish bool
	var proj SearchProjection
	if err := s.withTx(ctx, func(tx context.Context) error {
		var doc videoDoc
		findErr := st.Collection("videos").FindOne(tx, datastore.Eq("videoId", id), datastore.FindOneOptions{}, &doc)
		found := findErr == nil
		if findErr != nil && !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}
		if fence != nil {
			if fenceErr := fence(tx); fenceErr != nil {
				return fenceErr
			}
		}
		if found && isSearchIndexable(doc, now) {
			shouldPublish = true
			proj = s.buildProjection(tx, doc)
		} else {
			shouldPublish = false
		}
		return nil
	}); err != nil {
		return err
	}
	if shouldPublish {
		return s.Index.Publish(ctx, proj)
	}
	return s.Index.Delete(ctx, id)
}

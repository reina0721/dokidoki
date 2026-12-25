// Package httpapi implements the HTTP transport handlers and wire DTOs for domains.discovery.
package httpapi

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

type AuthorCardDTO struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type PartitionDTO struct {
	Slug        string            `json:"slug"`
	ParentSlug  string            `json:"parentSlug,omitempty"`
	Level       int               `json:"level"`
	Titles      map[string]string `json:"titles"`
	Description string            `json:"description,omitempty"`
	Icon        string            `json:"icon,omitempty"`
	SortOrder   int               `json:"sortOrder"`
	Visible     bool              `json:"visible"`
	AgeRating   string            `json:"ageRating"`
	Children    []PartitionDTO    `json:"children,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

type CreatePartitionRequest struct {
	Slug        string            `json:"slug"`
	ParentSlug  string            `json:"parentSlug"`
	Level       int               `json:"level"`
	Titles      map[string]string `json:"titles"`
	Description string            `json:"description"`
	Icon        string            `json:"icon"`
	SortOrder   int               `json:"sortOrder"`
	Visible     *bool             `json:"visible"`
	AgeRating   string            `json:"ageRating"`
}

type UpdatePartitionRequest struct {
	ParentSlug  *string           `json:"parentSlug"`
	Titles      map[string]string `json:"titles"`
	Description *string           `json:"description"`
	Icon        *string           `json:"icon"`
	SortOrder   *int              `json:"sortOrder"`
	Visible     *bool             `json:"visible"`
	AgeRating   *string           `json:"ageRating"`
}

type DiscoveryItemDTO struct {
	ItemKey         string         `json:"itemKey"`
	Kind            string         `json:"kind"`
	TargetID        string         `json:"targetId"`
	ShortCode       string         `json:"shortCode,omitempty"`
	Title           string         `json:"title"`
	Summary         string         `json:"summary,omitempty"`
	CoverURL        string         `json:"coverUrl,omitempty"`
	AuthorUID       int64          `json:"authorUid"`
	Author          *AuthorCardDTO `json:"author,omitempty"`
	AuthorFollowers int64          `json:"authorFollowers"`
	Partition       string         `json:"partition,omitempty"`
	SubPartition    string         `json:"subPartition,omitempty"`
	Tags            []string       `json:"tags"`
	Topics          []string       `json:"topics"`
	AgeRating       string         `json:"ageRating"`
	YouthApproved   bool           `json:"youthApproved"`
	Status          string         `json:"status,omitempty"`
	Views           int64          `json:"views"`
	Likes           int64          `json:"likes"`
	Coins           int64          `json:"coins"`
	Favorites       int64          `json:"favorites"`
	Comments        int64          `json:"comments"`
	Reposts         int64          `json:"reposts"`
	HotScore        float64        `json:"hotScore"`
	PublishedAt     string         `json:"publishedAt"`
}

type SponsoredInfoDTO struct {
	IsSponsored     bool   `json:"isSponsored"`
	Badge           string `json:"badge"`
	DisclosureText  string `json:"disclosureText"`
	CampaignID      string `json:"campaignId"`
	CreativeID      string `json:"creativeId"`
	ImpressionToken string `json:"impressionToken"`
	LandingURL      string `json:"landingUrl,omitempty"`
}

type ForYouEntryDTO struct {
	DiscoveryItemDTO
	Score         float64           `json:"score"`
	RecallSources []string          `json:"recallSources"`
	ColdStart     bool              `json:"coldStart"`
	Sponsored     *SponsoredInfoDTO `json:"sponsored,omitempty"`
}

type RelatedEntryDTO struct {
	DiscoveryItemDTO
	Score              float64 `json:"score"`
	JaccardSimilarity  float64 `json:"jaccardSimilarity"`
	SamePartition      bool    `json:"samePartition"`
	CoConsumptionCount int     `json:"coConsumptionCount"`
}

type RelatedResponseDTO struct {
	Items    []RelatedEntryDTO `json:"items"`
	OptedOut bool              `json:"optedOut"`
}

type RecordSignalRequest struct {
	Kind         string   `json:"kind"`
	TargetID     string   `json:"targetId"`
	Signal       string   `json:"signal"`
	Partition    string   `json:"partition"`
	SubPartition string   `json:"subPartition"`
	Tags         []string `json:"tags"`
}

type RecordSignalResponseDTO struct {
	Recorded bool    `json:"recorded"`
	ItemKey  string  `json:"itemKey"`
	Signal   string  `json:"signal"`
	Weight   float64 `json:"weight"`
}

type UpsertDiscoveryItemRequest struct {
	Kind            string   `json:"kind"`
	TargetID        string   `json:"targetId"`
	ShortCode       string   `json:"shortCode"`
	Title           string   `json:"title"`
	Summary         string   `json:"summary"`
	CoverURL        string   `json:"coverUrl"`
	AuthorAccountID string   `json:"authorAccountId"`
	AuthorUID       int64    `json:"authorUid"`
	AuthorFollowers int64    `json:"authorFollowers"`
	Partition       string   `json:"partition"`
	SubPartition    string   `json:"subPartition"`
	Tags            []string `json:"tags"`
	Topics          []string `json:"topics"`
	AgeRating       string   `json:"ageRating"`
	YouthApproved   *bool    `json:"youthApproved"`
	Status          string   `json:"status"`
	Views           int64    `json:"views"`
	Likes           int64    `json:"likes"`
	Coins           int64    `json:"coins"`
	Favorites       int64    `json:"favorites"`
	Comments        int64    `json:"comments"`
	Reposts         int64    `json:"reposts"`
	DemotionFactor  float64  `json:"demotionFactor"`
	PublishedAt     int64    `json:"publishedAt"`
}

type NegativeFeedbackRequest struct {
	Action          string `json:"action"`
	TargetKind      string `json:"targetKind"`
	TargetID        string `json:"targetId"`
	AuthorAccountID string `json:"authorAccountId"`
	AuthorUID       int64  `json:"authorUid"`
	Tag             string `json:"tag"`
	Topic           string `json:"topic"`
}

type NegativeFeedbackDTO struct {
	FeedbackID      string `json:"feedbackId"`
	Action          string `json:"action"`
	TargetKind      string `json:"targetKind,omitempty"`
	TargetID        string `json:"targetId,omitempty"`
	AuthorAccountID string `json:"authorAccountId,omitempty"`
	AuthorUID       int64  `json:"authorUid,omitempty"`
	Tag             string `json:"tag,omitempty"`
	Topic           string `json:"topic,omitempty"`
	CreatedAt       string `json:"createdAt"`
}

type RankingEntryDTO struct {
	Rank  int              `json:"rank"`
	Board string           `json:"board"`
	Score float64          `json:"score"`
	Item  DiscoveryItemDTO `json:"item"`
}

type SurgingEntryDTO struct {
	Rank           int              `json:"rank"`
	VelocityScore  float64          `json:"velocityScore"`
	DeltaViews     int64            `json:"deltaViews"`
	DeltaLikes     int64            `json:"deltaLikes"`
	DeltaCoins     int64            `json:"deltaCoins"`
	DeltaFavorites int64            `json:"deltaFavorites"`
	DeltaComments  int64            `json:"deltaComments"`
	DeltaReposts   int64            `json:"deltaReposts"`
	HourBucket     string           `json:"hourBucket"`
	Item           DiscoveryItemDTO `json:"item"`
}

type WeeklyPickItemInput struct {
	Kind           string `json:"kind"`
	TargetID       string `json:"targetId"`
	EditorialBlurb string `json:"editorialBlurb"`
	Badge          string `json:"badge"`
	SortOrder      int    `json:"sortOrder"`
}

type CreateWeeklyPickRequest struct {
	IssueNumber int                   `json:"issueNumber"`
	Title       string                `json:"title"`
	Subtitle    string                `json:"subtitle"`
	CoverURL    string                `json:"coverUrl"`
	Status      string                `json:"status"`
	Items       []WeeklyPickItemInput `json:"items"`
}

type UpdateWeeklyPickRequest struct {
	Title    *string               `json:"title"`
	Subtitle *string               `json:"subtitle"`
	CoverURL *string               `json:"coverUrl"`
	Status   *string               `json:"status"`
	Items    []WeeklyPickItemInput `json:"items"`
	ItemsSet bool                  `json:"-"`
}

type WeeklyPickItemDTO struct {
	Kind           string            `json:"kind"`
	TargetID       string            `json:"targetId"`
	EditorialBlurb string            `json:"editorialBlurb"`
	Badge          string            `json:"badge,omitempty"`
	SortOrder      int               `json:"sortOrder"`
	Item           *DiscoveryItemDTO `json:"item,omitempty"`
}

type WeeklyPickIssueDTO struct {
	IssueNumber int                 `json:"issueNumber"`
	Title       string              `json:"title"`
	Subtitle    string              `json:"subtitle,omitempty"`
	CoverURL    string              `json:"coverUrl,omitempty"`
	Status      string              `json:"status"`
	PublishedAt string              `json:"publishedAt,omitempty"`
	Items       []WeeklyPickItemDTO `json:"items"`
	CreatedAt   string              `json:"createdAt"`
	UpdatedAt   string              `json:"updatedAt"`
}

type NearbyCheckInRequest struct {
	Kind          string   `json:"kind"`
	TargetID      string   `json:"targetId"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	CoverURL      string   `json:"coverUrl"`
	Lat           *float64 `json:"lat"`
	Lng           *float64 `json:"lng"`
	CityCode      string   `json:"cityCode"`
	PlaceName     string   `json:"placeName"`
	Tags          []string `json:"tags"`
	Topics        []string `json:"topics"`
	AgeRating     string   `json:"ageRating"`
	YouthApproved *bool    `json:"youthApproved"`
}

type GeoItemDTO struct {
	GeoItemID   string         `json:"geoItemId"`
	Kind        string         `json:"kind"`
	TargetID    string         `json:"targetId"`
	Title       string         `json:"title"`
	Summary     string         `json:"summary,omitempty"`
	CoverURL    string         `json:"coverUrl,omitempty"`
	AuthorUID   int64          `json:"authorUid"`
	Author      *AuthorCardDTO `json:"author,omitempty"`
	CityCode    string         `json:"cityCode,omitempty"`
	PlaceName   string         `json:"placeName,omitempty"`
	Lat         float64        `json:"lat"`
	Lng         float64        `json:"lng"`
	GeoHash4    string         `json:"geohash4"`
	GeoHash5    string         `json:"geohash5"`
	GeoHash6    string         `json:"geohash6"`
	GeoHash9    string         `json:"geohash9"`
	DistanceKM  *float64       `json:"distanceKm,omitempty"`
	Tags        []string       `json:"tags"`
	Topics      []string       `json:"topics"`
	CreatedAt   string         `json:"createdAt"`
}

type forYouCursor struct {
	Offset int `json:"o"`
}

func formatTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toAuthorCard(card ProfileCard, ok bool) *AuthorCardDTO {
	if !ok {
		return nil
	}
	return &AuthorCardDTO{
		UID:      card.UID,
		Username: card.Username,
		Nickname: card.Nickname,
		Avatar:   card.Avatar,
	}
}

func toPartitionDTO(p api.Partition, children []api.Partition) PartitionDTO {
	titles := maps.Clone(p.Titles)
	if titles == nil {
		titles = map[string]string{}
	}
	dto := PartitionDTO{
		Slug:        p.Slug,
		ParentSlug:  p.ParentSlug,
		Level:       p.Level,
		Titles:      titles,
		Description: p.Description,
		Icon:        p.Icon,
		SortOrder:   p.SortOrder,
		Visible:     p.Visible,
		AgeRating:   p.AgeRating,
		CreatedAt:   formatTime(p.CreatedAt),
		UpdatedAt:   formatTime(p.UpdatedAt),
	}
	if children != nil {
		dto.Children = make([]PartitionDTO, 0, len(children))
		for _, c := range children {
			dto.Children = append(dto.Children, toPartitionDTO(c, nil))
		}
	}
	return dto
}

func toPartitionTreeDTO(nodes []ranking.PartitionNode) []PartitionDTO {
	out := make([]PartitionDTO, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, toPartitionDTO(n.Partition, n.Children))
	}
	return out
}

func toDiscoveryItemDTO(it api.DiscoveryItem, author *AuthorCardDTO) DiscoveryItemDTO {
	tags := slices.Clone(it.Tags)
	if tags == nil {
		tags = []string{}
	}
	topics := slices.Clone(it.Topics)
	if topics == nil {
		topics = []string{}
	}
	key := it.ItemKey
	if key == "" && it.Kind != "" && it.TargetID != "" {
		key = api.MakeItemKey(it.Kind, it.TargetID)
	}
	return DiscoveryItemDTO{
		ItemKey:         key,
		Kind:            it.Kind,
		TargetID:        it.TargetID,
		ShortCode:       it.ShortCode,
		Title:           it.Title,
		Summary:         it.Summary,
		CoverURL:        it.CoverURL,
		AuthorUID:       it.AuthorUID,
		Author:          author,
		AuthorFollowers: it.AuthorFollowers,
		Partition:       it.Partition,
		SubPartition:    it.SubPartition,
		Tags:            tags,
		Topics:          topics,
		AgeRating:       it.AgeRating,
		YouthApproved:   it.YouthApproved,
		Status:          it.Status,
		Views:           it.Views,
		Likes:           it.Likes,
		Coins:           it.Coins,
		Favorites:       it.Favorites,
		Comments:        it.Comments,
		Reposts:         it.Reposts,
		HotScore:        it.HotScore,
		PublishedAt:     formatTime(it.PublishedAt),
	}
}

func toNegativeFeedbackDTO(sig api.NegativeSignal) NegativeFeedbackDTO {
	return NegativeFeedbackDTO{
		FeedbackID:      sig.FeedbackID,
		Action:          sig.Action,
		TargetKind:      sig.TargetKind,
		TargetID:        sig.TargetID,
		AuthorAccountID: sig.AuthorAccountID,
		AuthorUID:       sig.AuthorUID,
		Tag:             sig.Tag,
		Topic:           sig.Topic,
		CreatedAt:       formatTime(sig.CreatedAt),
	}
}

func toWeeklyPickIssueDTO(issue api.WeeklyPickIssue, hydrated map[string]api.DiscoveryItem, cards map[string]ProfileCard) WeeklyPickIssueDTO {
	items := make([]WeeklyPickItemDTO, 0, len(issue.Items))
	for _, it := range issue.Items {
		row := WeeklyPickItemDTO{
			Kind:           it.Kind,
			TargetID:       it.TargetID,
			EditorialBlurb: it.EditorialBlurb,
			Badge:          it.Badge,
			SortOrder:      it.SortOrder,
		}
		key := api.MakeItemKey(it.Kind, it.TargetID)
		if full, ok := hydrated[key]; ok {
			card, hasCard := cards[full.AuthorAccountID]
			dto := toDiscoveryItemDTO(full, toAuthorCard(card, hasCard))
			row.Item = &dto
		} else if it.Item != nil {
			card, hasCard := cards[it.Item.AuthorAccountID]
			dto := toDiscoveryItemDTO(*it.Item, toAuthorCard(card, hasCard))
			row.Item = &dto
		}
		items = append(items, row)
	}
	return WeeklyPickIssueDTO{
		IssueNumber: issue.IssueNumber,
		Title:       issue.Title,
		Subtitle:    issue.Subtitle,
		CoverURL:    issue.CoverURL,
		Status:      issue.Status,
		PublishedAt: formatTime(issue.PublishedAt),
		Items:       items,
		CreatedAt:   formatTime(issue.CreatedAt),
		UpdatedAt:   formatTime(issue.UpdatedAt),
	}
}

func toGeoItemDTO(g api.GeoItem, distKM *float64, author *AuthorCardDTO) GeoItemDTO {
	tags := slices.Clone(g.Tags)
	if tags == nil {
		tags = []string{}
	}
	topics := slices.Clone(g.Topics)
	if topics == nil {
		topics = []string{}
	}
	return GeoItemDTO{
		GeoItemID:  g.GeoItemID,
		Kind:       g.Kind,
		TargetID:   g.TargetID,
		Title:      g.Title,
		Summary:    g.Summary,
		CoverURL:   g.CoverURL,
		AuthorUID:  g.AuthorUID,
		Author:     author,
		CityCode:   g.CityCode,
		PlaceName:  g.PlaceName,
		Lat:        g.Lat,
		Lng:        g.Lng,
		GeoHash4:   g.GeoHash4,
		GeoHash5:   g.GeoHash5,
		GeoHash6:   g.GeoHash6,
		GeoHash9:   g.GeoHash9,
		DistanceKM: distKM,
		Tags:       tags,
		Topics:     topics,
		CreatedAt:  formatTime(g.CreatedAt),
	}
}

func promotedSlotToForYouDTO(slot PromotedSlot) ForYouEntryDTO {
	kind := strings.ToLower(strings.TrimSpace(slot.TargetKind))
	if kind == "" {
		kind = "promoted"
	}
	targetID := strings.TrimSpace(slot.TargetID)
	if targetID == "" {
		targetID = strings.TrimSpace(slot.CreativeID)
	}
	if targetID == "" {
		targetID = strings.TrimSpace(slot.CampaignID)
	}
	badge := strings.TrimSpace(slot.Badge)
	if badge == "" {
		badge = "sponsored"
	}
	itemKey := "promo:" + strings.TrimSpace(slot.CampaignID) + ":" + strings.TrimSpace(slot.CreativeID)
	if strings.TrimSpace(slot.TargetKind) != "" && strings.TrimSpace(slot.TargetID) != "" {
		itemKey = api.MakeItemKey(kind, targetID)
	}
	return ForYouEntryDTO{
		DiscoveryItemDTO: DiscoveryItemDTO{
			ItemKey:       itemKey,
			Kind:          kind,
			TargetID:      targetID,
			Title:         slot.Title,
			Summary:       slot.Summary,
			CoverURL:      slot.CoverURL,
			AuthorUID:     slot.AdvertiserUID,
			Tags:          []string{},
			Topics:        []string{},
			AgeRating:     access.RatingAll,
			YouthApproved: false,
		},
		Score:         0,
		RecallSources: []string{"promoted"},
		ColdStart:     false,
		Sponsored: &SponsoredInfoDTO{
			IsSponsored:     true,
			Badge:           badge,
			DisclosureText:  slot.DisclosureText,
			CampaignID:      slot.CampaignID,
			CreativeID:      slot.CreativeID,
			ImpressionToken: slot.ImpressionToken,
			LandingURL:      slot.LandingURL,
		},
	}
}

func splicePromotedForYou(organic []ForYouEntryDTO, slots []PromotedSlot) []ForYouEntryDTO {
	if len(slots) == 0 {
		return organic
	}
	type indexedSlot struct {
		pos  int
		ord  int
		slot PromotedSlot
	}
	ordered := make([]indexedSlot, 0, len(slots))
	for i, s := range slots {
		pos := s.InsertIndex
		if pos < 0 {
			pos = 0
		} else if pos > len(organic) {
			pos = len(organic)
		}
		ordered = append(ordered, indexedSlot{pos: pos, ord: i, slot: s})
	}
	slices.SortStableFunc(ordered, func(a, b indexedSlot) int {
		if a.pos != b.pos {
			if a.pos < b.pos {
				return -1
			}
			return 1
		}
		if a.ord < b.ord {
			return -1
		}
		if a.ord > b.ord {
			return 1
		}
		return 0
	})
	out := make([]ForYouEntryDTO, 0, len(organic)+len(ordered))
	si := 0
	for i := 0; i <= len(organic); i++ {
		for si < len(ordered) && ordered[si].pos == i {
			out = append(out, promotedSlotToForYouDTO(ordered[si].slot))
			si++
		}
		if i < len(organic) {
			out = append(out, organic[i])
		}
	}
	return out
}

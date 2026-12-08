package store

import (
	"maps"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
)

type partitionDoc struct {
	Slug        string            `store:"slug"`
	ParentSlug  string            `store:"parentSlug,omitempty"`
	Level       int               `store:"level"`
	Titles      map[string]string `store:"titles"`
	Description string            `store:"description,omitempty"`
	Icon        string            `store:"icon,omitempty"`
	SortOrder   int               `store:"sortOrder"`
	Visible     bool              `store:"visible"`
	AgeRating   string            `store:"ageRating"`
	CreatedAt   int64             `store:"createdAt"`
	UpdatedAt   int64             `store:"updatedAt"`
}

func toAPIPartition(d partitionDoc) api.Partition {
	titles := maps.Clone(d.Titles)
	if titles == nil {
		titles = map[string]string{}
	}
	return api.Partition{
		Slug:        d.Slug,
		ParentSlug:  d.ParentSlug,
		Level:       d.Level,
		Titles:      titles,
		Description: d.Description,
		Icon:        d.Icon,
		SortOrder:   d.SortOrder,
		Visible:     d.Visible,
		AgeRating:   d.AgeRating,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func fromAPIPartition(p api.Partition) partitionDoc {
	titles := maps.Clone(p.Titles)
	if titles == nil {
		titles = map[string]string{}
	}
	return partitionDoc{
		Slug:        p.Slug,
		ParentSlug:  p.ParentSlug,
		Level:       p.Level,
		Titles:      titles,
		Description: p.Description,
		Icon:        p.Icon,
		SortOrder:   p.SortOrder,
		Visible:     p.Visible,
		AgeRating:   p.AgeRating,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

func toPartitionInfo(p api.Partition) api.PartitionInfo {
	return api.PartitionInfo{
		Slug:        p.Slug,
		ParentSlug:  p.ParentSlug,
		Level:       p.Level,
		Titles:      maps.Clone(p.Titles),
		Description: p.Description,
		Icon:        p.Icon,
		SortOrder:   p.SortOrder,
		Visible:     p.Visible,
		AgeRating:   p.AgeRating,
	}
}

type itemDoc struct {
	ItemKey         string   `store:"itemKey"`
	Kind            string   `store:"kind"`
	TargetID        string   `store:"targetId"`
	ShortCode       string   `store:"shortCode,omitempty"`
	Title           string   `store:"title"`
	Summary         string   `store:"summary,omitempty"`
	CoverURL        string   `store:"coverUrl,omitempty"`
	AuthorAccountID string   `store:"authorAccountId"`
	AuthorUID       int64    `store:"authorUid"`
	AuthorFollowers int64    `store:"authorFollowers"`
	Partition       string   `store:"partition,omitempty"`
	SubPartition    string   `store:"subPartition,omitempty"`
	Tags            []string `store:"tags,omitempty"`
	Topics          []string `store:"topics,omitempty"`
	AgeRating       string   `store:"ageRating"`
	YouthApproved   bool     `store:"youthApproved"`
	Status          string   `store:"status"`
	Views           int64    `store:"views"`
	Likes           int64    `store:"likes"`
	Coins           int64    `store:"coins"`
	Favorites       int64    `store:"favorites"`
	Comments        int64    `store:"comments"`
	Reposts         int64    `store:"reposts"`
	DemotionFactor  float64  `store:"demotionFactor,omitempty"`
	HotScore        float64  `store:"hotScore"`
	PublishedAt     int64    `store:"publishedAt"`
	UpdatedAt       int64    `store:"updatedAt"`
}

func toAPIItem(d itemDoc) api.DiscoveryItem {
	return api.DiscoveryItem{
		ItemKey:         d.ItemKey,
		Kind:            d.Kind,
		TargetID:        d.TargetID,
		ShortCode:       d.ShortCode,
		Title:           d.Title,
		Summary:         d.Summary,
		CoverURL:        d.CoverURL,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		AuthorFollowers: d.AuthorFollowers,
		Partition:       d.Partition,
		SubPartition:    d.SubPartition,
		Tags:            slices.Clone(d.Tags),
		Topics:          slices.Clone(d.Topics),
		AgeRating:       d.AgeRating,
		YouthApproved:   d.YouthApproved,
		Status:          d.Status,
		Views:           d.Views,
		Likes:           d.Likes,
		Coins:           d.Coins,
		Favorites:       d.Favorites,
		Comments:        d.Comments,
		Reposts:         d.Reposts,
		DemotionFactor:  d.DemotionFactor,
		HotScore:        d.HotScore,
		PublishedAt:     d.PublishedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func fromAPIItem(it api.DiscoveryItem) itemDoc {
	return itemDoc{
		ItemKey:         it.ItemKey,
		Kind:            it.Kind,
		TargetID:        it.TargetID,
		ShortCode:       it.ShortCode,
		Title:           it.Title,
		Summary:         it.Summary,
		CoverURL:        it.CoverURL,
		AuthorAccountID: it.AuthorAccountID,
		AuthorUID:       it.AuthorUID,
		AuthorFollowers: it.AuthorFollowers,
		Partition:       it.Partition,
		SubPartition:    it.SubPartition,
		Tags:            slices.Clone(it.Tags),
		Topics:          slices.Clone(it.Topics),
		AgeRating:       it.AgeRating,
		YouthApproved:   it.YouthApproved,
		Status:          it.Status,
		Views:           it.Views,
		Likes:           it.Likes,
		Coins:           it.Coins,
		Favorites:       it.Favorites,
		Comments:        it.Comments,
		Reposts:         it.Reposts,
		DemotionFactor:  it.DemotionFactor,
		HotScore:        it.HotScore,
		PublishedAt:     it.PublishedAt,
		UpdatedAt:       it.UpdatedAt,
	}
}

type interactionDoc struct {
	AccountID    string   `store:"accountId"`
	ItemKey      string   `store:"itemKey"`
	Kind         string   `store:"kind"`
	TargetID     string   `store:"targetId"`
	Signal       string   `store:"signal"`
	Weight       float64  `store:"weight"`
	Partition    string   `store:"partition,omitempty"`
	SubPartition string   `store:"subPartition,omitempty"`
	Tags         []string `store:"tags,omitempty"`
	CreatedAt    int64    `store:"createdAt"`
}

func toAPIInteraction(d interactionDoc) api.Interaction {
	return api.Interaction{
		AccountID:    d.AccountID,
		ItemKey:      d.ItemKey,
		Kind:         d.Kind,
		TargetID:     d.TargetID,
		Signal:       d.Signal,
		Weight:       d.Weight,
		Partition:    d.Partition,
		SubPartition: d.SubPartition,
		Tags:         slices.Clone(d.Tags),
		CreatedAt:    d.CreatedAt,
	}
}

type exposureDoc struct {
	AccountID     string    `store:"accountId"`
	ItemKey       string    `store:"itemKey"`
	ServedAt      int64     `store:"servedAt"`
	ExpiresAt     int64     `store:"expiresAt"`
	ExpiresAtDate time.Time `store:"expiresAtDate"`
}

func toAPIExposure(d exposureDoc) api.Exposure {
	return api.Exposure{
		AccountID: d.AccountID,
		ItemKey:   d.ItemKey,
		ServedAt:  d.ServedAt,
		ExpiresAt: d.ExpiresAt,
	}
}

type negativeSignalDoc struct {
	FeedbackID      string `store:"feedbackId"`
	AccountID       string `store:"accountId"`
	Action          string `store:"action"`
	TargetKind      string `store:"targetKind,omitempty"`
	TargetID        string `store:"targetId,omitempty"`
	AuthorAccountID string `store:"authorAccountId,omitempty"`
	AuthorUID       int64  `store:"authorUid,omitempty"`
	Tag             string `store:"tag,omitempty"`
	Topic           string `store:"topic,omitempty"`
	CreatedAt       int64  `store:"createdAt"`
}

func toAPINegativeSignal(d negativeSignalDoc) api.NegativeSignal {
	return api.NegativeSignal{
		FeedbackID:      d.FeedbackID,
		AccountID:       d.AccountID,
		Action:          d.Action,
		TargetKind:      d.TargetKind,
		TargetID:        d.TargetID,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Tag:             d.Tag,
		Topic:           d.Topic,
		CreatedAt:       d.CreatedAt,
	}
}

type rankingDoc struct {
	Board     string  `store:"board"`
	Partition string  `store:"partition"`
	Rank      int     `store:"rank"`
	ItemKey   string  `store:"itemKey"`
	Kind      string  `store:"kind"`
	TargetID  string  `store:"targetId"`
	Score     float64 `store:"score"`
	Item      itemDoc `store:"item"`
	UpdatedAt int64   `store:"updatedAt"`
}

func toAPIRanking(d rankingDoc) api.RankingEntry {
	return api.RankingEntry{
		Board:     d.Board,
		Partition: d.Partition,
		Rank:      d.Rank,
		ItemKey:   d.ItemKey,
		Kind:      d.Kind,
		TargetID:  d.TargetID,
		Score:     d.Score,
		Item:      toAPIItem(d.Item),
		UpdatedAt: d.UpdatedAt,
	}
}

type hourlySnapshotDoc struct {
	ItemKey        string  `store:"itemKey"`
	Kind           string  `store:"kind"`
	TargetID       string  `store:"targetId"`
	Partition      string  `store:"partition,omitempty"`
	HourBucket     int64   `store:"hourBucket"`
	Views          int64   `store:"views"`
	Likes          int64   `store:"likes"`
	Coins          int64   `store:"coins"`
	Favorites      int64   `store:"favorites"`
	Comments       int64   `store:"comments"`
	Reposts        int64   `store:"reposts"`
	DeltaViews     int64   `store:"deltaViews"`
	DeltaLikes     int64   `store:"deltaLikes"`
	DeltaCoins     int64   `store:"deltaCoins"`
	DeltaFavorites int64   `store:"deltaFavorites"`
	DeltaComments  int64   `store:"deltaComments"`
	DeltaReposts   int64   `store:"deltaReposts"`
	VelocityScore  float64 `store:"velocityScore"`
	UpdatedAt      int64   `store:"updatedAt"`
}

func toAPIHourlySnapshot(d hourlySnapshotDoc) api.HourlySnapshot {
	return api.HourlySnapshot{
		ItemKey:        d.ItemKey,
		Kind:           d.Kind,
		TargetID:       d.TargetID,
		Partition:      d.Partition,
		HourBucket:     d.HourBucket,
		Views:          d.Views,
		Likes:          d.Likes,
		Coins:          d.Coins,
		Favorites:      d.Favorites,
		Comments:       d.Comments,
		Reposts:        d.Reposts,
		DeltaViews:     d.DeltaViews,
		DeltaLikes:     d.DeltaLikes,
		DeltaCoins:     d.DeltaCoins,
		DeltaFavorites: d.DeltaFavorites,
		DeltaComments:  d.DeltaComments,
		DeltaReposts:   d.DeltaReposts,
		VelocityScore:  d.VelocityScore,
		UpdatedAt:      d.UpdatedAt,
	}
}

type weeklyPickItemDoc struct {
	Kind           string `store:"kind"`
	TargetID       string `store:"targetId"`
	EditorialBlurb string `store:"editorialBlurb"`
	Badge          string `store:"badge,omitempty"`
	SortOrder      int    `store:"sortOrder"`
}

type weeklyPickDoc struct {
	IssueNumber int                 `store:"issueNumber"`
	Title       string              `store:"title"`
	Subtitle    string              `store:"subtitle,omitempty"`
	CoverURL    string              `store:"coverUrl,omitempty"`
	Status      string              `store:"status"`
	PublishedAt int64               `store:"publishedAt,omitempty"`
	EditorID    string              `store:"editorId,omitempty"`
	Items       []weeklyPickItemDoc `store:"items"`
	CreatedAt   int64               `store:"createdAt"`
	UpdatedAt   int64               `store:"updatedAt"`
}

func toAPIWeeklyPick(d weeklyPickDoc) api.WeeklyPickIssue {
	items := make([]api.WeeklyPickItem, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, api.WeeklyPickItem{
			Kind:           it.Kind,
			TargetID:       it.TargetID,
			EditorialBlurb: it.EditorialBlurb,
			Badge:          it.Badge,
			SortOrder:      it.SortOrder,
		})
	}
	return api.WeeklyPickIssue{
		IssueNumber: d.IssueNumber,
		Title:       d.Title,
		Subtitle:    d.Subtitle,
		CoverURL:    d.CoverURL,
		Status:      d.Status,
		PublishedAt: d.PublishedAt,
		EditorID:    d.EditorID,
		Items:       items,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func fromAPIWeeklyPickItems(items []api.WeeklyPickItem) []weeklyPickItemDoc {
	out := make([]weeklyPickItemDoc, 0, len(items))
	for i, it := range items {
		order := it.SortOrder
		if order == 0 {
			order = i + 1
		}
		out = append(out, weeklyPickItemDoc{
			Kind:           it.Kind,
			TargetID:       it.TargetID,
			EditorialBlurb: it.EditorialBlurb,
			Badge:          it.Badge,
			SortOrder:      order,
		})
	}
	return out
}

type geoItemDoc struct {
	GeoItemID       string   `store:"geoItemId"`
	Kind            string   `store:"kind"`
	TargetID        string   `store:"targetId"`
	Title           string   `store:"title"`
	Summary         string   `store:"summary,omitempty"`
	CoverURL        string   `store:"coverUrl,omitempty"`
	AuthorAccountID string   `store:"authorAccountId"`
	AuthorUID       int64    `store:"authorUid"`
	CityCode        string   `store:"cityCode,omitempty"`
	PlaceName       string   `store:"placeName,omitempty"`
	Lat             float64  `store:"lat"`
	Lng             float64  `store:"lng"`
	GeoHash4        string   `store:"geohash4"`
	GeoHash5        string   `store:"geohash5"`
	GeoHash6        string   `store:"geohash6"`
	GeoHash9        string   `store:"geohash9"`
	Tags            []string `store:"tags,omitempty"`
	Topics          []string `store:"topics,omitempty"`
	AgeRating       string   `store:"ageRating"`
	YouthApproved   bool     `store:"youthApproved"`
	CreatedAt       int64    `store:"createdAt"`
	UpdatedAt       int64    `store:"updatedAt"`
}

func toAPIGeoItem(d geoItemDoc) api.GeoItem {
	return api.GeoItem{
		GeoItemID:       d.GeoItemID,
		Kind:            d.Kind,
		TargetID:        d.TargetID,
		Title:           d.Title,
		Summary:         d.Summary,
		CoverURL:        d.CoverURL,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		CityCode:        d.CityCode,
		PlaceName:       d.PlaceName,
		Lat:             d.Lat,
		Lng:             d.Lng,
		GeoHash4:        d.GeoHash4,
		GeoHash5:        d.GeoHash5,
		GeoHash6:        d.GeoHash6,
		GeoHash9:        d.GeoHash9,
		Tags:            slices.Clone(d.Tags),
		Topics:          slices.Clone(d.Topics),
		AgeRating:       d.AgeRating,
		YouthApproved:   d.YouthApproved,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

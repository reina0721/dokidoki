package store

import (
	"maps"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
)

type partitionDoc struct {
	Slug        string            `bson:"slug"`
	ParentSlug  string            `bson:"parentSlug,omitempty"`
	Level       int               `bson:"level"`
	Titles      map[string]string `bson:"titles"`
	Description string            `bson:"description,omitempty"`
	Icon        string            `bson:"icon,omitempty"`
	SortOrder   int               `bson:"sortOrder"`
	Visible     bool              `bson:"visible"`
	AgeRating   string            `bson:"ageRating"`
	CreatedAt   int64             `bson:"createdAt"`
	UpdatedAt   int64             `bson:"updatedAt"`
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
	ItemKey         string   `bson:"itemKey"`
	Kind            string   `bson:"kind"`
	TargetID        string   `bson:"targetId"`
	ShortCode       string   `bson:"shortCode,omitempty"`
	Title           string   `bson:"title"`
	Summary         string   `bson:"summary,omitempty"`
	CoverURL        string   `bson:"coverUrl,omitempty"`
	AuthorAccountID string   `bson:"authorAccountId"`
	AuthorUID       int64    `bson:"authorUid"`
	AuthorFollowers int64    `bson:"authorFollowers"`
	Partition       string   `bson:"partition,omitempty"`
	SubPartition    string   `bson:"subPartition,omitempty"`
	Tags            []string `bson:"tags,omitempty"`
	Topics          []string `bson:"topics,omitempty"`
	AgeRating       string   `bson:"ageRating"`
	YouthApproved   bool     `bson:"youthApproved"`
	Status          string   `bson:"status"`
	Views           int64    `bson:"views"`
	Likes           int64    `bson:"likes"`
	Coins           int64    `bson:"coins"`
	Favorites       int64    `bson:"favorites"`
	Comments        int64    `bson:"comments"`
	Reposts         int64    `bson:"reposts"`
	DemotionFactor  float64  `bson:"demotionFactor,omitempty"`
	HotScore        float64  `bson:"hotScore"`
	PublishedAt     int64    `bson:"publishedAt"`
	UpdatedAt       int64    `bson:"updatedAt"`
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
	AccountID    string   `bson:"accountId"`
	ItemKey      string   `bson:"itemKey"`
	Kind         string   `bson:"kind"`
	TargetID     string   `bson:"targetId"`
	Signal       string   `bson:"signal"`
	Weight       float64  `bson:"weight"`
	Partition    string   `bson:"partition,omitempty"`
	SubPartition string   `bson:"subPartition,omitempty"`
	Tags         []string `bson:"tags,omitempty"`
	CreatedAt    int64    `bson:"createdAt"`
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
	AccountID     string    `bson:"accountId"`
	ItemKey       string    `bson:"itemKey"`
	ServedAt      int64     `bson:"servedAt"`
	ExpiresAt     int64     `bson:"expiresAt"`
	ExpiresAtDate time.Time `bson:"expiresAtDate"`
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
	FeedbackID      string `bson:"feedbackId"`
	AccountID       string `bson:"accountId"`
	Action          string `bson:"action"`
	TargetKind      string `bson:"targetKind,omitempty"`
	TargetID        string `bson:"targetId,omitempty"`
	AuthorAccountID string `bson:"authorAccountId,omitempty"`
	AuthorUID       int64  `bson:"authorUid,omitempty"`
	Tag             string `bson:"tag,omitempty"`
	Topic           string `bson:"topic,omitempty"`
	CreatedAt       int64  `bson:"createdAt"`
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
	Board     string  `bson:"board"`
	Partition string  `bson:"partition"`
	Rank      int     `bson:"rank"`
	ItemKey   string  `bson:"itemKey"`
	Kind      string  `bson:"kind"`
	TargetID  string  `bson:"targetId"`
	Score     float64 `bson:"score"`
	Item      itemDoc `bson:"item"`
	UpdatedAt int64   `bson:"updatedAt"`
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
	ItemKey        string  `bson:"itemKey"`
	Kind           string  `bson:"kind"`
	TargetID       string  `bson:"targetId"`
	Partition      string  `bson:"partition,omitempty"`
	HourBucket     int64   `bson:"hourBucket"`
	Views          int64   `bson:"views"`
	Likes          int64   `bson:"likes"`
	Coins          int64   `bson:"coins"`
	Favorites      int64   `bson:"favorites"`
	Comments       int64   `bson:"comments"`
	Reposts        int64   `bson:"reposts"`
	DeltaViews     int64   `bson:"deltaViews"`
	DeltaLikes     int64   `bson:"deltaLikes"`
	DeltaCoins     int64   `bson:"deltaCoins"`
	DeltaFavorites int64   `bson:"deltaFavorites"`
	DeltaComments  int64   `bson:"deltaComments"`
	DeltaReposts   int64   `bson:"deltaReposts"`
	VelocityScore  float64 `bson:"velocityScore"`
	UpdatedAt      int64   `bson:"updatedAt"`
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
	Kind           string `bson:"kind"`
	TargetID       string `bson:"targetId"`
	EditorialBlurb string `bson:"editorialBlurb"`
	Badge          string `bson:"badge,omitempty"`
	SortOrder      int    `bson:"sortOrder"`
}

type weeklyPickDoc struct {
	IssueNumber int                 `bson:"issueNumber"`
	Title       string              `bson:"title"`
	Subtitle    string              `bson:"subtitle,omitempty"`
	CoverURL    string              `bson:"coverUrl,omitempty"`
	Status      string              `bson:"status"`
	PublishedAt int64               `bson:"publishedAt,omitempty"`
	EditorID    string              `bson:"editorId,omitempty"`
	Items       []weeklyPickItemDoc `bson:"items"`
	CreatedAt   int64               `bson:"createdAt"`
	UpdatedAt   int64               `bson:"updatedAt"`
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
	GeoItemID       string   `bson:"geoItemId"`
	Kind            string   `bson:"kind"`
	TargetID        string   `bson:"targetId"`
	Title           string   `bson:"title"`
	Summary         string   `bson:"summary,omitempty"`
	CoverURL        string   `bson:"coverUrl,omitempty"`
	AuthorAccountID string   `bson:"authorAccountId"`
	AuthorUID       int64    `bson:"authorUid"`
	CityCode        string   `bson:"cityCode,omitempty"`
	PlaceName       string   `bson:"placeName,omitempty"`
	Lat             float64  `bson:"lat"`
	Lng             float64  `bson:"lng"`
	GeoHash4        string   `bson:"geohash4"`
	GeoHash5        string   `bson:"geohash5"`
	GeoHash6        string   `bson:"geohash6"`
	GeoHash9        string   `bson:"geohash9"`
	Tags            []string `bson:"tags,omitempty"`
	Topics          []string `bson:"topics,omitempty"`
	AgeRating       string   `bson:"ageRating"`
	YouthApproved   bool     `bson:"youthApproved"`
	CreatedAt       int64    `bson:"createdAt"`
	UpdatedAt       int64    `bson:"updatedAt"`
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

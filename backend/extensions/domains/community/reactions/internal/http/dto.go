package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
)

type ReactionSummaryData struct {
	TargetType      string           `json:"targetType"`
	TargetID        string           `json:"targetId"`
	LikeCount       int64            `json:"likeCount"`
	TotalReactions  int64            `json:"totalReactions"`
	Counts          map[string]int64 `json:"counts"`
	CoinCount       int64            `json:"coinCount"`
	ViewerReactions []string         `json:"viewerReactions"`
	ViewerLiked     bool             `json:"viewerLiked"`
	ViewerCoins     int64            `json:"viewerCoins"`
}

type ReactionMutationData struct {
	Changed bool                `json:"changed"`
	Summary ReactionSummaryData `json:"summary"`
}

type TipCoinsRequest struct {
	Amount int64 `json:"amount"`
}

type TipCoinsData struct {
	TargetType         string              `json:"targetType"`
	TargetID           string              `json:"targetId"`
	Amount             int64               `json:"amount"`
	TotalCoinsGiven    int64               `json:"totalCoinsGiven"`
	Balance            int64               `json:"balance"`
	CreatorExpAdded    int64               `json:"creatorExpAdded"`
	RevenueWeightAdded int64               `json:"revenueWeightAdded"`
	LedgerEntryID      string              `json:"ledgerEntryId"`
	Summary            ReactionSummaryData `json:"summary"`
}

type TripleRequest struct {
	Coins int64 `json:"coins"`
}

type TripleData struct {
	Liked           bool                `json:"liked"`
	LikeAdded       bool                `json:"likeAdded"`
	Coined          bool                `json:"coined"`
	CoinsAdded      int64               `json:"coinsAdded"`
	TotalCoinsGiven int64               `json:"totalCoinsGiven"`
	Balance         int64               `json:"balance"`
	Favorited       bool                `json:"favorited"`
	FavoriteID      int64               `json:"favoriteId,omitempty"`
	FavoriteAdded   bool                `json:"favoriteAdded"`
	Summary         ReactionSummaryData `json:"summary"`
}

type CoinWalletData struct {
	AccountID              string `json:"accountId"`
	UID                    int64  `json:"uid"`
	Balance                int64  `json:"balance"`
	TotalEarned            int64  `json:"totalEarned"`
	TotalSpent             int64  `json:"totalSpent"`
	CreatorExp             int64  `json:"creatorExp"`
	CreatorRevenueWeight   int64  `json:"creatorRevenueWeight"`
	LastDailyGrantDate     string `json:"lastDailyGrantDate,omitempty"`
	DailyGrantClaimedToday bool   `json:"dailyGrantClaimedToday"`
	UpdatedAt              int64  `json:"updatedAt"`
}

type DailyGrantData struct {
	Granted   bool   `json:"granted"`
	Amount    int64  `json:"amount"`
	Balance   int64  `json:"balance"`
	GrantDate string `json:"grantDate"`
}

type AdminGrantCoinsRequest struct {
	Amount int64  `json:"amount"`
	Reason string `json:"reason"`
}

type AdminGrantCoinsData struct {
	AccountID     string `json:"accountId"`
	UID           int64  `json:"uid"`
	Amount        int64  `json:"amount"`
	Balance       int64  `json:"balance"`
	TotalEarned   int64  `json:"totalEarned"`
	LedgerEntryID string `json:"ledgerEntryId"`
	Reason        string `json:"reason,omitempty"`
	GrantedAt     int64  `json:"grantedAt"`
}

type WorkSummaryData struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	ShortCode  string `json:"shortCode,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	AuthorUID  int64  `json:"authorUid,omitempty"`
	Visibility string `json:"visibility,omitempty"`
	Popularity int64  `json:"popularity,omitempty"`
	CreatedAt  int64  `json:"createdAt,omitempty"`
	UpdatedAt  int64  `json:"updatedAt,omitempty"`
}

type LikedWorkData struct {
	TargetType string           `json:"targetType"`
	TargetID   string           `json:"targetId"`
	LikedAt    int64            `json:"likedAt"`
	Work       *WorkSummaryData `json:"work,omitempty"`
}

type CoinHistoryData struct {
	TargetType    string           `json:"targetType"`
	TargetID      string           `json:"targetId"`
	RecipientUID  int64            `json:"recipientUid,omitempty"`
	Amount        int64            `json:"amount"`
	FirstCoinedAt int64            `json:"firstCoinedAt"`
	LastCoinedAt  int64            `json:"lastCoinedAt"`
	Work          *WorkSummaryData `json:"work,omitempty"`
}

func toSummaryData(s api.ReactionSummary) ReactionSummaryData {
	counts := s.Counts
	if counts == nil {
		counts = map[string]int64{}
	}
	viewerReactions := s.ViewerReactions
	if viewerReactions == nil {
		viewerReactions = []string{}
	}
	return ReactionSummaryData{
		TargetType:      s.TargetType,
		TargetID:        s.TargetID,
		LikeCount:       s.LikeCount,
		TotalReactions:  s.TotalReactions,
		Counts:          counts,
		CoinCount:       s.CoinCount,
		ViewerReactions: viewerReactions,
		ViewerLiked:     s.ViewerLiked,
		ViewerCoins:     s.ViewerCoins,
	}
}

func toWorkSummaryData(w *content.WorkSummary) *WorkSummaryData {
	if w == nil {
		return nil
	}
	return &WorkSummaryData{
		Kind:       w.Kind,
		ID:         w.ID,
		ShortCode:  w.ShortCode,
		Title:      w.Title,
		Summary:    w.Summary,
		CoverURL:   w.CoverURL,
		AuthorUID:  w.AuthorUID,
		Visibility: w.Visibility,
		Popularity: w.Popularity,
		CreatedAt:  w.CreatedAt,
		UpdatedAt:  w.UpdatedAt,
	}
}

func toLikedWorkList(rows []api.LikedWorkItem) []LikedWorkData {
	out := make([]LikedWorkData, 0, len(rows))
	for _, r := range rows {
		out = append(out, LikedWorkData{
			TargetType: r.TargetType,
			TargetID:   r.TargetID,
			LikedAt:    r.LikedAt,
			Work:       toWorkSummaryData(r.Work),
		})
	}
	return out
}

func toCoinHistoryList(rows []api.CoinHistoryItem) []CoinHistoryData {
	out := make([]CoinHistoryData, 0, len(rows))
	for _, r := range rows {
		out = append(out, CoinHistoryData{
			TargetType:    r.TargetType,
			TargetID:      r.TargetID,
			RecipientUID:  r.RecipientUID,
			Amount:        r.Amount,
			FirstCoinedAt: r.FirstCoinedAt,
			LastCoinedAt:  r.LastCoinedAt,
			Work:          toWorkSummaryData(r.Work),
		})
	}
	return out
}

package store

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
)

type choiceDoc struct {
	ChoiceID         string  `store:"choiceId"`
	Label            string  `store:"label"`
	TriggerAtSeconds float64 `store:"triggerAtSeconds"`
	DurationSeconds  float64 `store:"durationSeconds"`
	TargetNodeID     string  `store:"targetNodeId"`
	ConditionExpr    string  `store:"conditionExpr,omitempty"`
}

type nodeDoc struct {
	NodeID      string      `store:"nodeId"`
	PartID      string      `store:"partId"`
	Title       string      `store:"title,omitempty"`
	IsEnding    bool        `store:"isEnding"`
	EndingCode  string      `store:"endingCode,omitempty"`
	EndingTitle string      `store:"endingTitle,omitempty"`
	Choices     []choiceDoc `store:"choices,omitempty"`
}

type graphDoc struct {
	VideoUUID   string    `store:"videoUuid"`
	EntryNodeID string    `store:"entryNodeId"`
	Nodes       []nodeDoc `store:"nodes"`
	UpdatedAt   int64     `store:"updatedAt"`
}

type endingStatDoc struct {
	VideoUUID  string `store:"videoUuid"`
	EndingCode string `store:"endingCode"`
	ReachCount int64  `store:"reachCount"`
	UpdatedAt  int64  `store:"updatedAt"`
}

type userEndingDoc struct {
	VideoUUID  string `store:"videoUuid"`
	AccountID  string `store:"accountId"`
	EndingCode string `store:"endingCode"`
	ReachedAt  int64  `store:"reachedAt"`
}

type InteractiveStore struct {
	Store datastore.Store
	Clock clock.Source
}

func (s *InteractiveStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("interactive datastore unavailable")
	}
	return s.Store, nil
}

func toAPIGraph(d graphDoc) api.Graph {
	nodes := make([]api.Node, 0, len(d.Nodes))
	for _, n := range d.Nodes {
		choices := make([]api.Choice, 0, len(n.Choices))
		for _, c := range n.Choices {
			choices = append(choices, api.Choice{
				ChoiceID:         c.ChoiceID,
				Label:            c.Label,
				TriggerAtSeconds: c.TriggerAtSeconds,
				DurationSeconds:  c.DurationSeconds,
				TargetNodeID:     c.TargetNodeID,
				ConditionExpr:    c.ConditionExpr,
			})
		}
		nodes = append(nodes, api.Node{
			NodeID:      n.NodeID,
			PartID:      n.PartID,
			Title:       n.Title,
			IsEnding:    n.IsEnding,
			EndingCode:  n.EndingCode,
			EndingTitle: n.EndingTitle,
			Choices:     choices,
		})
	}
	return api.Graph{
		VideoUUID:   d.VideoUUID,
		EntryNodeID: d.EntryNodeID,
		Nodes:       nodes,
		UpdatedAt:   d.UpdatedAt,
	}
}

func toGraphDoc(g api.Graph) graphDoc {
	nodes := make([]nodeDoc, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		choices := make([]choiceDoc, 0, len(n.Choices))
		for _, c := range n.Choices {
			choices = append(choices, choiceDoc{
				ChoiceID:         c.ChoiceID,
				Label:            c.Label,
				TriggerAtSeconds: c.TriggerAtSeconds,
				DurationSeconds:  c.DurationSeconds,
				TargetNodeID:     c.TargetNodeID,
				ConditionExpr:    c.ConditionExpr,
			})
		}
		nodes = append(nodes, nodeDoc{
			NodeID:      n.NodeID,
			PartID:      n.PartID,
			Title:       n.Title,
			IsEnding:    n.IsEnding,
			EndingCode:  n.EndingCode,
			EndingTitle: n.EndingTitle,
			Choices:     choices,
		})
	}
	return graphDoc{
		VideoUUID:   strings.ToLower(strings.TrimSpace(g.VideoUUID)),
		EntryNodeID: g.EntryNodeID,
		Nodes:       nodes,
		UpdatedAt:   g.UpdatedAt,
	}
}

func (s *InteractiveStore) GetGraph(ctx context.Context, videoUUID string) (api.Graph, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Graph{}, err
	}
	var doc graphDoc
	err = st.Collection(GraphsCollection).FindOne(
		ctx,
		datastore.Eq("videoUuid", strings.ToLower(strings.TrimSpace(videoUUID))),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Graph{}, api.ErrNotFound
	}
	if err != nil {
		return api.Graph{}, err
	}
	return toAPIGraph(doc), nil
}

func (s *InteractiveStore) UpsertGraph(ctx context.Context, g api.Graph) (api.Graph, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Graph{}, err
	}
	doc := toGraphDoc(g)
	if doc.UpdatedAt <= 0 {
		doc.UpdatedAt = clock.Now(s.Clock).UnixMilli()
	}
	var saved graphDoc
	err = st.Collection(GraphsCollection).FindOneAndUpdate(
		ctx,
		datastore.Eq("videoUuid", doc.VideoUUID),
		datastore.NewMutation().
			Set("videoUuid", doc.VideoUUID).
			Set("entryNodeId", doc.EntryNodeID).
			Set("nodes", doc.Nodes).
			Set("updatedAt", doc.UpdatedAt),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&saved,
	)
	if err != nil {
		return api.Graph{}, err
	}
	return toAPIGraph(saved), nil
}

func (s *InteractiveStore) DeleteGraph(ctx context.Context, videoUUID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	deleted, err := st.Collection(GraphsCollection).DeleteOne(
		ctx,
		datastore.Eq("videoUuid", strings.ToLower(strings.TrimSpace(videoUUID))),
	)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

// RecordEndingReach records an idempotent user ending achievement and atomically
// increments interactive-ending-stats only on the user's first reach of that ending.
func (s *InteractiveStore) RecordEndingReach(ctx context.Context, videoUUID, accountID, endingCode string, now int64) (api.ReachResult, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.ReachResult{}, err
	}
	lowerUUID := strings.ToLower(strings.TrimSpace(videoUUID))
	code := strings.TrimSpace(endingCode)

	var gDoc graphDoc
	err = st.Collection(GraphsCollection).FindOne(
		ctx,
		datastore.Eq("videoUuid", lowerUUID),
		datastore.FindOneOptions{},
		&gDoc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ReachResult{}, api.ErrNotFound
	}
	if err != nil {
		return api.ReachResult{}, err
	}
	endingExists := false
	for _, n := range gDoc.Nodes {
		if n.IsEnding && n.EndingCode == code {
			endingExists = true
			break
		}
	}
	if !endingExists {
		return api.ReachResult{}, api.ErrEndingNotFound
	}

	userCol := st.Collection(UserEndingsCollection)
	statsCol := st.Collection(EndingStatsCollection)

	newlyReached := true
	insertErr := userCol.InsertOne(ctx, userEndingDoc{
		VideoUUID:  lowerUUID,
		AccountID:  accountID,
		EndingCode: code,
		ReachedAt:  now,
	})
	if errors.Is(insertErr, datastore.ErrDuplicateKey) {
		newlyReached = false
	} else if insertErr != nil {
		return api.ReachResult{}, insertErr
	}

	var stat endingStatDoc
	if newlyReached {
		err = statsCol.FindOneAndUpdate(
			ctx,
			datastore.And(
				datastore.Eq("videoUuid", lowerUUID),
				datastore.Eq("endingCode", code),
			),
			datastore.NewMutation().
				Inc("reachCount", int64(1)).
				Set("updatedAt", now).
				SetOnInsert("videoUuid", lowerUUID).
				SetOnInsert("endingCode", code),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&stat,
		)
		if err != nil {
			return api.ReachResult{}, err
		}
		return api.ReachResult{
			VideoUUID:    lowerUUID,
			EndingCode:   code,
			NewlyReached: true,
			ReachCount:   stat.ReachCount,
			ReachedAt:    now,
		}, nil
	}

	var existing userEndingDoc
	_ = userCol.FindOne(
		ctx,
		datastore.And(
			datastore.Eq("videoUuid", lowerUUID),
			datastore.Eq("accountId", accountID),
			datastore.Eq("endingCode", code),
		),
		datastore.FindOneOptions{},
		&existing,
	)
	err = statsCol.FindOne(
		ctx,
		datastore.And(
			datastore.Eq("videoUuid", lowerUUID),
			datastore.Eq("endingCode", code),
		),
		datastore.FindOneOptions{},
		&stat,
	)
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return api.ReachResult{}, err
	}
	return api.ReachResult{
		VideoUUID:    lowerUUID,
		EndingCode:   code,
		NewlyReached: false,
		ReachCount:   stat.ReachCount,
		ReachedAt:    existing.ReachedAt,
	}, nil
}

func (s *InteractiveStore) GetStats(ctx context.Context, videoUUID, viewerAccountID string) (api.GraphStats, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.GraphStats{}, err
	}
	lowerUUID := strings.ToLower(strings.TrimSpace(videoUUID))
	var gDoc graphDoc
	err = st.Collection(GraphsCollection).FindOne(
		ctx,
		datastore.Eq("videoUuid", lowerUUID),
		datastore.FindOneOptions{},
		&gDoc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.GraphStats{}, api.ErrNotFound
	}
	if err != nil {
		return api.GraphStats{}, err
	}

	var statDocs []endingStatDoc
	if err := st.Collection(EndingStatsCollection).Find(
		ctx,
		datastore.Eq("videoUuid", lowerUUID),
		datastore.FindOptions{},
		&statDocs,
	); err != nil {
		return api.GraphStats{}, err
	}
	counts := make(map[string]int64, len(statDocs))
	for _, sd := range statDocs {
		counts[sd.EndingCode] = sd.ReachCount
	}

	var total int64
	endings := make([]api.EndingStat, 0)
	for _, n := range gDoc.Nodes {
		if !n.IsEnding {
			continue
		}
		c := counts[n.EndingCode]
		total += c
		endings = append(endings, api.EndingStat{
			EndingCode:  n.EndingCode,
			EndingTitle: n.EndingTitle,
			ReachCount:  c,
		})
	}
	if total > 0 {
		for i := range endings {
			endings[i].Percentage = math.Round((float64(endings[i].ReachCount)/float64(total))*10000) / 100
		}
	}

	viewerEndings := []string{}
	if viewerAccountID != "" {
		var uDocs []userEndingDoc
		if err := st.Collection(UserEndingsCollection).Find(
			ctx,
			datastore.And(
				datastore.Eq("videoUuid", lowerUUID),
				datastore.Eq("accountId", viewerAccountID),
			),
			datastore.FindOptions{},
			&uDocs,
		); err != nil {
			return api.GraphStats{}, err
		}
		for _, ud := range uDocs {
			viewerEndings = append(viewerEndings, ud.EndingCode)
		}
	}

	return api.GraphStats{
		VideoUUID:            lowerUUID,
		TotalReaches:         total,
		Endings:              endings,
		ViewerReachedEndings: viewerEndings,
	}, nil
}

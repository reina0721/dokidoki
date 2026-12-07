package store

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type choiceDoc struct {
	ChoiceID         string  `bson:"choiceId"`
	Label            string  `bson:"label"`
	TriggerAtSeconds float64 `bson:"triggerAtSeconds"`
	DurationSeconds  float64 `bson:"durationSeconds"`
	TargetNodeID     string  `bson:"targetNodeId"`
	ConditionExpr    string  `bson:"conditionExpr,omitempty"`
}

type nodeDoc struct {
	NodeID      string      `bson:"nodeId"`
	PartID      string      `bson:"partId"`
	Title       string      `bson:"title,omitempty"`
	IsEnding    bool        `bson:"isEnding"`
	EndingCode  string      `bson:"endingCode,omitempty"`
	EndingTitle string      `bson:"endingTitle,omitempty"`
	Choices     []choiceDoc `bson:"choices,omitempty"`
}

type graphDoc struct {
	VideoUUID   string    `bson:"videoUuid"`
	EntryNodeID string    `bson:"entryNodeId"`
	Nodes       []nodeDoc `bson:"nodes"`
	UpdatedAt   int64     `bson:"updatedAt"`
}

type endingStatDoc struct {
	VideoUUID  string `bson:"videoUuid"`
	EndingCode string `bson:"endingCode"`
	ReachCount int64  `bson:"reachCount"`
	UpdatedAt  int64  `bson:"updatedAt"`
}

type userEndingDoc struct {
	VideoUUID  string `bson:"videoUuid"`
	AccountID  string `bson:"accountId"`
	EndingCode string `bson:"endingCode"`
	ReachedAt  int64  `bson:"reachedAt"`
}

type InteractiveStore struct {
	DB    docconn.Connection
	Clock clock.Source
}

func (s *InteractiveStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("interactive database unavailable")
	}
	return db, nil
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
	db, err := s.database()
	if err != nil {
		return api.Graph{}, err
	}
	var doc graphDoc
	err = db.Collection("interactive-video-graphs", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"videoUuid": strings.ToLower(strings.TrimSpace(videoUUID))}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Graph{}, api.ErrNotFound
	}
	if err != nil {
		return api.Graph{}, err
	}
	return toAPIGraph(doc), nil
}

func (s *InteractiveStore) UpsertGraph(ctx context.Context, g api.Graph) (api.Graph, error) {
	db, err := s.database()
	if err != nil {
		return api.Graph{}, err
	}
	doc := toGraphDoc(g)
	if doc.UpdatedAt <= 0 {
		doc.UpdatedAt = clock.Now(s.Clock).UnixMilli()
	}
	col := db.Collection("interactive-video-graphs", options.Collection().SetReadPreference(readpref.Primary()))
	var saved graphDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"videoUuid": doc.VideoUUID},
		bson.M{"$set": bson.M{
			"videoUuid":   doc.VideoUUID,
			"entryNodeId": doc.EntryNodeID,
			"nodes":       doc.Nodes,
			"updatedAt":   doc.UpdatedAt,
		}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&saved)
	if err != nil {
		return api.Graph{}, err
	}
	return toAPIGraph(saved), nil
}

func (s *InteractiveStore) DeleteGraph(ctx context.Context, videoUUID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	res, err := db.Collection("interactive-video-graphs", options.Collection().SetReadPreference(readpref.Primary())).
		DeleteOne(ctx, bson.M{"videoUuid": strings.ToLower(strings.TrimSpace(videoUUID))})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

// RecordEndingReach records an idempotent user ending achievement and atomically
// increments interactive-ending-stats only on the user's first reach of that ending.
func (s *InteractiveStore) RecordEndingReach(ctx context.Context, videoUUID, accountID, endingCode string, now int64) (api.ReachResult, error) {
	db, err := s.database()
	if err != nil {
		return api.ReachResult{}, err
	}
	lowerUUID := strings.ToLower(strings.TrimSpace(videoUUID))
	code := strings.TrimSpace(endingCode)

	var gDoc graphDoc
	err = db.Collection("interactive-video-graphs", options.Collection().SetReadPreference(readpref.Primary())).
		FindOne(ctx, bson.M{"videoUuid": lowerUUID}).Decode(&gDoc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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

	userCol := db.Collection("interactive-user-endings", options.Collection().SetReadPreference(readpref.Primary()))
	statsCol := db.Collection("interactive-ending-stats", options.Collection().SetReadPreference(readpref.Primary()))

	newlyReached := true
	_, insertErr := userCol.InsertOne(ctx, userEndingDoc{
		VideoUUID:  lowerUUID,
		AccountID:  accountID,
		EndingCode: code,
		ReachedAt:  now,
	})
	if mongo.IsDuplicateKeyError(insertErr) {
		newlyReached = false
	} else if insertErr != nil {
		return api.ReachResult{}, insertErr
	}

	var stat endingStatDoc
	if newlyReached {
		err = statsCol.FindOneAndUpdate(
			ctx,
			bson.M{"videoUuid": lowerUUID, "endingCode": code},
			bson.M{
				"$inc":         bson.M{"reachCount": int64(1)},
				"$set":         bson.M{"updatedAt": now},
				"$setOnInsert": bson.M{"videoUuid": lowerUUID, "endingCode": code},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&stat)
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
	_ = userCol.FindOne(ctx, bson.M{"videoUuid": lowerUUID, "accountId": accountID, "endingCode": code}).Decode(&existing)
	err = statsCol.FindOne(ctx, bson.M{"videoUuid": lowerUUID, "endingCode": code}).Decode(&stat)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.GraphStats{}, err
	}
	lowerUUID := strings.ToLower(strings.TrimSpace(videoUUID))
	var gDoc graphDoc
	err = db.Collection("interactive-video-graphs", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"videoUuid": lowerUUID}).Decode(&gDoc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.GraphStats{}, api.ErrNotFound
	}
	if err != nil {
		return api.GraphStats{}, err
	}

	statsCur, err := db.Collection("interactive-ending-stats", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"videoUuid": lowerUUID})
	if err != nil {
		return api.GraphStats{}, err
	}
	defer statsCur.Close(ctx)
	var statDocs []endingStatDoc
	if err := statsCur.All(ctx, &statDocs); err != nil {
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
		uCur, uErr := db.Collection("interactive-user-endings", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
			Find(ctx, bson.M{"videoUuid": lowerUUID, "accountId": viewerAccountID})
		if uErr != nil {
			return api.GraphStats{}, uErr
		}
		defer uCur.Close(ctx)
		var uDocs []userEndingDoc
		if err := uCur.All(ctx, &uDocs); err != nil {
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

// Package store implements MongoDB persistence and index preparation for the three
// private collections owned by domains.riskcontrol.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colTelemetryEvents   = "risk-telemetry-events"
	colIncidents         = "risk-antifraud-incidents"
	colQuarantinedActors = "risk-quarantined-actors"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.riskcontrol.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "riskcontrol",
		Order:    59,
		Suborder: 2,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs unique, query-serving, and TTL indexes across all three riskcontrol collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}

	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colTelemetryEvents,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "eventId", Value: 1}},
					Options: options.Index().SetName("risk_telemetry_events_eventId_unique").SetUnique(true),
				},
				{
					Keys:    bson.D{{Key: "occurredAt", Value: -1}},
					Options: options.Index().SetName("risk_telemetry_events_occurredAt"),
				},
				{
					Keys: bson.D{
						{Key: "kind", Value: 1},
						{Key: "occurredAt", Value: -1},
					},
					Options: options.Index().SetName("risk_telemetry_events_kind_occurredAt"),
				},
				{
					Keys: bson.D{
						{Key: "targetKind", Value: 1},
						{Key: "targetId", Value: 1},
						{Key: "kind", Value: 1},
						{Key: "occurredAt", Value: -1},
					},
					Options: options.Index().SetName("risk_telemetry_events_target_kind_occurredAt"),
				},
				{
					Keys:    bson.D{{Key: "expiresAtDate", Value: 1}},
					Options: options.Index().SetName("risk_telemetry_events_ttl").SetExpireAfterSeconds(0),
				},
			},
		},
		{
			col: colIncidents,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "incidentId", Value: 1}},
					Options: options.Index().SetName("risk_antifraud_incidents_incidentId_unique").SetUnique(true),
				},
				{
					Keys:    bson.D{{Key: "dedupeKey", Value: 1}},
					Options: options.Index().SetName("risk_antifraud_incidents_dedupeKey"),
				},
				{
					Keys: bson.D{
						{Key: "status", Value: 1},
						{Key: "kind", Value: 1},
						{Key: "detectedAt", Value: -1},
					},
					Options: options.Index().SetName("risk_antifraud_incidents_status_kind_detectedAt"),
				},
				{
					Keys:    bson.D{{Key: "detectedAt", Value: -1}},
					Options: options.Index().SetName("risk_antifraud_incidents_detectedAt"),
				},
			},
		},
		{
			col: colQuarantinedActors,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "actorKey", Value: 1}},
					Options: options.Index().SetName("risk_quarantined_actors_actorKey_unique").SetUnique(true),
				},
				{
					Keys:    bson.D{{Key: "actorKind", Value: 1}, {Key: "quarantinedAt", Value: -1}},
					Options: options.Index().SetName("risk_quarantined_actors_kind_quarantinedAt"),
				},
				{
					Keys:    bson.D{{Key: "quarantinedAt", Value: -1}},
					Options: options.Index().SetName("risk_quarantined_actors_quarantinedAt"),
				},
				{
					Keys:    bson.D{{Key: "expiresAt", Value: 1}},
					Options: options.Index().SetName("risk_quarantined_actors_expiresAt"),
				},
			},
		},
	}

	for _, sp := range specs {
		if _, err := db.Collection(sp.col).Indexes().CreateMany(ctx, sp.models); err != nil {
			return err
		}
	}
	return nil
}

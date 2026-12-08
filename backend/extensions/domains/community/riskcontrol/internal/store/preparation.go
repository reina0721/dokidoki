// Package store implements engine-agnostic datastore persistence and schema declaration
// for the three private collections owned by domains.riskcontrol.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colTelemetryEvents   = "risk-telemetry-events"
	colIncidents         = "risk-antifraud-incidents"
	colQuarantinedActors = "risk-quarantined-actors"
)

// Schema declares the collections and indexes exclusively owned by domains.riskcontrol.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "riskcontrol",
		Order:    59,
		Suborder: 2,
		Collections: []datastore.CollectionSpec{
			{
				Name:        colTelemetryEvents,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAtDate",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "risk_telemetry_events_eventId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("eventId")},
						Unique: true,
					},
					{
						Name: "risk_telemetry_events_occurredAt",
						Keys: []datastore.IndexKey{datastore.DescKey("occurredAt")},
					},
					{
						Name: "risk_telemetry_events_kind_occurredAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.DescKey("occurredAt"),
						},
					},
					{
						Name: "risk_telemetry_events_target_kind_occurredAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetKind"),
							datastore.AscKey("targetId"),
							datastore.AscKey("kind"),
							datastore.DescKey("occurredAt"),
						},
					},
				},
			},
			{
				Name:       colIncidents,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "risk_antifraud_incidents_incidentId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("incidentId")},
						Unique: true,
					},
					{
						Name: "risk_antifraud_incidents_dedupeKey",
						Keys: []datastore.IndexKey{datastore.AscKey("dedupeKey")},
					},
					{
						Name: "risk_antifraud_incidents_status_kind_detectedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("kind"),
							datastore.DescKey("detectedAt"),
						},
					},
					{
						Name: "risk_antifraud_incidents_detectedAt",
						Keys: []datastore.IndexKey{datastore.DescKey("detectedAt")},
					},
					{
						Name: "risk_antifraud_incidents_target_detectedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetKind"),
							datastore.AscKey("targetId"),
							datastore.DescKey("detectedAt"),
						},
					},
				},
			},
			{
				Name:       colQuarantinedActors,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "risk_quarantined_actors_actorKey_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("actorKey")},
						Unique: true,
					},
					{
						Name: "risk_quarantined_actors_kind_quarantinedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("actorKind"),
							datastore.DescKey("quarantinedAt"),
						},
					},
					{
						Name: "risk_quarantined_actors_quarantinedAt",
						Keys: []datastore.IndexKey{datastore.DescKey("quarantinedAt")},
					},
					{
						Name: "risk_quarantined_actors_expiresAt",
						Keys: []datastore.IndexKey{datastore.AscKey("expiresAt")},
					},
				},
			},
		},
	}
}

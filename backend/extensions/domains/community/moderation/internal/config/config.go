// Package config declares the dynamic runtimecfg schema for namespace "moderation"
// and loads normalized moderation, credit score, jury, and Community Notes thresholds.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "moderation"

	DefaultCaseLeaseMinutes          = 15
	DefaultBatchResolveMaxItems      = 50
	DefaultEscalationThreshold       = 5
	DefaultQASamplingRate            = 0.10
	DefaultCreditInitialScore        = 100
	DefaultCreditMinScore            = 0
	DefaultCreditMaxScore            = 100
	DefaultCreditRecoveryDays        = 30
	DefaultCreditRecoveryPoints      = 5
	DefaultAppealWindowDays          = 14
	DefaultJuryMinCreditScore        = 90
	DefaultJuryQuorum                = 9
	DefaultJuryConsensusRatio        = 0.67
	DefaultNoteMinRaters             = 5
	DefaultNoteMinHelpfulRatio       = 0.70
	DefaultNoteMinClusterHelpfulRatio = 0.60

	MaxCaseLeaseMinutes     = 240
	MaxBatchResolveMaxItems = 200
	MaxEscalationThreshold  = 1000
	MaxCreditScoreCap       = 1000
	MaxRecoveryDaysCap      = 365
	MaxAppealWindowDaysCap  = 180
	MaxJuryQuorumCap        = 101
	MaxNoteMinRatersCap     = 500
)

// Settings holds effective dynamic parameters for domains.moderation.
// Exported PascalCase field names match camelCase runtimecfg JSON keys automatically without struct tags.
type Settings struct {
	CaseLeaseMinutes           int
	BatchResolveMaxItems       int
	EscalationThreshold        int
	QASamplingRate             float64
	CreditInitialScore         int
	CreditMinScore             int
	CreditMaxScore             int
	CreditRecoveryDays         int
	CreditRecoveryPoints       int
	AppealWindowDays           int
	JuryMinCreditScore         int
	JuryQuorum                 int
	JuryConsensusRatio         float64
	NoteMinRaters              int
	NoteMinHelpfulRatio        float64
	NoteMinClusterHelpfulRatio float64
}

// Defaults returns the baseline moderation configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		CaseLeaseMinutes:           DefaultCaseLeaseMinutes,
		BatchResolveMaxItems:       DefaultBatchResolveMaxItems,
		EscalationThreshold:        DefaultEscalationThreshold,
		QASamplingRate:             DefaultQASamplingRate,
		CreditInitialScore:         DefaultCreditInitialScore,
		CreditMinScore:             DefaultCreditMinScore,
		CreditMaxScore:             DefaultCreditMaxScore,
		CreditRecoveryDays:         DefaultCreditRecoveryDays,
		CreditRecoveryPoints:       DefaultCreditRecoveryPoints,
		AppealWindowDays:           DefaultAppealWindowDays,
		JuryMinCreditScore:         DefaultJuryMinCreditScore,
		JuryQuorum:                 DefaultJuryQuorum,
		JuryConsensusRatio:         DefaultJuryConsensusRatio,
		NoteMinRaters:              DefaultNoteMinRaters,
		NoteMinHelpfulRatio:        DefaultNoteMinHelpfulRatio,
		NoteMinClusterHelpfulRatio: DefaultNoteMinClusterHelpfulRatio,
	}
}

// Load reads namespace "moderation" from reader and clamps out-of-range values to safe bounds.
func Load(ctx context.Context, reader runtimecfg.Reader) Settings {
	def := Defaults()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded)
}

func normalize(s Settings) Settings {
	def := Defaults()
	if s.CaseLeaseMinutes < 1 {
		s.CaseLeaseMinutes = def.CaseLeaseMinutes
	}
	if s.CaseLeaseMinutes > MaxCaseLeaseMinutes {
		s.CaseLeaseMinutes = MaxCaseLeaseMinutes
	}
	if s.BatchResolveMaxItems < 1 {
		s.BatchResolveMaxItems = def.BatchResolveMaxItems
	}
	if s.BatchResolveMaxItems > MaxBatchResolveMaxItems {
		s.BatchResolveMaxItems = MaxBatchResolveMaxItems
	}
	if s.EscalationThreshold < 1 {
		s.EscalationThreshold = def.EscalationThreshold
	}
	if s.EscalationThreshold > MaxEscalationThreshold {
		s.EscalationThreshold = MaxEscalationThreshold
	}
	if s.QASamplingRate <= 0 || s.QASamplingRate > 1 {
		s.QASamplingRate = def.QASamplingRate
	}
	if s.CreditMinScore < 0 {
		s.CreditMinScore = 0
	}
	if s.CreditMaxScore <= s.CreditMinScore {
		s.CreditMaxScore = def.CreditMaxScore
	}
	if s.CreditMaxScore > MaxCreditScoreCap {
		s.CreditMaxScore = MaxCreditScoreCap
	}
	if s.CreditInitialScore < s.CreditMinScore || s.CreditInitialScore > s.CreditMaxScore {
		s.CreditInitialScore = s.CreditMaxScore
	}
	if s.CreditRecoveryDays < 1 {
		s.CreditRecoveryDays = def.CreditRecoveryDays
	}
	if s.CreditRecoveryDays > MaxRecoveryDaysCap {
		s.CreditRecoveryDays = MaxRecoveryDaysCap
	}
	if s.CreditRecoveryPoints < 0 {
		s.CreditRecoveryPoints = def.CreditRecoveryPoints
	}
	if s.CreditRecoveryPoints > s.CreditMaxScore {
		s.CreditRecoveryPoints = s.CreditMaxScore
	}
	if s.AppealWindowDays < 1 {
		s.AppealWindowDays = def.AppealWindowDays
	}
	if s.AppealWindowDays > MaxAppealWindowDaysCap {
		s.AppealWindowDays = MaxAppealWindowDaysCap
	}
	if s.JuryMinCreditScore < s.CreditMinScore {
		s.JuryMinCreditScore = def.JuryMinCreditScore
	}
	if s.JuryMinCreditScore > s.CreditMaxScore {
		s.JuryMinCreditScore = s.CreditMaxScore
	}
	if s.JuryQuorum < 3 {
		s.JuryQuorum = def.JuryQuorum
	}
	if s.JuryQuorum > MaxJuryQuorumCap {
		s.JuryQuorum = MaxJuryQuorumCap
	}
	if s.JuryConsensusRatio <= 0.5 || s.JuryConsensusRatio > 1.0 {
		s.JuryConsensusRatio = def.JuryConsensusRatio
	}
	if s.NoteMinRaters < 2 {
		s.NoteMinRaters = def.NoteMinRaters
	}
	if s.NoteMinRaters > MaxNoteMinRatersCap {
		s.NoteMinRaters = MaxNoteMinRatersCap
	}
	if s.NoteMinHelpfulRatio <= 0.5 || s.NoteMinHelpfulRatio > 1.0 {
		s.NoteMinHelpfulRatio = def.NoteMinHelpfulRatio
	}
	if s.NoteMinClusterHelpfulRatio <= 0.5 || s.NoteMinClusterHelpfulRatio > 1.0 {
		s.NoteMinClusterHelpfulRatio = def.NoteMinClusterHelpfulRatio
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "moderation".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	minTwo := 2.0
	minThree := 3.0
	minRate := 0.01
	minHalf := 0.51
	maxOne := 1.0
	maxLease := float64(MaxCaseLeaseMinutes)
	maxBatch := float64(MaxBatchResolveMaxItems)
	maxEscalation := float64(MaxEscalationThreshold)
	maxCredit := float64(MaxCreditScoreCap)
	maxRecDays := float64(MaxRecoveryDaysCap)
	maxAppealDays := float64(MaxAppealWindowDaysCap)
	maxQuorum := float64(MaxJuryQuorumCap)
	maxNoteRaters := float64(MaxNoteMinRatersCap)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.moderation",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "caseLeaseMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCaseLeaseMinutes,
				Min:            &minOne,
				Max:            &maxLease,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_case_lease_minutes",
			},
			{
				Key:            "batchResolveMaxItems",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultBatchResolveMaxItems,
				Min:            &minOne,
				Max:            &maxBatch,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_batch_resolve_max_items",
			},
			{
				Key:            "escalationThreshold",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultEscalationThreshold,
				Min:            &minOne,
				Max:            &maxEscalation,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_escalation_threshold",
			},
			{
				Key:            "qaSamplingRate",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultQASamplingRate,
				Min:            &minRate,
				Max:            &maxOne,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_qa_sampling_rate",
			},
			{
				Key:            "creditInitialScore",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCreditInitialScore,
				Min:            &minZero,
				Max:            &maxCredit,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_credit_initial_score",
			},
			{
				Key:            "creditMinScore",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCreditMinScore,
				Min:            &minZero,
				Max:            &maxCredit,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_credit_min_score",
			},
			{
				Key:            "creditMaxScore",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCreditMaxScore,
				Min:            &minOne,
				Max:            &maxCredit,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_credit_max_score",
			},
			{
				Key:            "creditRecoveryDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCreditRecoveryDays,
				Min:            &minOne,
				Max:            &maxRecDays,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_credit_recovery_days",
			},
			{
				Key:            "creditRecoveryPoints",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCreditRecoveryPoints,
				Min:            &minZero,
				Max:            &maxCredit,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_credit_recovery_points",
			},
			{
				Key:            "appealWindowDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultAppealWindowDays,
				Min:            &minOne,
				Max:            &maxAppealDays,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_appeal_window_days",
			},
			{
				Key:            "juryMinCreditScore",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultJuryMinCreditScore,
				Min:            &minZero,
				Max:            &maxCredit,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_jury_min_credit_score",
			},
			{
				Key:            "juryQuorum",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultJuryQuorum,
				Min:            &minThree,
				Max:            &maxQuorum,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_jury_quorum",
			},
			{
				Key:            "juryConsensusRatio",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultJuryConsensusRatio,
				Min:            &minHalf,
				Max:            &maxOne,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_jury_consensus_ratio",
			},
			{
				Key:            "noteMinRaters",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultNoteMinRaters,
				Min:            &minTwo,
				Max:            &maxNoteRaters,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_note_min_raters",
			},
			{
				Key:            "noteMinHelpfulRatio",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultNoteMinHelpfulRatio,
				Min:            &minHalf,
				Max:            &maxOne,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_note_min_helpful_ratio",
			},
			{
				Key:            "noteMinClusterHelpfulRatio",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultNoteMinClusterHelpfulRatio,
				Min:            &minHalf,
				Max:            &maxOne,
				HotReload:      true,
				DescriptionKey: "moderation.cfg_note_min_cluster_helpful_ratio",
			},
		},
	}
}

// Package config declares the dynamic runtimecfg schema for namespace "growth"
// and loads normalized leveling, quiz, check-in, coin, and fanclub policies.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

const (
	Namespace = "growth"

	DefaultQuizQuestionCount         = 10
	DefaultQuizPassScore             = 60
	DefaultQuizDurationSeconds       = 1800
	DefaultQuizPassExpReward         = int64(100)
	DefaultCheckinBaseExp            = int64(10)
	DefaultCheckinBaseCoins          = int64(1)
	DefaultCheckinMilestone7Exp      = int64(30)
	DefaultCheckinMilestone7Coins    = int64(2)
	DefaultCheckinMilestone30Exp     = int64(100)
	DefaultCheckinMilestone30Coins   = int64(5)
	DefaultRetroactiveWindowDays     = 7
	DefaultRetroactiveCoinCost       = int64(5)
	DefaultRenameCoinCost            = int64(6)
	DefaultRetroactiveCardCoinCost   = int64(5)
	DefaultFanclubDailyIntimacyCap   = int64(1500)
	DefaultFanclubInactivityDecayDay = 7
	DefaultFanclubDailyDecayAmount   = int64(100)
	DefaultFanclubMaxLevel           = api.MaxFanclubLevel
)

// Settings holds effective dynamic parameters for domains.growth.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	LevelThresholds            []int64
	ExpPerAction               map[string]int64
	DailyExpCaps               map[string]int64
	ActionLevelRequirements    map[string]int
	QuizQuestionCount          int
	QuizPassScore              int
	QuizDurationSeconds        int
	QuizPassExpReward          int64
	CheckinBaseExp             int64
	CheckinBaseCoins           int64
	CheckinMilestone7Exp       int64
	CheckinMilestone7Coins     int64
	CheckinMilestone30Exp      int64
	CheckinMilestone30Coins    int64
	RetroactiveWindowDays      int
	RetroactiveCoinCost        int64
	RenameCoinCost             int64
	RetroactiveCardCoinCost    int64
	FanclubDailyIntimacyCap    int64
	FanclubInactivityDecayDays int
	FanclubDailyDecayAmount    int64
	FanclubMaxLevel            int
}

// Defaults returns fresh baseline growth settings (LV0=0 .. LV6=28800).
func Defaults() Settings {
	return Settings{
		LevelThresholds: []int64{0, 100, 300, 1500, 4500, 10800, 28800},
		ExpPerAction: map[string]int64{
			api.ExpActionLogin:   5,
			api.ExpActionWatch:   5,
			api.ExpActionComment: 5,
			api.ExpActionPublish: 15,
			api.ExpActionCoin:    10,
			api.ExpActionCheckin: 10,
		},
		DailyExpCaps: map[string]int64{
			api.ExpActionLogin:   5,
			api.ExpActionWatch:   10,
			api.ExpActionComment: 15,
			api.ExpActionPublish: 30,
			api.ExpActionCoin:    50,
			api.ExpActionCheckin: 20,
		},
		ActionLevelRequirements: map[string]int{
			"danmaku_advanced": 3,
			"post_link":        2,
			"create_circle":    3,
			"jury_apply":       4,
		},
		QuizQuestionCount:          DefaultQuizQuestionCount,
		QuizPassScore:              DefaultQuizPassScore,
		QuizDurationSeconds:        DefaultQuizDurationSeconds,
		QuizPassExpReward:          DefaultQuizPassExpReward,
		CheckinBaseExp:             DefaultCheckinBaseExp,
		CheckinBaseCoins:           DefaultCheckinBaseCoins,
		CheckinMilestone7Exp:       DefaultCheckinMilestone7Exp,
		CheckinMilestone7Coins:     DefaultCheckinMilestone7Coins,
		CheckinMilestone30Exp:      DefaultCheckinMilestone30Exp,
		CheckinMilestone30Coins:    DefaultCheckinMilestone30Coins,
		RetroactiveWindowDays:      DefaultRetroactiveWindowDays,
		RetroactiveCoinCost:        DefaultRetroactiveCoinCost,
		RenameCoinCost:             DefaultRenameCoinCost,
		RetroactiveCardCoinCost:    DefaultRetroactiveCardCoinCost,
		FanclubDailyIntimacyCap:    DefaultFanclubDailyIntimacyCap,
		FanclubInactivityDecayDays: DefaultFanclubInactivityDecayDay,
		FanclubDailyDecayAmount:    DefaultFanclubDailyDecayAmount,
		FanclubMaxLevel:            DefaultFanclubMaxLevel,
	}
}

// Load reads namespace "growth" from reader and normalizes values into safe operational bounds.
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
	if len(s.LevelThresholds) != api.MaxLevel+1 {
		s.LevelThresholds = def.LevelThresholds
	} else {
		thresholds := make([]int64, api.MaxLevel+1)
		copy(thresholds, s.LevelThresholds)
		thresholds[0] = 0
		valid := true
		for i := 1; i < len(thresholds); i++ {
			if thresholds[i] < thresholds[i-1] {
				valid = false
				break
			}
		}
		if !valid {
			s.LevelThresholds = def.LevelThresholds
		} else {
			s.LevelThresholds = thresholds
		}
	}
	if len(s.ExpPerAction) == 0 {
		s.ExpPerAction = def.ExpPerAction
	}
	if len(s.DailyExpCaps) == 0 {
		s.DailyExpCaps = def.DailyExpCaps
	}
	if len(s.ActionLevelRequirements) == 0 {
		s.ActionLevelRequirements = def.ActionLevelRequirements
	} else {
		cleaned := make(map[string]int, len(s.ActionLevelRequirements))
		for k, v := range s.ActionLevelRequirements {
			if v < api.MinLevel {
				v = api.MinLevel
			}
			if v > api.MaxLevel {
				v = api.MaxLevel
			}
			cleaned[k] = v
		}
		s.ActionLevelRequirements = cleaned
	}
	if s.QuizQuestionCount < 1 || s.QuizQuestionCount > 100 {
		s.QuizQuestionCount = def.QuizQuestionCount
	}
	if s.QuizPassScore < 1 || s.QuizPassScore > 100 {
		s.QuizPassScore = def.QuizPassScore
	}
	if s.QuizDurationSeconds < 30 || s.QuizDurationSeconds > 7200 {
		s.QuizDurationSeconds = def.QuizDurationSeconds
	}
	if s.QuizPassExpReward < 0 || s.QuizPassExpReward > 5000 {
		s.QuizPassExpReward = def.QuizPassExpReward
	}
	if s.CheckinBaseExp < 0 || s.CheckinBaseExp > 500 {
		s.CheckinBaseExp = def.CheckinBaseExp
	}
	if s.CheckinBaseCoins < 0 || s.CheckinBaseCoins > 100 {
		s.CheckinBaseCoins = def.CheckinBaseCoins
	}
	if s.CheckinMilestone7Exp < 0 || s.CheckinMilestone7Exp > 1000 {
		s.CheckinMilestone7Exp = def.CheckinMilestone7Exp
	}
	if s.CheckinMilestone7Coins < 0 || s.CheckinMilestone7Coins > 100 {
		s.CheckinMilestone7Coins = def.CheckinMilestone7Coins
	}
	if s.CheckinMilestone30Exp < 0 || s.CheckinMilestone30Exp > 5000 {
		s.CheckinMilestone30Exp = def.CheckinMilestone30Exp
	}
	if s.CheckinMilestone30Coins < 0 || s.CheckinMilestone30Coins > 200 {
		s.CheckinMilestone30Coins = def.CheckinMilestone30Coins
	}
	if s.RetroactiveWindowDays < 1 || s.RetroactiveWindowDays > 31 {
		s.RetroactiveWindowDays = def.RetroactiveWindowDays
	}
	if s.RetroactiveCoinCost < 1 || s.RetroactiveCoinCost > 500 {
		s.RetroactiveCoinCost = def.RetroactiveCoinCost
	}
	if s.RenameCoinCost < 1 || s.RenameCoinCost > 1000 {
		s.RenameCoinCost = def.RenameCoinCost
	}
	if s.RetroactiveCardCoinCost < 1 || s.RetroactiveCardCoinCost > 1000 {
		s.RetroactiveCardCoinCost = def.RetroactiveCardCoinCost
	}
	if s.FanclubDailyIntimacyCap < 10 || s.FanclubDailyIntimacyCap > 100000 {
		s.FanclubDailyIntimacyCap = def.FanclubDailyIntimacyCap
	}
	if s.FanclubInactivityDecayDays < 1 || s.FanclubInactivityDecayDays > 90 {
		s.FanclubInactivityDecayDays = def.FanclubInactivityDecayDays
	}
	if s.FanclubDailyDecayAmount < 0 || s.FanclubDailyDecayAmount > 10000 {
		s.FanclubDailyDecayAmount = def.FanclubDailyDecayAmount
	}
	if s.FanclubMaxLevel < api.MinFanclubLevel || s.FanclubMaxLevel > 50 {
		s.FanclubMaxLevel = def.FanclubMaxLevel
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "growth".
func SchemaSpec() runtimecfg.SchemaSpec {
	def := Defaults()
	minZero := 0.0
	minOne := 1.0
	minTen := 10.0
	minThirty := 30.0
	max31 := 31.0
	max50 := 50.0
	max90 := 90.0
	max100 := 100.0
	max200 := 200.0
	max500 := 500.0
	max1000 := 1000.0
	max5000 := 5000.0
	max7200 := 7200.0
	max10000 := 10000.0
	max100000 := 100000.0

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.growth",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "levelThresholds",
				Type:           runtimecfg.TypeJSON,
				Default:        def.LevelThresholds,
				HotReload:      true,
				DescriptionKey: "growth.cfg_level_thresholds",
			},
			{
				Key:            "expPerAction",
				Type:           runtimecfg.TypeJSON,
				Default:        def.ExpPerAction,
				HotReload:      true,
				DescriptionKey: "growth.cfg_exp_per_action",
			},
			{
				Key:            "dailyExpCaps",
				Type:           runtimecfg.TypeJSON,
				Default:        def.DailyExpCaps,
				HotReload:      true,
				DescriptionKey: "growth.cfg_daily_exp_caps",
			},
			{
				Key:            "actionLevelRequirements",
				Type:           runtimecfg.TypeJSON,
				Default:        def.ActionLevelRequirements,
				HotReload:      true,
				DescriptionKey: "growth.cfg_action_level_requirements",
			},
			{
				Key:            "quizQuestionCount",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultQuizQuestionCount,
				Min:            &minOne,
				Max:            &max100,
				HotReload:      true,
				DescriptionKey: "growth.cfg_quiz_question_count",
			},
			{
				Key:            "quizPassScore",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultQuizPassScore,
				Min:            &minOne,
				Max:            &max100,
				HotReload:      true,
				DescriptionKey: "growth.cfg_quiz_pass_score",
			},
			{
				Key:            "quizDurationSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultQuizDurationSeconds,
				Min:            &minThirty,
				Max:            &max7200,
				HotReload:      true,
				DescriptionKey: "growth.cfg_quiz_duration_seconds",
			},
			{
				Key:            "quizPassExpReward",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultQuizPassExpReward,
				Min:            &minZero,
				Max:            &max5000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_quiz_pass_exp_reward",
			},
			{
				Key:            "checkinBaseExp",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCheckinBaseExp,
				Min:            &minZero,
				Max:            &max500,
				HotReload:      true,
				DescriptionKey: "growth.cfg_checkin_base_exp",
			},
			{
				Key:            "checkinBaseCoins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCheckinBaseCoins,
				Min:            &minZero,
				Max:            &max100,
				HotReload:      true,
				DescriptionKey: "growth.cfg_checkin_base_coins",
			},
			{
				Key:            "checkinMilestone7Exp",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCheckinMilestone7Exp,
				Min:            &minZero,
				Max:            &max1000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_checkin_milestone7_exp",
			},
			{
				Key:            "checkinMilestone7Coins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCheckinMilestone7Coins,
				Min:            &minZero,
				Max:            &max100,
				HotReload:      true,
				DescriptionKey: "growth.cfg_checkin_milestone7_coins",
			},
			{
				Key:            "checkinMilestone30Exp",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCheckinMilestone30Exp,
				Min:            &minZero,
				Max:            &max5000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_checkin_milestone30_exp",
			},
			{
				Key:            "checkinMilestone30Coins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCheckinMilestone30Coins,
				Min:            &minZero,
				Max:            &max200,
				HotReload:      true,
				DescriptionKey: "growth.cfg_checkin_milestone30_coins",
			},
			{
				Key:            "retroactiveWindowDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRetroactiveWindowDays,
				Min:            &minOne,
				Max:            &max31,
				HotReload:      true,
				DescriptionKey: "growth.cfg_retroactive_window_days",
			},
			{
				Key:            "retroactiveCoinCost",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRetroactiveCoinCost,
				Min:            &minOne,
				Max:            &max500,
				HotReload:      true,
				DescriptionKey: "growth.cfg_retroactive_coin_cost",
			},
			{
				Key:            "renameCoinCost",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRenameCoinCost,
				Min:            &minOne,
				Max:            &max1000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_rename_coin_cost",
			},
			{
				Key:            "retroactiveCardCoinCost",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultRetroactiveCardCoinCost,
				Min:            &minOne,
				Max:            &max1000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_retroactive_card_coin_cost",
			},
			{
				Key:            "fanclubDailyIntimacyCap",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFanclubDailyIntimacyCap,
				Min:            &minTen,
				Max:            &max100000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_fanclub_daily_intimacy_cap",
			},
			{
				Key:            "fanclubInactivityDecayDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFanclubInactivityDecayDay,
				Min:            &minOne,
				Max:            &max90,
				HotReload:      true,
				DescriptionKey: "growth.cfg_fanclub_inactivity_decay_days",
			},
			{
				Key:            "fanclubDailyDecayAmount",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFanclubDailyDecayAmount,
				Min:            &minZero,
				Max:            &max10000,
				HotReload:      true,
				DescriptionKey: "growth.cfg_fanclub_daily_decay_amount",
			},
			{
				Key:            "fanclubMaxLevel",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFanclubMaxLevel,
				Min:            &minOne,
				Max:            &max50,
				HotReload:      true,
				DescriptionKey: "growth.cfg_fanclub_max_level",
			},
		},
	}
}

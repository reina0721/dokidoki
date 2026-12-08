// Package config declares the dynamic runtimecfg schema for namespace "tags"
// and loads normalized site-wide defaults for tag governance, hierarchy, and feeds.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "tags"

	DefaultAutoLockUsageThreshold  = 1000
	MinAutoLockUsageThreshold      = 0
	MaxAutoLockUsageThreshold      = 10000000
	DefaultMaxParentDepth          = 5
	MinParentDepth                 = 1
	MaxParentDepthLimit            = 16
	DefaultMaxParentsPerTag        = 5
	MinParentsPerTag               = 1
	MaxParentsPerTagLimit          = 32
	DefaultMaxSubscriptionsPerUser = 200
	MinSubscriptionsPerUser        = 1
	MaxSubscriptionsPerUserLimit   = 5000
	DefaultMaxFeaturedWorksPerTag  = 50
	MinFeaturedWorksPerTag         = 1
	MaxFeaturedWorksPerTagLimit    = 200
)

// Settings holds effective dynamic configuration for domains.tags.
type Settings struct {
	AllowUserCreateTags     bool
	AutoLockUsageThreshold  int
	MaxParentDepth          int
	MaxParentsPerTag        int
	MaxSubscriptionsPerUser int
	MaxFeaturedWorksPerTag  int
}

// Defaults returns baseline settings when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		AllowUserCreateTags:     true,
		AutoLockUsageThreshold:  DefaultAutoLockUsageThreshold,
		MaxParentDepth:          DefaultMaxParentDepth,
		MaxParentsPerTag:        DefaultMaxParentsPerTag,
		MaxSubscriptionsPerUser: DefaultMaxSubscriptionsPerUser,
		MaxFeaturedWorksPerTag:  DefaultMaxFeaturedWorksPerTag,
	}
}

// Load reads namespace "tags" from reader, falling back to normalized defaults.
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
	if s.AutoLockUsageThreshold < MinAutoLockUsageThreshold {
		s.AutoLockUsageThreshold = def.AutoLockUsageThreshold
	}
	if s.AutoLockUsageThreshold > MaxAutoLockUsageThreshold {
		s.AutoLockUsageThreshold = MaxAutoLockUsageThreshold
	}
	if s.MaxParentDepth < MinParentDepth {
		s.MaxParentDepth = def.MaxParentDepth
	}
	if s.MaxParentDepth > MaxParentDepthLimit {
		s.MaxParentDepth = MaxParentDepthLimit
	}
	if s.MaxParentsPerTag < MinParentsPerTag {
		s.MaxParentsPerTag = def.MaxParentsPerTag
	}
	if s.MaxParentsPerTag > MaxParentsPerTagLimit {
		s.MaxParentsPerTag = MaxParentsPerTagLimit
	}
	if s.MaxSubscriptionsPerUser < MinSubscriptionsPerUser {
		s.MaxSubscriptionsPerUser = def.MaxSubscriptionsPerUser
	}
	if s.MaxSubscriptionsPerUser > MaxSubscriptionsPerUserLimit {
		s.MaxSubscriptionsPerUser = MaxSubscriptionsPerUserLimit
	}
	if s.MaxFeaturedWorksPerTag < MinFeaturedWorksPerTag {
		s.MaxFeaturedWorksPerTag = def.MaxFeaturedWorksPerTag
	}
	if s.MaxFeaturedWorksPerTag > MaxFeaturedWorksPerTagLimit {
		s.MaxFeaturedWorksPerTag = MaxFeaturedWorksPerTagLimit
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "tags".
func SchemaSpec() runtimecfg.SchemaSpec {
	minAutoLock := float64(MinAutoLockUsageThreshold)
	maxAutoLock := float64(MaxAutoLockUsageThreshold)
	minDepth := float64(MinParentDepth)
	maxDepth := float64(MaxParentDepthLimit)
	minParents := float64(MinParentsPerTag)
	maxParents := float64(MaxParentsPerTagLimit)
	minSubs := float64(MinSubscriptionsPerUser)
	maxSubs := float64(MaxSubscriptionsPerUserLimit)
	minFeatured := float64(MinFeaturedWorksPerTag)
	maxFeatured := float64(MaxFeaturedWorksPerTagLimit)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.tags",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:        "allowUserCreateTags",
				Type:       runtimecfg.TypeBool,
				Default:    true,
				HotReload:  true,
				ReloadMode: runtimecfg.ReloadHot,
				Group:      "governance",
			},
			{
				Key:        "autoLockUsageThreshold",
				Type:       runtimecfg.TypeInt,
				Default:    DefaultAutoLockUsageThreshold,
				Min:        &minAutoLock,
				Max:        &maxAutoLock,
				HotReload:  true,
				ReloadMode: runtimecfg.ReloadHot,
				Group:      "governance",
			},
			{
				Key:        "maxParentDepth",
				Type:       runtimecfg.TypeInt,
				Default:    DefaultMaxParentDepth,
				Min:        &minDepth,
				Max:        &maxDepth,
				HotReload:  true,
				ReloadMode: runtimecfg.ReloadHot,
				Group:      "hierarchy",
			},
			{
				Key:        "maxParentsPerTag",
				Type:       runtimecfg.TypeInt,
				Default:    DefaultMaxParentsPerTag,
				Min:        &minParents,
				Max:        &maxParents,
				HotReload:  true,
				ReloadMode: runtimecfg.ReloadHot,
				Group:      "hierarchy",
			},
			{
				Key:        "maxSubscriptionsPerUser",
				Type:       runtimecfg.TypeInt,
				Default:    DefaultMaxSubscriptionsPerUser,
				Min:        &minSubs,
				Max:        &maxSubs,
				HotReload:  true,
				ReloadMode: runtimecfg.ReloadHot,
				Group:      "subscriptions",
			},
			{
				Key:        "maxFeaturedWorksPerTag",
				Type:       runtimecfg.TypeInt,
				Default:    DefaultMaxFeaturedWorksPerTag,
				Min:        &minFeatured,
				Max:        &maxFeatured,
				HotReload:  true,
				ReloadMode: runtimecfg.ReloadHot,
				Group:      "curation",
			},
		},
	}
}

package relay

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	eventbusport "github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

// ScopedSubscription pairs one normalized Subscription with the ConsumerScope that registered it.
type ScopedSubscription struct {
	Scope spi.ConsumerScope
	Sub   eventbusport.Subscription
}

// SubscriberCollection collects domain event subscriptions during assembly.
type SubscriberCollection struct {
	mu      sync.RWMutex
	entries []ScopedSubscription
	byID    map[string]bool
	sealed  bool
}

// NewSubscriberCollection constructs an empty SubscriberCollection.
func NewSubscriberCollection() *SubscriberCollection {
	return &SubscriberCollection{
		byID: map[string]bool{},
	}
}

// SubscriptionID returns the stable submission identity of sub.
func (c *SubscriberCollection) SubscriptionID(sub eventbusport.Subscription) string {
	return strings.TrimSpace(sub.ID)
}

// AddSubscription registers an unscoped domain event subscription.
func (c *SubscriberCollection) AddSubscription(sub eventbusport.Subscription) error {
	return c.AddScopedSubscription(spi.ConsumerScope{}, sub)
}

// AddScopedSubscription validates and registers sub tagged with its contributing ConsumerScope.
func (c *SubscriberCollection) AddScopedSubscription(scope spi.ConsumerScope, sub eventbusport.Subscription) error {
	id := strings.TrimSpace(sub.ID)
	if id == "" {
		return errors.New("eventbus subscription requires non-empty ID")
	}
	topic := strings.TrimSpace(sub.Topic)
	if !validTopicPattern(topic) {
		return fmt.Errorf("eventbus subscription %q has invalid topic pattern %q", id, sub.Topic)
	}
	if sub.Handle == nil {
		return fmt.Errorf("eventbus subscription %q requires non-nil handler", id)
	}
	if sub.MaxRetries < 0 {
		return fmt.Errorf("eventbus subscription %q has negative MaxRetries %d", id, sub.MaxRetries)
	}

	consumer := strings.TrimSpace(sub.Consumer)
	if consumer == "" {
		consumer = scopeOwner(scope)
	}
	if scope.ManifestID == "" && consumer != "" {
		scope.ManifestID = consumer
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return errors.New("eventbus subscriber collection is sealed")
	}
	if c.byID[id] {
		return fmt.Errorf("%w: %s", eventbusport.ErrDuplicateSubscriber, id)
	}

	cp := sub
	cp.ID = id
	cp.Topic = topic
	cp.Consumer = consumer
	c.byID[id] = true
	c.entries = append(c.entries, ScopedSubscription{
		Scope: scope,
		Sub:   cp,
	})
	return nil
}

// Freeze seals the collection and returns all subscriptions sorted deterministically by ID.
func (c *SubscriberCollection) Freeze() []ScopedSubscription {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	return c.sortedLocked()
}

// Snapshot returns a deterministic sorted copy of all registered subscriptions.
func (c *SubscriberCollection) Snapshot() []ScopedSubscription {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sortedLocked()
}

func (c *SubscriberCollection) sortedLocked() []ScopedSubscription {
	ordered := slices.Clone(c.entries)
	slices.SortFunc(ordered, func(a, b ScopedSubscription) int {
		return strings.Compare(a.Sub.ID, b.Sub.ID)
	})
	return ordered
}

func validTopicPattern(pattern string) bool {
	if pattern == "" {
		return false
	}
	if !strings.Contains(pattern, "*") {
		return true
	}
	if pattern == "*" {
		return true
	}
	if !strings.HasSuffix(pattern, ".*") {
		return false
	}
	prefix := strings.TrimSuffix(pattern, ".*")
	return prefix != "" && !strings.Contains(prefix, "*")
}

func topicMatches(pattern, topic string) bool {
	if pattern == topic || pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(topic, prefix)
	}
	return false
}

func scopeOwner(scope spi.ConsumerScope) string {
	if id := strings.TrimSpace(scope.ManifestID); id != "" {
		return id
	}
	if id := strings.TrimSpace(scope.UnitID); id != "" {
		return id
	}
	return ""
}

package broker

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/grammar"
	"github.com/dmsRosa6/Chirp/uuid"
)

// Broker owns the topics and routes publishes to subscribers.
//
// Topics are created explicitly. A subscription is either to one existing
// topic, or to a pattern such as "foo.*", which covers every topic under
// "foo", including ones created later.
type Broker struct {
	cfg    Config
	nextID atomic.Uint64

	// mu guards topics and patterns. Lock order: Broker.mu, then Session.mu.
	mu       sync.RWMutex
	topics   map[string]map[subKey]*Subscription
	patterns map[subKey]*Subscription
}

func NewBroker(cfg Config) *Broker {
	if cfg.OutBuffer <= 0 {
		cfg.OutBuffer = DefaultOutBuffer
	}
	if cfg.Logger == nil {
		cfg.Logger = nopLogger{}
	}
	return &Broker{
		cfg:      cfg,
		topics:   make(map[string]map[subKey]*Subscription),
		patterns: make(map[subKey]*Subscription),
	}
}

// SkipAuth reports whether sessions may skip LOGIN.
func (b *Broker) SkipAuth() bool { return b.cfg.SkipAuth }

// AddTopic creates a topic. The name must already be validated.
func (b *Broker) AddTopic(topic string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.topics[topic]; ok {
		return fmt.Errorf("%w: %s", chirperr.ErrTopicExists, topic)
	}
	b.topics[topic] = make(map[subKey]*Subscription)
	return nil
}

// TopicExists reports whether the topic has been created.
func (b *Broker) TopicExists(topic string) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()

	_, ok := b.topics[topic]
	return ok
}

// Subscribe registers the session under subID, to a topic or a pattern. Both
// must already be validated. A topic must exist; a pattern need not match
// anything yet.
func (b *Broker) Subscribe(s *Session, target, subID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub := &Subscription{ID: subID, Target: target, session: s}
	if !sub.isPattern() {
		if _, ok := b.topics[target]; !ok {
			return fmt.Errorf("%w: %s", chirperr.ErrNoTopic, target)
		}
	}
	if err := s.addSub(sub); err != nil {
		return err
	}

	if sub.isPattern() {
		b.patterns[sub.key()] = sub
	} else {
		b.topics[target][sub.key()] = sub
	}
	return nil
}

// Unsubscribe removes the session's subscription with this id.
func (b *Broker) Unsubscribe(s *Session, subID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub, ok := s.takeSub(subID)
	if !ok {
		return chirperr.ErrNoSub
	}
	b.removeLocked(sub)
	return nil
}

// Publish sends the payload to everyone subscribed to the topic, directly or
// through a pattern, and returns the number of deliveries. A topic without
// subscribers is fine. Publish never waits for a subscriber.
func (b *Broker) Publish(topic, payload string) (int, error) {
	targets, err := b.targets(topic)
	if err != nil {
		return 0, err
	}

	msg := Message{
		Topic: topic,
		Body:  payload,
		Time:  time.Now().UnixNano(),
		ID:    uuid.NewV7(),
	}
	// Outside the lock: delivering may close a slow session, which locks mu.
	for _, sub := range targets {
		sub.deliver(msg)
	}
	return len(targets), nil
}

// targets takes a snapshot of who should receive a publish to topic.
func (b *Broker) targets(topic string) ([]*Subscription, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	exact, ok := b.topics[topic]
	if !ok {
		return nil, fmt.Errorf("%w: %s", chirperr.ErrNoTopic, topic)
	}

	out := make([]*Subscription, 0, len(exact))
	for _, sub := range exact {
		out = append(out, sub)
	}
	for _, sub := range b.patterns {
		prefix := strings.TrimSuffix(sub.Target, grammar.TopicWildcard)
		if strings.HasPrefix(topic, prefix) {
			out = append(out, sub)
		}
	}
	return out, nil
}

// TopicCount is the number of topics.
func (b *Broker) TopicCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.topics)
}

// SubscriptionCount is the number of live subscriptions across all sessions.
func (b *Broker) SubscriptionCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()

	n := len(b.patterns)
	for _, subs := range b.topics {
		n += len(subs)
	}
	return n
}

// detach removes the subscriptions of a closing session.
func (b *Broker) detach(subs map[string]*Subscription) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, sub := range subs {
		b.removeLocked(sub)
	}
}

// removeLocked must be called with mu held for writing.
func (b *Broker) removeLocked(sub *Subscription) {
	if sub.isPattern() {
		delete(b.patterns, sub.key())
		return
	}
	delete(b.topics[sub.Target], sub.key())
}

package core

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dmsRosa6/Chirp/data_structs"
	"github.com/dmsRosa6/Chirp/grammar"
	"github.com/dmsRosa6/Chirp/model"
)

// DefaultOutBuffer is how many frames may wait to be written to one session
// before it counts as a slow consumer.
const DefaultOutBuffer = 256

var (
	ErrSubjectExists = errors.New("subject already exists")
	ErrNoSuchSubject = errors.New("no such subject")
)

// Config tunes the broker. Zero values mean defaults.
type Config struct {
	OutBuffer int
}

// Broker owns every subject and routes publishes to their subscribers.
//
// Subjects are created and dropped explicitly. They live in a trie keyed by
// their concrete path; SUB attaches to exactly one existing subject, while
// PUB (and GET) take a pattern that is resolved against the subjects that
// exist at that moment.
//
// All state is guarded by one lock (mu). The trie and the entries inside it
// have no locks of their own.
type Broker struct {
	cfg    Config
	nextID atomic.Uint64

	mu       sync.RWMutex // guards trie, subjects and count
	trie     *data_structs.Trie[*subjectEntry]
	subjects int
	count    int
}

func NewBroker(cfg Config) *Broker {
	if cfg.OutBuffer <= 0 {
		cfg.OutBuffer = DefaultOutBuffer
	}
	return &Broker{
		cfg:  cfg,
		trie: data_structs.NewTrie[*subjectEntry](grammar.SubjectDelimiter, grammar.SubjectWildcard),
	}
}

// AddSubject creates a subject. The caller is expected to have validated it
// as a concrete subject.
func (b *Broker) AddSubject(subject string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.trie.FindOne(subject); ok {
		return fmt.Errorf("%w: %s", ErrSubjectExists, subject)
	}
	b.trie.Add(subject, newSubjectEntry(subject))
	b.subjects++
	return nil
}

// DropSubject deletes a subject and every subscription attached to it. The
// affected sessions stay connected; their sub ids become free again. Other
// subjects, including ones nested under this one ("a" vs "a.b"), are untouched.
func (b *Broker) DropSubject(subject string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	e, ok := b.trie.FindOne(subject)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoSuchSubject, subject)
	}
	entry := *e

	// Lock order is always broker.mu then session.mu (Subscribe does the same).
	for _, sub := range entry.all(nil) {
		sub.Session.dropSub(sub)
	}
	b.count -= entry.size()
	b.subjects--
	b.trie.Remove(subject)
	return nil
}

// Get describes every subject the pattern covers, sorted by name.
func (b *Broker) Get(pattern string) ([]model.Subject, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	entries := b.trie.Match(pattern)
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoSuchSubject, pattern)
	}

	out := make([]model.Subject, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Subject < out[j].Subject })
	return out, nil
}

// Subscribe attaches the session to an existing subject under subID,
// optionally as a member of groupID. The caller is expected to have
// validated the subject and both ids.
func (b *Broker) Subscribe(s *Session, subject, subID, groupID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	e, ok := b.trie.FindOne(subject)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoSuchSubject, subject)
	}

	sub := &Subscription{ID: subID, Subject: subject, Group: groupID, Session: s}
	if err := s.addSub(sub); err != nil {
		return err
	}
	if err := (*e).add(sub); err != nil {
		s.takeSub(subID) // undo the session side so the id isn't leaked
		return err
	}

	b.count++
	return nil
}

// Unsubscribe removes the session's subscription with this id.
func (b *Broker) Unsubscribe(s *Session, subID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub, ok := s.takeSub(subID)
	if !ok {
		return ErrNoSuchSubscription
	}
	b.detachLocked(sub)
	return nil
}

// Publish delivers the payload to the subscribers of every subject the
// pattern covers and returns how many deliveries that was. Each message
// carries the concrete subject it was delivered for, not the pattern.
//
// It fails with ErrNoSuchSubject if the pattern covers no subject at all; a
// subject with no subscribers is fine. Delivery never blocks.
func (b *Broker) Publish(pattern, payload string) (int, error) {
	now := time.Now().UnixNano()

	type delivery struct {
		sub *Subscription
		msg Message
	}
	var out []delivery

	// Snapshot under the lock, deliver outside it: Push may close a slow
	// session, which takes the lock again.
	b.mu.RLock()
	entries := b.trie.Match(pattern)
	if len(entries) == 0 {
		b.mu.RUnlock()
		return 0, fmt.Errorf("%w: %s", ErrNoSuchSubject, pattern)
	}
	var targets []*Subscription
	for _, e := range entries {
		msg := Message{Subject: e.subject, Body: payload, Time: now}
		targets = e.targets(targets[:0])
		for _, sub := range targets {
			out = append(out, delivery{sub: sub, msg: msg})
		}
	}
	b.mu.RUnlock()

	for _, d := range out {
		d.sub.deliver(d.msg)
	}
	return len(out), nil
}

// SubscriptionCount is the number of live subscriptions across all sessions.
func (b *Broker) SubscriptionCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.count
}

// SubjectCount is the number of subjects that exist.
func (b *Broker) SubjectCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.subjects
}

// detachAll removes subscriptions of a closing session.
func (b *Broker) detachAll(subs []*Subscription) {
	if len(subs) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, sub := range subs {
		b.detachLocked(sub)
	}
}

// detachLocked must be called with b.mu held for writing. Subjects stay
// after their last subscriber leaves; only DropSubject removes them.
func (b *Broker) detachLocked(sub *Subscription) {
	e, ok := b.trie.FindOne(sub.Subject)
	if !ok {
		return // subject was dropped; DropSubject already did the accounting
	}
	if (*e).remove(sub) {
		b.count--
	}
}

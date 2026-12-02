package broker

import (
	"sort"

	"github.com/dmsRosa6/Chirp/model"
)

// subjectEntry is everything the broker keeps for one subject: the
// subscriptions attached to it. It is the value stored in the trie, so its
// existence is what makes the subject exist.
//
// Not safe for concurrent use; Broker.mu guards it.
type subjectEntry struct {
	subject string
	subs    map[subKey]*Subscription // plain subscriptions: each gets every message
	groups  map[string]*Group        // groups: one member gets each message
}

func newSubjectEntry(subject string) *subjectEntry {
	return &subjectEntry{
		subject: subject,
		subs:    make(map[subKey]*Subscription),
		groups:  make(map[string]*Group),
	}
}

// add attaches sub, into its group when it names one.
func (e *subjectEntry) add(sub *Subscription) error {
	if sub.Group == "" {
		e.subs[sub.key()] = sub
		return nil
	}
	g, ok := e.groups[sub.Group]
	if !ok {
		g = NewGroup(sub.Group, e.subject)
	}
	if err := g.AddSubscription(sub.key(), sub); err != nil {
		return err
	}
	// Only registered after a successful add, so a failure never leaves an
	// empty group behind.
	e.groups[sub.Group] = g
	return nil
}

// remove detaches sub and reports whether it was attached. A group that
// loses its last member is removed.
func (e *subjectEntry) remove(sub *Subscription) bool {
	if sub.Group == "" {
		if _, ok := e.subs[sub.key()]; !ok {
			return false
		}
		delete(e.subs, sub.key())
		return true
	}
	g, ok := e.groups[sub.Group]
	if !ok || !g.RemoveSubscription(sub.key()) {
		return false
	}
	if g.Len() == 0 {
		delete(e.groups, sub.Group)
	}
	return true
}

// targets appends who should receive one message: every plain subscription,
// plus one random member per group.
func (e *subjectEntry) targets(dst []*Subscription) []*Subscription {
	for _, sub := range e.subs {
		dst = append(dst, sub)
	}
	for _, g := range e.groups {
		if sub := g.GetRandom(); sub != nil {
			dst = append(dst, sub)
		}
	}
	return dst
}

// all appends every subscription, group members included.
func (e *subjectEntry) all(dst []*Subscription) []*Subscription {
	for _, sub := range e.subs {
		dst = append(dst, sub)
	}
	for _, g := range e.groups {
		for _, sub := range g.subs {
			dst = append(dst, sub)
		}
	}
	return dst
}

func (e *subjectEntry) size() int {
	n := len(e.subs)
	for _, g := range e.groups {
		n += g.Len()
	}
	return n
}

func (e *subjectEntry) snapshot() model.Subject {
	out := model.Subject{Subject: e.subject}

	for _, s := range e.subs {
		out.Subscribers = append(out.Subscribers, model.Subscriber{
			SessionID: s.Session.ID(),
			ID:        s.ID,
		})
	}
	sortSubscribers(out.Subscribers)

	for id, g := range e.groups {
		mg := model.Group{ID: id}
		for _, s := range g.subs {
			mg.Subscribers = append(mg.Subscribers, model.Subscriber{
				SessionID: s.Session.ID(),
				ID:        s.ID,
			})
		}
		sortSubscribers(mg.Subscribers)
		out.Groups = append(out.Groups, mg)
	}
	sort.Slice(out.Groups, func(i, j int) bool { return out.Groups[i].ID < out.Groups[j].ID })

	return out
}

func sortSubscribers(s []model.Subscriber) {
	sort.Slice(s, func(i, j int) bool {
		if s[i].SessionID != s[j].SessionID {
			return s[i].SessionID < s[j].SessionID
		}
		return s[i].ID < s[j].ID
	})
}

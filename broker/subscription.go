package broker

import (
	"strings"

	"github.com/dmsRosa6/Chirp/grammar"
)

// Subscription is one SUB call.
type Subscription struct {
	ID         string
	Target     string // a topic, or a pattern ending in the wildcard
	subscriber Subscriber
}

// subKey identifies a subscription in the broker, since ids are only unique
// within a subscriber.
type subKey struct {
	subscriber uint64
	id         string
}

func (s *Subscription) key() subKey {
	return subKey{subscriber: s.subscriber.ID(), id: s.ID}
}

func (s *Subscription) isPattern() bool {
	return strings.HasSuffix(s.Target, grammar.TopicWildcard)
}

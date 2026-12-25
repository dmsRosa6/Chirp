package broker

import (
	"bytes"
	"strings"

	"github.com/dmsRosa6/Chirp/grammar"
	"github.com/dmsRosa6/Chirp/wire"
)

// / Subscription is one SUB call.
type Subscription struct {
	ID      string
	Target  string // a topic, or a pattern ending in the wildcard
	session *Session
}

// subKey identifies a subscription in the broker, since ids are only unique
// within a session.
type subKey struct {
	session uint64
	id      string
}

func (s *Subscription) key() subKey {
	return subKey{session: s.session.id, id: s.ID}
}

func (s *Subscription) isPattern() bool {
	return strings.HasSuffix(s.Target, grammar.TopicWildcard)
}

// deliver queues the message on the session without blocking.
func (s *Subscription) deliver(msg Message) {
	var b bytes.Buffer
	// Writing to a bytes.Buffer cannot fail.
	_ = wire.WritePushMessage(&b, s.ID, msg.Topic, msg.ID.String(), msg.Body)
	s.session.push(b.Bytes())
}

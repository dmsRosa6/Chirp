// Package command turns one parsed frame into one handler call.
package command

import (
	"github.com/dmsRosa6/Chirp/auth"
	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/grammar"
	"github.com/dmsRosa6/Chirp/session"
	"github.com/dmsRosa6/Chirp/state"
	"github.com/dmsRosa6/Chirp/wire"
)

// Dispatcher runs commands. It is shared by all connections.
type Dispatcher struct {
	auth *auth.Authenticator
}

func New(a *auth.Authenticator) *Dispatcher { return &Dispatcher{auth: a} }

type handler func(d *Dispatcher, s *session.Session, args []string) error

var handlers = map[grammar.Command]handler{
	grammar.Ping:   (*Dispatcher).ping,
	grammar.Login:  (*Dispatcher).login,
	grammar.Chirp:  (*Dispatcher).hello,
	grammar.Create: (*Dispatcher).create,
	grammar.Exists: (*Dispatcher).exists,
	grammar.Pub:    (*Dispatcher).pub,
	grammar.Sub:    (*Dispatcher).sub,
	grammar.Unsub:  (*Dispatcher).unsub,
}

func (d *Dispatcher) ping(s *session.Session, args []string) error {
	return s.Simple("PNG")
}

// CHIRP <version>: the handshake. A wrong version ends the connection.
func (d *Dispatcher) hello(s *session.Session, args []string) error {
	if s.State() != state.New {
		return s.Err(chirpError.ProtocolErrf(chirpError.CodeBadArg, "already greeted"))
	}
	if args[0] != wire.ProtocolVersion {
		err := chirpError.ProtocolErrf(chirpError.CodeVersion, "unsupported version, want %s", wire.ProtocolVersion)
		_ = s.Err(err)
		return err
	}
	if d.auth.Required() {
		s.SetState(state.Ready)
	} else {
		s.SetState(state.Authed)
	}
	return s.Simple("OK")
}

// LOGIN <user> <password>
func (d *Dispatcher) login(s *session.Session, args []string) error {
	if !d.auth.Required() {
		return s.Simple("NOAUTH")
	}
	if !d.auth.Check(args[0], args[1]) {
		return s.Err(chirpError.ProtocolErrf(chirpError.CodeAuth, "invalid credentials"))
	}
	s.SetState(state.Authed)
	return s.Simple("OK")
}

// CREATE <topic>: create a topic. Topics must exist before anyone can SUB to
// them or PUB to them.
func (d *Dispatcher) create(s *session.Session, args []string) error {
	topic := args[0]
	if err := grammar.ValidateTopic(topic); err != nil {
		return s.Err(err)
	}
	if err := s.Broker().AddTopic(topic); err != nil {
		return s.Err(err)
	}
	return s.OK()
}

// EXISTS <topic>: :1 if the topic has been created, :0 if not. A missing
// topic is an answer, not an error.
func (d *Dispatcher) exists(s *session.Session, args []string) error {
	topic := args[0]
	if err := grammar.ValidateTopic(topic); err != nil {
		return s.Err(err)
	}
	if s.Broker().TopicExists(topic) {
		return s.Int(1)
	}
	return s.Int(0)
}

// PUB <topic> <payload>: publish to one existing topic. A topic that does
// not exist is an error (likely a typo). No subscribers is fine: the message
// is dropped.
func (d *Dispatcher) pub(s *session.Session, args []string) error {
	topic, payload := args[0], args[1]
	if err := grammar.ValidateTopic(topic); err != nil {
		return s.Err(err)
	}
	if _, err := s.Broker().Publish(topic, payload); err != nil {
		return s.Err(err)
	}
	return s.OK()
}

// SUB <pattern> <sub_id>: attach to every existing topic the pattern matches.
func (d *Dispatcher) sub(s *session.Session, args []string) error {
	pattern, subID := args[0], args[1]
	if err := grammar.ValidatePattern(pattern); err != nil {
		return s.Err(err)
	}
	if err := grammar.ValidateSubID(subID); err != nil {
		return s.Err(err)
	}
	if err := s.Broker().Subscribe(s, pattern, subID); err != nil {
		return s.Err(err)
	}
	return s.OK()
}

// UNSUB <sub_id>
func (d *Dispatcher) unsub(s *session.Session, args []string) error {
	if err := s.Broker().Unsubscribe(s, args[0]); err != nil {
		return s.Err(err)
	}
	return s.OK()
}

// Dispatch runs one command. An error means the connection must end.
func (d *Dispatcher) Dispatch(s *session.Session, frame []string) error {
	if len(frame) == 0 {
		return nil
	}

	command, spec, ok := grammar.Lookup(frame[0])
	if !ok {
		return s.Err(chirpError.ErrNoCommand)
	}
	// Before Check, so a client that hasn't logged in learns nothing about
	// the argument rules.
	if err := spec.Gate(s.State()); err != nil {
		return s.Err(err)
	}
	args := frame[1:]
	// Check returns a BADARG protocol error, which Err sends as is.
	if err := spec.Check(args); err != nil {
		return s.Err(err)
	}
	h, ok := handlers[command]
	if !ok {
		return s.Err(chirpError.ErrNotImplemented)
	}
	return h(d, s, args)
}

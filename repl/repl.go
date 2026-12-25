package repl

import (
	"bufio"
	"strings"

	"github.com/dmsRosa6/Chirp/broker"
	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/grammar"
	"github.com/dmsRosa6/Chirp/wire"
)

type Handler func(s *broker.Session, args []string) error

var handlers = map[grammar.Command]Handler{
	grammar.Ping:   handlePing,
	grammar.Login:  handleLogin,
	grammar.Chirp:  handleHello,
	grammar.Create: handleCreate,
	grammar.Exists: handleExists,
	grammar.Pub:    handlePub,
	grammar.Sub:    handleSub,
	grammar.Unsub:  handleUnsub,
}

func handlePing(s *broker.Session, args []string) error {
	return s.Simple("PONG")
}

func handleHello(s *broker.Session, args []string) error {
	return s.Simple("Hi")
}

func handleLogin(s *broker.Session, args []string) error {
	return s.Simple("Logged in")
}

// CREATE <topic>: create a topic. Topics must exist before anyone can SUB to
// them or PUB to them.
func handleCreate(s *broker.Session, args []string) error {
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
func handleExists(s *broker.Session, args []string) error {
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
func handlePub(s *broker.Session, args []string) error {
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
func handleSub(s *broker.Session, args []string) error {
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
func handleUnsub(s *broker.Session, args []string) error {
	if err := s.Broker().Unsubscribe(s, args[0]); err != nil {
		return s.Err(err)
	}
	return s.OK()
}

// Serve is the read-eval-reply loop for one connection. It returns when the
// connection ends (io.EOF on a clean disconnect) or a reply can't be queued.
func Serve(s *broker.Session, r *bufio.Reader) error {
	for {
		frame, err := wire.ReadCommand(r)
		if err != nil {
			if wire.IsProtocolError(err) {
				_ = s.Err(err)
			}
			return err
		}
		if len(frame) == 0 {
			continue
		}

		spec, ok := grammar.Lookup(frame[0])
		if !ok {
			if err := s.ErrWithMsg(chirpError.ErrNoCommand, strings.ToUpper(frame[0])); err != nil {
				return err
			}
			continue
		}
		args := frame[1:]
		if err := spec.Check(args); err != nil {
			// Check returns a BADARG protocol error, which Err sends as is.
			if werr := s.Err(err); werr != nil {
				return werr
			}
			continue
		}

		h, ok := handlers[spec.Name]
		if !ok {
			if err := s.ErrWithMsg(chirpError.ErrNotImplemented, spec.Name); err != nil {
				return err
			}
			continue
		}
		if err := h(s, args); err != nil {
			return err
		}
	}
}

package repl

import (
	"bufio"
	"encoding/json"
	"strings"

	"github.com/dmsRosa6/Chirp/core"
	"github.com/dmsRosa6/Chirp/grammar"
	"github.com/dmsRosa6/Chirp/wire"
)

// Handler runs one validated command. It replies through the session; it
// never writes to the socket. A returned error ends the connection.
type Handler func(s *core.Session, args []string) error

var handlers = map[string]Handler{
	"PING":    handlePing,
	"HELP":    handleHelp,
	"CHANNEL": handleChannel,
	"DROP":    handleDrop,
	"GET":     handleGet,
	"PUB":     handlePub,
	"SUB":     handleSub,
	"UNSUB":   handleUnsub,
}

func handlePing(s *core.Session, args []string) error {
	return s.Simple("PONG")
}

func handleHelp(s *core.Session, args []string) error {
	b, err := json.MarshalIndent(grammar.GetCommands(), "", "  ")
	if err != nil {
		return s.Err(err.Error())
	}
	return s.Bulk(string(b))
}

// CHANNEL <subject>: create a subject. Subjects must exist before anyone can
// SUB to them or PUB to them.
func handleChannel(s *core.Session, args []string) error {
	subject := args[0]
	if err := grammar.ValidateSubject(subject); err != nil {
		return s.Err(err.Error())
	}
	if err := s.Broker().AddSubject(subject); err != nil {
		return s.Err(err.Error())
	}
	return s.OK()
}

// DROP <subject>: delete a subject and every subscription on it. Takes a
// concrete subject on purpose, so a pattern can never wipe several at once.
func handleDrop(s *core.Session, args []string) error {
	subject := args[0]
	if err := grammar.ValidateSubject(subject); err != nil {
		return s.Err(err.Error())
	}
	if err := s.Broker().DropSubject(subject); err != nil {
		return s.Err(err.Error())
	}
	return s.OK()
}

// GET <pattern>: describe every subject the pattern covers, as a JSON array.
func handleGet(s *core.Session, args []string) error {
	pattern := args[0]
	if err := grammar.ValidatePattern(pattern); err != nil {
		return s.Err(err.Error())
	}
	info, err := s.Broker().Get(pattern)
	if err != nil {
		return s.Err(err.Error())
	}
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return s.Err(err.Error())
	}
	return s.Bulk(string(b))
}

// PUB <pattern> <payload>: publish to every existing subject the pattern
// covers. A pattern that covers nothing is an error (likely a typo).
func handlePub(s *core.Session, args []string) error {
	pattern, payload := args[0], args[1]
	if err := grammar.ValidatePattern(pattern); err != nil {
		return s.Err(err.Error())
	}
	if _, err := s.Broker().Publish(pattern, payload); err != nil {
		return s.Err(err.Error())
	}
	return s.OK()
}

// SUB <subject> <sub_id> [group_id]: attach to one existing subject.
func handleSub(s *core.Session, args []string) error {
	subject, subID := args[0], args[1]
	var groupID string
	if len(args) == 3 {
		groupID = args[2]
		if err := grammar.ValidateGroupID(groupID); err != nil {
			return s.Err(err.Error())
		}
	}
	if err := grammar.ValidateSubject(subject); err != nil {
		return s.Err(err.Error())
	}
	if err := grammar.ValidateSubID(subID); err != nil {
		return s.Err(err.Error())
	}
	if err := s.Broker().Subscribe(s, subject, subID, groupID); err != nil {
		return s.Err(err.Error())
	}
	return s.OK()
}

// UNSUB <sub_id>
func handleUnsub(s *core.Session, args []string) error {
	if err := s.Broker().Unsubscribe(s, args[0]); err != nil {
		return s.Err(err.Error())
	}
	return s.OK()
}

// Serve is the read-eval-reply loop for one connection. It returns when the
// connection ends (io.EOF on a clean disconnect) or a reply can't be queued.
func Serve(s *core.Session, r *bufio.Reader) error {
	for {
		frame, err := wire.ReadCommand(r)
		if err != nil {
			if wire.IsProtocolError(err) {
				_ = s.Err(err.Error())
			}
			return err
		}
		if len(frame) == 0 {
			continue
		}

		spec, ok := grammar.Lookup(frame[0])
		if !ok {
			if err := s.Err("unknown command: " + strings.ToUpper(frame[0])); err != nil {
				return err
			}
			continue
		}
		args := frame[1:]
		if len(args) < spec.MinArgs || len(args) > spec.MaxArgs {
			if err := s.Err("usage: " + spec.Usage); err != nil {
				return err
			}
			continue
		}

		h, ok := handlers[spec.Name]
		if !ok {
			if err := s.Err("not implemented: " + spec.Name); err != nil {
				return err
			}
			continue
		}
		if err := h(s, args); err != nil {
			return err
		}
	}
}

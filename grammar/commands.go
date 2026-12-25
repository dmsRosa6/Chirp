package grammar

import (
	"strings"

	"github.com/dmsRosa6/Chirp/limits"
	"github.com/dmsRosa6/Chirp/state"
)

// Command identifies a command inside the server. The name clients type is in
// Spec.Name. Handlers are keyed by this type, so a typo is a compile error
// and not a missing map entry.
//
// The zero value is Invalid on purpose: a Command that was never set, or
// came back from a failed lookup, must not be mistaken for a real one.
type Command uint8

const (
	Invalid Command = iota
	Chirp
	Login
	Ping
	Create
	Exists
	Pub
	Sub
	Unsub

	commandCount // keep last: one past the final command
)

// Commands is the whole command table. Every Command from Chirp up to (but
// not including) commandCount must have a row; commands_test.go checks it.
//
// Requires: only CHIRP may run on a fresh connection, and everything except
// the handshake and PING needs a login.
var Commands = map[Command]Spec{
	Chirp: {
		Name:     "CHIRP",
		Args:     1,
		Usage:    "CHIRP <version>",
		Requires: state.New,
		MaxLens:  []int{8},
	},
	Login: {
		Name:     "LOGIN",
		Args:     2,
		Usage:    "LOGIN <user> <password>",
		Requires: state.Ready,
		MaxLens:  []int{limits.MaxUserLen, limits.MaxPassLen},
	},
	Ping: {
		Name:     "PING",
		Args:     0,
		Usage:    "PING",
		Requires: state.Ready,
	},
	Create: {
		Name:     "CREATE",
		Args:     1,
		Usage:    "CREATE <topic>",
		Requires: state.Authed,
		MaxLens:  []int{limits.MaxTopicLen},
	},
	Exists: {
		Name:     "EXISTS",
		Args:     1,
		Usage:    "EXISTS <topic>",
		Requires: state.Authed,
		MaxLens:  []int{limits.MaxTopicLen},
	},
	Pub: {
		Name:     "PUB",
		Args:     2,
		Usage:    "PUB <topic> <payload>",
		Requires: state.Authed,
		MaxLens:  []int{limits.MaxTopicLen, limits.MaxPayload},
	},
	Sub: {
		Name:     "SUB",
		Args:     2,
		Usage:    "SUB <pattern> <sub_id>",
		Requires: state.Authed,
		MaxLens:  []int{limits.MaxTopicLen, limits.MaxSubIDLen},
	},
	Unsub: {
		Name:     "UNSUB",
		Args:     1,
		Usage:    "UNSUB <sub_id>",
		Requires: state.Authed,
		MaxLens:  []int{limits.MaxSubIDLen},
	},
}

// CommandNames maps the upper-case wire name to its Command.
var CommandNames = func() map[string]Command {
	names := make(map[string]Command, len(Commands))
	for cmd, spec := range Commands {
		names[spec.Name] = cmd
	}
	return names
}()

// String is the wire name, for logs and error messages.
func (c Command) String() string {
	if spec, ok := Commands[c]; ok {
		return spec.Name
	}
	return "INVALID"
}

// Lookup finds a command by the name a client sent. Names are
// case-insensitive. The second result is the command's spec.
func Lookup(name string) (Command, Spec, bool) {
	// Don't upper-case a huge string just to find out it isn't a command.
	if len(name) > limits.MaxCommandLen {
		return Invalid, Spec{}, false
	}
	cmd, ok := CommandNames[strings.ToUpper(name)]
	if !ok {
		return Invalid, Spec{}, false
	}
	return cmd, Commands[cmd], true
}

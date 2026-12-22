package grammar

import (
	"strings"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/limits"
)

type State uint8

const (
	StateNew State = iota
	StateReady
	StateAuthed
)

type Spec struct {
	Name     string
	Args     int
	Usage    string
	Requires State
	MaxLens  []int
}

var commands = map[Command]Spec{
	Chirp: {
		Name:     "CHIRP",
		Args:     1,
		Usage:    "CHIRP <version>",
		Requires: StateNew,
		MaxLens:  []int{8},
	},
	Login: {
		Name:     "LOGIN",
		Args:     2,
		Usage:    "LOGIN <user> <password>",
		Requires: StateReady,
		MaxLens:  []int{limits.MaxUserLen, limits.MaxPassLen},
	},
	Ping: {
		Name:     "PING",
		Args:     0,
		Usage:    "PING",
		Requires: StateReady,
	},
	Create: {
		Name:     "CREATE",
		Args:     1,
		Usage:    "CREATE <topic>",
		Requires: StateAuthed,
		MaxLens:  []int{limits.MaxTopicLen},
	},
	Exists: {
		Name:     "EXISTS",
		Args:     1,
		Usage:    "EXISTS <topic>",
		Requires: StateAuthed,
		MaxLens:  []int{limits.MaxTopicLen},
	},
	Pub: {
		Name:     "PUB",
		Args:     2,
		Usage:    "PUB <topic> <payload>",
		Requires: StateAuthed,
		MaxLens:  []int{limits.MaxTopicLen, limits.MaxPayload},
	},
	Sub: {
		Name:     "SUB",
		Args:     2,
		Usage:    "SUB <pattern> <sub_id>",
		Requires: StateAuthed,
		MaxLens:  []int{limits.MaxTopicLen, limits.MaxSubIDLen},
	},
	Unsub: {
		Name:     "UNSUB",
		Args:     1,
		Usage:    "UNSUB <sub_id>",
		Requires: StateAuthed,
		MaxLens:  []int{limits.MaxSubIDLen},
	},
}

var commandNames = func() map[string]Command {
	names := make(map[string]Command, len(commands))

	for cmd, spec := range commands {
		names[spec.Name] = cmd
	}

	return names
}()

func Lookup(name string) (Command, Spec, bool) {
	if len(name) > limits.MaxCommandLen {
		return 0, Spec{}, false
	}

	cmd, ok := commandNames[strings.ToUpper(name)]
	if !ok {
		return 0, Spec{}, false
	}

	spec, ok := commands[cmd]
	return cmd, spec, ok
}

func (s Spec) Check(args []string) error {
	if len(args) != s.Args {
		return chirpError.ProtocolErrf(
			chirpError.CodeBadArg,
			"usage: %s",
			s.Usage,
		)
	}

	for i, arg := range args {
		if i < len(s.MaxLens) && s.MaxLens[i] > 0 && len(arg) > s.MaxLens[i] {
			return chirpError.ProtocolErrf(
				chirpError.CodeBadArg,
				"argument %d too long (max %d bytes)",
				i+1,
				s.MaxLens[i],
			)
		}
	}

	return nil
}

func (s Spec) Allowed(st State) bool {
	return st >= s.Requires
}

const (
	TopicDelimiter = "."
	TopicWildcard  = "*"
)

package grammar

import (
	"sort"
	"strings"

	"github.com/dmsRosa6/Chirp/model"
)

type Spec struct {
	Name        string // canonical (upper-case) command name
	MinArgs     int    // min arguments required after the name
	MaxArgs     int    // max arguments required after the name
	Usage       string // shown to the user on a bad call
	Params      []string
	Optional    []string
	Description string
}

type Command struct {
	Name        string   `json:"command"`
	Description string   `json:"description"`
	Params      []string `json:"parameters,omitempty"`
	Optional    []string `json:"optional,omitempty"`
}

var Commands = map[string]Spec{
	"PING": {
		Name:        "PING",
		MinArgs:     0,
		MaxArgs:     0,
		Usage:       "PING",
		Description: "Check whether the broker is responsive.",
	},
	"HELP": {
		Name:        "HELP",
		MinArgs:     0,
		MaxArgs:     0,
		Usage:       "HELP",
		Description: "Display available commands and their usage.",
	},
	"PUB": {
		Name:        "PUB",
		MinArgs:     2,
		MaxArgs:     2,
		Usage:       "PUB <pattern> <payload>",
		Description: "Publish a message to subscribers matching a subject pattern.",
		Params:      []string{"pattern", "payload"},
	},
	"CHANNEL": {
		Name:        "CHANNEL",
		MinArgs:     1,
		MaxArgs:     1,
		Usage:       "CHANNEL <subject>",
		Description: "Inspect a subject and its associated subscriptions.",
		Params:      []string{"subject"},
	},
	"DROP": {
		Name:        "DROP",
		MinArgs:     1,
		MaxArgs:     1,
		Usage:       "DROP <subject>",
		Description: "Remove a subject and its associated subscriptions.",
		Params:      []string{"subject"},
	},
	"SUB": {
		Name:        "SUB",
		MinArgs:     2,
		MaxArgs:     3,
		Usage:       "SUB <subject> <sub_id> [group_id]",
		Description: "Subscribe to a subject, optionally as part of a group.",
		Params:      []string{"subject", "sub_id"},
		Optional:    []string{"group_id"},
	},
	"UNSUB": {
		Name:        "UNSUB",
		MinArgs:     1,
		MaxArgs:     1,
		Usage:       "UNSUB <sub_id>",
		Description: "Remove an existing subscription.",
		Params:      []string{"sub_id"},
	},
	"GET": {
		Name:        "GET",
		MinArgs:     1,
		MaxArgs:     1,
		Usage:       "GET <subject>",
		Description: "Retrieve subscriptions matching a subject.",
		Params:      []string{"subject"},
	},
}

func Lookup(name string) (Spec, bool) {
	spec, ok := Commands[strings.ToUpper(name)]
	return spec, ok
}

func GetCommands() []model.Command {
	names := make([]string, 0, len(Commands))
	for name := range Commands {
		names = append(names, name)
	}
	sort.Strings(names)

	commands := make([]model.Command, 0, len(names))
	for _, name := range names {
		spec := Commands[name]

		commands = append(commands, model.Command{
			Name:        spec.Name,
			Description: spec.Description,
			Params:      spec.Params,
			Optional:    spec.Optional,
		})
	}

	return commands
}

const (
	SubjectDelimiter = "."
	SubjectWildcard  = "*"
)

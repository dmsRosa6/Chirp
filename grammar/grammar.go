package grammar

import (
	"github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/state"
)

// Spec describes one command. Args is the exact number of arguments after
// the command name. Anything beyond it is rejected: v1 has no options.
type Spec struct {
	Name     string      // canonical (upper-case) wire name
	Args     int         // exact number of arguments after the name
	Usage    string      // shown to the client on a bad call
	Requires state.State // minimum connection state to run the command
	MaxLens  []int       // max bytes per argument, by position (0 or missing: no cap)
}

// Check validates the argument count and the size of each argument. args
// excludes the command name. The error is a BADARG protocol error that is
// safe to send to the client.
func (s Spec) Check(args []string) error {
	if len(args) != s.Args {
		return chirperr.ProtocolErrf(chirperr.CodeBadArg, "usage: %s", s.Usage)
	}
	for i, a := range args {
		if i < len(s.MaxLens) && s.MaxLens[i] > 0 && len(a) > s.MaxLens[i] {
			return chirperr.ProtocolErrf(chirperr.CodeBadArg, "argument %d too long (max %d bytes)", i+1, s.MaxLens[i])
		}
	}
	return nil
}

// nextStep tells a client in state st what it has to do before it can run
// commands that need a later state.
func nextStep(st state.State) string {
	switch st {
	case state.New:
		return "send CHIRP first"
	case state.Ready:
		return "login required"
	}
	return ""
}

const (
	TopicDelimiter = "."
	TopicWildcard  = "*"
)

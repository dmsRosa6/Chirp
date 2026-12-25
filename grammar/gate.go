package grammar

import (
	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/state"
)

// Allowed reports whether a connection in state st may run this command.
func (s Spec) Allowed(st state.State) bool { return st.AtLeast(s.Requires) }

// Gate is the check the dispatch loop runs before anything else about a
// command. It returns nil if the command may run, otherwise a NOAUTH error
// that says what to do first. NOAUTH is not fatal: the client can fix it and
// carry on.
//
// Run it before Check, so a client that hasn't logged in learns nothing
// about the argument rules.
func (s Spec) Gate(st state.State) error {
	if s.Allowed(st) {
		return nil
	}
	return chirpError.ProtocolErrf(chirpError.CodeNoAuth, "%s", nextStep(st))
}

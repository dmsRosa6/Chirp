package grammar

import (
	"errors"
	"testing"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/state"
)

func TestGate(t *testing.T) {
	cases := []struct {
		cmd     string
		st      state.State
		allowed bool
		msg     string // expected NOAUTH message when refused
	}{
		{"CHIRP", state.New, true, ""},
		{"LOGIN", state.New, false, "send CHIRP first"},
		{"LOGIN", state.Ready, true, ""},
		{"PING", state.New, false, "send CHIRP first"},
		{"PING", state.Ready, true, ""},
		{"PUB", state.New, false, "send CHIRP first"},
		{"PUB", state.Ready, false, "login required"},
		{"PUB", state.Authed, true, ""},
		{"SUB", state.Ready, false, "login required"},
	}
	for _, c := range cases {
		_, spec, ok := Lookup(c.cmd)
		if !ok {
			t.Fatalf("%s is not a command", c.cmd)
		}
		err := spec.Gate(c.st)
		if c.allowed {
			if err != nil {
				t.Errorf("%s in %s: got %v, want nil", c.cmd, c.st, err)
			}
			continue
		}
		var pe *chirpError.ProtocolError
		if !errors.As(err, &pe) || pe.Code != chirpError.CodeNoAuth || pe.Msg != c.msg {
			t.Errorf("%s in %s: got %v, want NOAUTH %q", c.cmd, c.st, err, c.msg)
			continue
		}
		if pe.Fatal {
			t.Errorf("%s in %s: NOAUTH must not be fatal", c.cmd, c.st)
		}
	}
}

// Every command needs a state that exists, and CHIRP must be runnable first.
func TestRequiresAreSane(t *testing.T) {
	for name, spec := range Commands {
		if spec.Requires < state.New || spec.Requires > state.Authed {
			t.Errorf("%s requires an unknown state %d", name, int(spec.Requires))
		}
	}
	if chirp := Commands[Chirp]; !chirp.Allowed(state.New) {
		t.Error("CHIRP must be allowed in the New state")
	}
}

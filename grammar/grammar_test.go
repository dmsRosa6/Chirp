package grammar

import (
	"errors"
	"strings"
	"testing"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/limits"
	"github.com/dmsRosa6/Chirp/state"
)

func TestLookupKnownCommand(t *testing.T) {
	_, spec, ok := Lookup("pub")
	if !ok {
		t.Fatal("expected PUB to be found")
	}

	if spec.Name != "PUB" || spec.Args != 2 {
		t.Fatalf("got %+v, want Name=PUB Args=2", spec)
	}
}

func TestLookupUnknownCommand(t *testing.T) {
	if _, _, ok := Lookup("BOGUS"); ok {
		t.Fatal("expected BOGUS to be unknown")
	}

	if _, _, ok := Lookup(strings.Repeat("a", limits.MaxCommandLen+1)); ok {
		t.Fatal("a name over MaxCommandLen must not be looked up")
	}
}

func TestEveryCommandIsWellFormed(t *testing.T) {
	for cmd, spec := range Commands {
		if spec.Usage == "" {
			t.Errorf("%d has no usage string", cmd)
		}

		if spec.Name == "" {
			t.Errorf("%d has no command name", cmd)
		}

		if len(spec.MaxLens) > spec.Args {
			t.Errorf("%s: %d length caps for %d args", spec.Name, len(spec.MaxLens), spec.Args)
		}
	}
}

func TestCheck(t *testing.T) {
	long := strings.Repeat("x", limits.MaxTopicLen+1)

	cases := []struct {
		cmd  string
		args []string
		ok   bool
	}{
		{"PING", nil, true},
		{"PING", []string{"extra"}, false},
		{"PUB", []string{"a.b", "hello"}, true},
		{"PUB", []string{"a.b"}, false},
		{"PUB", []string{long, "hello"}, false},
		{"PUB", []string{"a.b", strings.Repeat("x", limits.MaxPayload+1)}, false},
		{"SUB", []string{"a.b", "s1"}, true},
		{"SUB", []string{"a.*", "s1"}, true},
		{"SUB", []string{"a.b", "s1", "extra"}, false},
		{"CREATE", []string{"a.b"}, true},
		{"EXISTS", []string{"a.b"}, true},
	}

	for _, c := range cases {
		_, spec, ok := Lookup(c.cmd)
		if !ok {
			t.Fatalf("command %s not found", c.cmd)
		}

		err := spec.Check(c.args)
		if (err == nil) != c.ok {
			t.Errorf("%s %d args: err=%v, want ok=%v", c.cmd, len(c.args), err, c.ok)
			continue
		}

		var pe *chirpError.ProtocolError
		if err != nil && (!errors.As(err, &pe) || pe.Code != chirpError.CodeBadArg || pe.Fatal) {
			t.Errorf("%s: want a non-fatal BADARG, got %v", c.cmd, err)
		}
	}
}

func TestAllowed(t *testing.T) {
	_, chirp, _ := Lookup("CHIRP")
	_, login, _ := Lookup("LOGIN")
	_, pub, _ := Lookup("PUB")

	table := []struct {
		spec  Spec
		state state.State
		want  bool
	}{
		{chirp, state.New, true},
		{login, state.New, false},
		{login, state.Ready, true},
		{pub, state.Ready, false},
		{pub, state.Authed, true},
	}

	for _, c := range table {
		if got := c.spec.Allowed(c.state); got != c.want {
			t.Errorf("%s in state %d: got %v, want %v", c.spec.Name, c.state, got, c.want)
		}
	}
}

func TestValidateTopic(t *testing.T) {
	good := []string{"a", "a.b", "foo-bar.baz_1", "A.B.C"}
	bad := []string{"", ".", "a.", ".a", "a..b", "a.*", "a b", "a/b", strings.Repeat("x", limits.MaxTopicLen+1)}

	for _, s := range good {
		if err := ValidateTopic(s); err != nil {
			t.Errorf("ValidateTopic(%q) = %v, want nil", s, err)
		}
	}

	for _, s := range bad {
		err := ValidateTopic(s)

		var pe *chirpError.ProtocolError
		if !errors.As(err, &pe) || pe.Code != chirpError.CodeBadArg {
			t.Errorf("ValidateTopic(%q) = %v, want a BADARG protocol error", s, err)
		}
	}
}

func TestValidatePattern(t *testing.T) {
	good := []string{"a", "a.*", "a.b*", "*", "a.b.c*"}
	bad := []string{"a.*.b", "*.a", "a**x", "a.b*c"}

	for _, s := range good {
		if err := ValidatePattern(s); err != nil {
			t.Errorf("ValidatePattern(%q) = %v, want nil", s, err)
		}
	}

	for _, s := range bad {
		if err := ValidatePattern(s); err == nil {
			t.Errorf("ValidatePattern(%q) = nil, want an error", s)
		}
	}
}

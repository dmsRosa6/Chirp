package state

import "testing"

func TestAtLeast(t *testing.T) {
	cases := []struct {
		s, min State
		want   bool
	}{
		{New, New, true},
		{New, Ready, false},
		{Ready, New, true},
		{Ready, Authed, false},
		{Authed, Authed, true},
		{Authed, New, true},
	}
	for _, c := range cases {
		if got := c.s.AtLeast(c.min); got != c.want {
			t.Errorf("%s.AtLeast(%s) = %v, want %v", c.s, c.min, got, c.want)
		}
	}
}

func TestString(t *testing.T) {
	want := map[State]string{New: "new", Ready: "ready", Authed: "authed", State(9): "unknown"}
	for s, str := range want {
		if s.String() != str {
			t.Errorf("State(%d).String() = %q, want %q", int(s), s.String(), str)
		}
	}
}

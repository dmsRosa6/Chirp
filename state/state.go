package state

// State is the stage of one connection. The stages form a straight line:
//
//	New --CHIRP ok--> Ready --LOGIN ok--> Authed
//
// (With auth turned off, a successful CHIRP goes straight to Authed.)
type State int

const (
	New    State = iota // just connected, nothing agreed yet
	Ready               // CHIRP succeeded
	Authed              // LOGIN succeeded
)

// AtLeast reports whether s has reached min.
func (s State) AtLeast(min State) bool { return s >= min }

// String is for logs.
func (s State) String() string {
	switch s {
	case New:
		return "new"
	case Ready:
		return "ready"
	case Authed:
		return "authed"
	}
	return "unknown"
}

package broker

// DefaultOutBuffer is how many frames may wait to be written to one session
// before it counts as a slow consumer.
const DefaultOutBuffer = 255

// Logger is what the broker logs to. Whether logging is on, and at what
// level, is the logger's business. *logging.Logger satisfies it.
type Logger interface {
	Warn(message string)
}

type nopLogger struct{}

func (nopLogger) Warn(string) {}

// Config tunes the broker. The zero value is usable and requires auth.
type Config struct {
	OutBuffer int
	SkipAuth  bool
	Logger    Logger // nil means no logging
}

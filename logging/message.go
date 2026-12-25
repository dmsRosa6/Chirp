package logging

import (
	"fmt"
	"strings"
	"time"
)

type Level uint8

const (
	Debug Level = iota
	Info
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Info:
		return "INFO"
	case Warn:
		return "WARN"
	case Error:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

type Message struct {
	Timestamp time.Time
	NodeID    string
	Level     Level
	Text      string
}

func (l Level) IsCritical() bool {
	return l >= Error
}

// ParseLevel converts a config string such as "info" into a Level.
func ParseLevel(s string) (Level, error) {
	for l := Debug; l <= Error; l++ {
		if strings.EqualFold(s, l.String()) {
			return l, nil
		}
	}
	return Info, fmt.Errorf("invalid log level: %q", s)
}

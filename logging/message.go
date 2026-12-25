package logging

import "time"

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

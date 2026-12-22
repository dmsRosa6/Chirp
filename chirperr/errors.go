package chirperr

import "errors"

var (
	ErrTopicExists    = errors.New("topic already exists")
	ErrSubInUse       = errors.New("sub id in use")
	ErrNoSub          = errors.New("no such subscription")
	ErrNoTopic        = errors.New("no such topic")
	ErrNoCommand      = errors.New("unknown command")
	ErrBadUsage       = errors.New("bad usage")
	ErrNotImplemented = errors.New("not implemented")
	ErrSessionClosed  = errors.New("session closed")
)

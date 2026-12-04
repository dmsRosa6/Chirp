package error

import (
	"errors"
	"log"
)

func ToWire(err error) *ProtocolError {
	var pe *ProtocolError
	switch {
	case errors.As(err, &pe):
		return pe
	case errors.Is(err, ErrTopicExists):
		return ProtocolErrf(CodeExists, "queue already exists")
	case errors.Is(err, ErrNoTopic):
		return ProtocolErrf(CodeNoQueue, "no such queue")
	case errors.Is(err, ErrSubInUse):
		return ProtocolErrf(CodeInUse, "sub id in use")
	case errors.Is(err, ErrNoSub):
		return ProtocolErrf(CodeNoSub, "no such subscription")
	default:
		log.Printf("not mapped internal error: %v", err)
		return ProtocolErrf(CodeErr, "internal error")
	}
}

func ToWireWithMsg(err error, msg string) *ProtocolError {
	var pe *ProtocolError
	switch {
	case errors.As(err, &pe):
		return pe
	case errors.Is(err, ErrTopicExists):
		return ProtocolErrf(CodeExists, "%s", msg)
	case errors.Is(err, ErrNoTopic):
		return ProtocolErrf(CodeNoQueue, "%s", msg)
	case errors.Is(err, ErrSubInUse):
		return ProtocolErrf(CodeInUse, "%s", msg)
	case errors.Is(err, ErrNoSub):
		return ProtocolErrf(CodeNoSub, "%s", msg)
	default:
		log.Printf("not mapped internal error: %v", err)
		return ProtocolErrf(CodeErr, "%s", msg)
	}
}

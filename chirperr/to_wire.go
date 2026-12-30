package chirperr

import (
	"errors"
	"log"
)

// wireCodes maps internal errors to the code the client receives.
var wireCodes = []struct {
	err  error
	code Code
}{
	{ErrTopicExists, CodeExists},
	{ErrNoTopic, CodeNoTopic},
	{ErrSubInUse, CodeInUse},
	{ErrNoSub, CodeNoSub},
	{ErrNoCommand, CodeUnknown},
	{ErrBadUsage, CodeBadArg},
	{ErrNotImplemented, CodeUnknown},
	{ErrSessionClosed, CodeErr},
}

// ToWire converts err into the error to send to the client.
// It returns nil if err is nil.
func ToWire(err error) *ProtocolError {
	if err == nil {
		return nil
	}

	var pe *ProtocolError
	if errors.As(err, &pe) {
		return pe
	}

	for _, m := range wireCodes {
		if errors.Is(err, m.err) {
			return ProtocolErrf(m.code, "%s", m.err.Error())
		}
	}

	log.Printf("not mapped internal error: %v", err)
	return ProtocolErrf(CodeErr, "internal error")
}

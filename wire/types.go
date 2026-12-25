package wire

import (
	"errors"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/limits"
)

const (
	MaxArgs                     = 64
	MaxCommandArgs              = 16
	MaxReadBulkLen              = limits.MaxPayload + 4096
	ArrayPrefix            byte = '*'
	PushPrefix             byte = '>'
	ErrorCodeReplyPrefix   byte = '-'
	SuccessCodeReplyPrefix byte = '+'
	ProtocolVersion             = "0.1.0"
)

type ReplyType int

const (
	SimpleString ReplyType = iota
	ErrorReply
	BulkString
	IntegerReply
	NullReply
	ArrayReply
	PushMessage
)

type Reply struct {
	Type  ReplyType
	Value string          // simple, bulk
	Int   int64           // integer
	Code  chirpError.Code // error
	Msg   string          // error
	Args  []string        // array, push
}

// IsProtocolError reports whether err is (or wraps) a *ProtocolError.
func IsProtocolError(err error) bool {
	var pe *chirpError.ProtocolError
	return errors.As(err, &pe)
}

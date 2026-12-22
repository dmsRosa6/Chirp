package chirperr

import "fmt"

type Code string

const (
	CodeErr       Code = "ERR"
	CodeProto     Code = "PROTO"
	CodeUnknown   Code = "UNKNOWN"
	CodeBadArg    Code = "BADARG"
	CodeNoAuth    Code = "NOAUTH"
	CodeAuth      Code = "AUTH"
	CodeVersion   Code = "VERSION"
	CodeLimit     Code = "LIMIT"
	CodeNoQueue   Code = "NOQUEUE"
	CodeExists    Code = "EXISTS"
	CodeInUse     Code = "INUSE"
	CodeNoSub     Code = "NOSUB"
	CodeSlow      Code = "SLOW"
	CodeForbidden Code = "FORBIDDEN"
)

// Fatal reports whether the server should close the connection
// after sending an error with this code.
func (c Code) Fatal() bool {
	switch c {
	case CodeProto, CodeLimit, CodeVersion, CodeSlow:
		return true
	}
	return false
}

type ProtocolError struct {
	Code  Code
	Msg   string
	Fatal bool
}

func (e *ProtocolError) Error() string { return string(e.Code) + ": " + e.Msg }

func ProtocolErrf(code Code, format string, args ...any) *ProtocolError {
	return &ProtocolError{Code: code, Msg: fmt.Sprintf(format, args...), Fatal: code.Fatal()}
}

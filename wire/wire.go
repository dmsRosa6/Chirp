package wire

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	MaxArgs                       = 8
	MaxBulkLen                    = 1 << 20 // 1 MiB
	ArrayPrefix            byte   = '*'
	PushPrefix             byte   = '>'
	errorFormat            string = "-%s\r\n"
	errorWithMessageFormat string = "-%s %s\r\n"
)

func WriteCommand(w io.Writer, args ...string) error {
	return writeArray(w, ArrayPrefix, args)
}

func WritePushMessage(w io.Writer, subID, subject, msgID, payload string) error {
	return writeArray(w, PushPrefix, []string{"MSG", subID, subject, msgID, payload})
}

func writeArray(w io.Writer, prefix byte, args []string) error {
	var b strings.Builder

	fmt.Fprintf(&b, "%c%d\r\n", prefix, len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func ReadCommand(r *bufio.Reader) ([]string, error) {
	line, err := readLine(r)
	if err != nil {
		return nil, err
	}
	if len(line) == 0 || line[0] != ArrayPrefix {
		return nil, ProtocolErrf(CodeBadArg, "expected '%c', got %q", ArrayPrefix, line)
	}
	return readArray(r, line)
}

// readArray parses an array whose "*<n>" header line has already been read.
func readArray(r *bufio.Reader, header string) ([]string, error) {
	n, err := strconv.Atoi(header[1:])
	if err != nil || n < 0 {
		return nil, ProtocolErrf(CodeBadArg, "bad array length %q", header)
	}
	if n > MaxArgs {
		return nil, ProtocolErrf(CodeBadArg, "too many arguments (%d, max %d)", n, MaxArgs)
	}

	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		s, err := readBulk(r)
		if err != nil {
			return nil, err
		}
		args = append(args, s)
	}
	return args, nil
}

func readBulk(r *bufio.Reader) (string, error) {
	head, err := readLine(r)
	if err != nil {
		return "", err
	}
	if len(head) == 0 || head[0] != '$' {
		return "", ProtocolErrf(CodeProto, "expected '$', got %q", head)
	}
	return readBulkBody(r, head)
}

// readBulkBody reads the payload for a "$<n>" header that is already consumed.
func readBulkBody(r *bufio.Reader, head string) (string, error) {
	size, err := strconv.Atoi(head[1:])
	if err != nil || size < 0 {
		return "", ProtocolErrf(CodeProto, "bad bulk length %q", head)
	}
	if size > MaxBulkLen {
		return "", ProtocolErrf(CodeProto, "bulk too large (%d bytes, max %d)", size, MaxBulkLen)
	}
	buf := make([]byte, size+2) // payload + trailing \r\n
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	if buf[size] != '\r' || buf[size+1] != '\n' {
		return "", ProtocolErrf(CodeProto, "bulk payload not terminated by CRLF")
	}
	return string(buf[:size]), nil
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func WriteOK(w io.Writer) error { return WriteSimple(w, "OK") }

func WriteSimple(w io.Writer, s string) error {
	_, err := fmt.Fprintf(w, "+%s\r\n", s)
	return err
}

func WriteError(w io.Writer, err error, hasMessage bool, msg *string) error {
	wireErr := toWire(err)
	var wireErrMsg error

	if hasMessage {
		_, wireErrMsg = fmt.Fprintf(w, errorWithMessageFormat, string(wireErr.Code), *msg)
	} else {
		_, wireErrMsg = fmt.Fprintf(w, errorFormat, wireErr.Code)
	}

	return wireErrMsg
}

func WriteBulk(w io.Writer, s string) error {
	_, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(s), s)
	return err
}

type ReplyType int

const (
	SimpleString ReplyType = iota // +OK
	ErrorReply                    // -ERR ...
	BulkString                    // $<len>\r\n<bytes>\r\n
	PushMessage                   // *4 MSG <sub_id> <subject> <payload>
)

type Reply struct {
	Type  ReplyType
	Value string   // SimpleString, ErrorReply, BulkString
	Args  []string // PushMessage: ["MSG", sub_id, subject, payload]
}

func ReadReply(r *bufio.Reader) (Reply, error) {
	line, err := readLine(r)
	if err != nil {
		return Reply{}, err
	}
	if len(line) == 0 {
		return Reply{}, ProtocolErrf(CodeProto, "empty reply line")
	}

	switch line[0] {
	case '+':
		return Reply{Type: SimpleString, Value: line[1:]}, nil
	case '-':
		return Reply{Type: ErrorReply, Value: line[1:]}, nil
	case '$':
		s, err := readBulkBody(r, line)
		if err != nil {
			return Reply{}, err
		}
		return Reply{Type: BulkString, Value: s}, nil
	case '*':
		args, err := readArray(r, line)
		if err != nil {
			return Reply{}, err
		}
		if len(args) != 4 || args[0] != "MSG" {
			return Reply{}, ProtocolErrf(CodeProto, "unexpected array reply %q", args)
		}
		return Reply{Type: PushMessage, Args: args}, nil
	default:
		return Reply{}, ProtocolErrf(CodeProto, "unknown reply type %q", line[0])
	}
}

// IsProtocolError reports whether err is (or wraps) a *ProtocolError.
func IsProtocolError(err error) bool {
	var pe *ProtocolError
	return errors.As(err, &pe)
}

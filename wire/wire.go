package wire

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	chirpError "github.com/dmsRosa6/Chirp/error"
)

const (
	MaxArgs                       = 50
	MaxBulkLen                    = 1 << 20 // 1 MiB
	ArrayPrefix            byte   = '*'
	PushPrefix             byte   = '>'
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
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "expected '%c', got %q", ArrayPrefix, line)
	}

	if line[0:1] == "*0" {
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "empty command")
	}

	return readArray(r, line)
}

// readArray parses an array whose "*<n>" header line has already been read.
func readArray(r *bufio.Reader, header string) ([]string, error) {
	n, err := strconv.Atoi(header[1:])
	if err != nil || n < 0 {
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "bad array length %q", header)
	}
	if n > MaxArgs {
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "too many arguments (%d, max %d)", n, MaxArgs)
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
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "expected '$', got %q", head)
	}
	return readBulkBody(r, head)
}

// readBulkBody reads the payload for a "$<n>" header that is already consumed.
func readBulkBody(r *bufio.Reader, head string) (string, error) {
	size, err := strconv.Atoi(head[1:])
	if err != nil || size < 0 {
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "bad bulk length %q", head)
	}
	if size > MaxBulkLen {
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "bulk too large (%d bytes, max %d)", size, MaxBulkLen)
	}
	buf := make([]byte, size+2) // payload + trailing \r\n
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	if buf[size] != '\r' || buf[size+1] != '\n' {
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "bulk payload not terminated by CRLF")
	}
	return string(buf[:size]), nil
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadSlice('\n')

	if err != nil {
		if errors.Is(err, bufio.ErrBufferFull) {
			return "", chirpError.ProtocolErrf(chirpError.CodeLimit, "line too long")
		}
		return "", err
	}

	if len(line) < 2 || line[len(line)-2] != '\r' {
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "line not terminated by CRLF")
	}
	return string(line[:len(line)-2]), nil
}

func WriteOK(w io.Writer) error { return WriteSimple(w, "+OK") }

func WriteNull(w io.Writer) error { return WriteSimple(w, "+NULL") }

func WriteInteger(w io.Writer, n int64) error {
	_, err := fmt.Fprintf(w, ":%d\r\n", n)
	return err
}

func WriteSimple(w io.Writer, s string) error {
	_, err := fmt.Fprintf(w, "+%s\r\n", s)
	return err
}

func WriteError(w io.Writer, protocolErr *chirpError.ProtocolError) error {
	msg := string(protocolErr.Code)

	if protocolErr.Msg != "" {
		msg += " " + protocolErr.Msg
	}

	if _, err := fmt.Fprintf(w, "-%s\r\n", msg); err != nil {
		return err
	}

	return fmt.Errorf("%s", msg)
}

func WriteBulk(w io.Writer, s string) error {
	_, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(s), s)
	return err
}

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

func ReadReply(r *bufio.Reader) (Reply, error) {
	line, err := readLine(r)
	if err != nil {
		return Reply{}, err
	}
	if len(line) == 0 {
		return Reply{}, chirpError.ProtocolErrf(chirpError.CodeProto, "empty reply line")
	}

	switch line[0] {
	case '+':
		if line[1:] == "NULL" {
			return Reply{Type: NullReply}, nil
		}
		return Reply{Type: SimpleString, Value: line[1:]}, nil
	case '-':
		code, msg, _ := strings.Cut(line[1:], " ")
		return Reply{Type: ErrorReply, Code: chirpError.Code(code), Msg: msg}, nil
	case ':':
		n, err := strconv.ParseInt(line[1:], 10, 64)
		if err != nil {
			return Reply{}, chirpError.ProtocolErrf(chirpError.CodeProto, "bad integer %q", line)
		}
		return Reply{Type: IntegerReply, Int: n}, nil
	case '*', '>':
		args, err := readArray(r, line)
		if err != nil {
			return Reply{}, err
		}
		if line[0] == '*' {
			return Reply{Type: ArrayReply, Args: args}, nil
		}
		if len(args) == 0 || (args[0] == "MSG" && len(args) < 5) {
			return Reply{}, chirpError.ProtocolErrf(chirpError.CodeProto, "malformed push")
		}
		return Reply{Type: PushMessage, Args: args}, nil
	default:
		return Reply{}, chirpError.ProtocolErrf(chirpError.CodeProto, "unknown reply type %q", line[0])
	}
}

// IsProtocolError reports whether err is (or wraps) a *ProtocolError.
func IsProtocolError(err error) bool {
	var pe *chirpError.ProtocolError
	return errors.As(err, &pe)
}

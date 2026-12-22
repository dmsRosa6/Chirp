package wire

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
)

func ReadCommand(r *bufio.Reader) ([]string, error) {
	line, err := readLine(r)
	if err != nil {
		return nil, err
	}

	if len(line) == 0 || line[0] != ArrayPrefix {
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "expected '%c', got %q", ArrayPrefix, line)
	}

	tokens, err := readArray(r, line, MaxCommandArgs)
	if err != nil {
		return nil, err
	}

	if len(tokens) == 0 {
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "empty command")
	}

	return tokens, nil
}

// readArray parses an array whose "*<n>" header line has already been read.
func readArray(r *bufio.Reader, header string, maxArgs int) ([]string, error) {
	n, err := strconv.Atoi(header[1:])
	if err != nil || n < 0 {
		return nil, chirpError.ProtocolErrf(chirpError.CodeProto, "bad array length %q", header)
	}
	if n > maxArgs {
		return nil, chirpError.ProtocolErrf(chirpError.CodeLimit, "too many arguments (%d, max %d)", n, maxArgs)
	}

	args := make([]string, 0, n)
	budget := MaxReadBulkLen
	for i := 0; i < n; i++ {
		s, err := readBulk(r, budget)
		if err != nil {
			return nil, err
		}
		args = append(args, s)
		budget -= len(s)
	}
	return args, nil
}

func readBulk(r *bufio.Reader, budget int) (string, error) {
	head, err := readLine(r)
	if err != nil {
		return "", err
	}
	if len(head) == 0 || head[0] != '$' {
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "expected '$', got %q", head)
	}
	return readBulkBody(r, head, budget)
}

// readBulkBody reads the payload for a "$<n>" header that is already consumed.
func readBulkBody(r *bufio.Reader, head string, budget int) (string, error) {
	size, err := strconv.Atoi(head[1:])
	if err != nil || size < 0 {
		return "", chirpError.ProtocolErrf(chirpError.CodeProto, "bad bulk length %q", head)
	}
	if size > budget {
		return "", chirpError.ProtocolErrf(chirpError.CodeLimit, "message too large (max %d)", MaxReadBulkLen)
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
		isPush := line[0] == '>'
		maxArgs := MaxCommandArgs
		if isPush {
			maxArgs = MaxArgs
		}
		args, err := readArray(r, line, maxArgs)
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
	case '$':
		s, err := readBulkBody(r, line, MaxReadBulkLen)
		if err != nil {
			return Reply{}, err
		}
		return Reply{Type: BulkString, Value: s}, nil
	default:
		return Reply{}, chirpError.ProtocolErrf(chirpError.CodeProto, "unknown reply type %q", line[0])
	}
}

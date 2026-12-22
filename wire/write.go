package wire

import (
	"fmt"
	"io"
	"strings"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
)

// lineSafe keeps CR and LF out of single-line replies.
var lineSafe = strings.NewReplacer("\r", " ", "\n", " ")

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

func WriteOK(w io.Writer) error { return WriteSimple(w, "OK") }

func WriteNull(w io.Writer) error { return WriteSimple(w, "NULL") }

func WriteInteger(w io.Writer, n int64) error {
	_, err := fmt.Fprintf(w, ":%d\r\n", n)
	return err
}

func WriteSimple(w io.Writer, s string) error {
	_, err := fmt.Fprintf(w, "%c%s\r\n", SuccessCodeReplyPrefix, lineSafe.Replace(s))
	return err
}

func WriteError(w io.Writer, e *chirpError.ProtocolError) error {
	line := string(e.Code)
	if e.Msg != "" {
		line += " " + e.Msg
	}

	_, err := fmt.Fprintf(w, "%c%s\r\n", ErrorCodeReplyPrefix, lineSafe.Replace(line))
	return err
}

func WriteBulk(w io.Writer, s string) error {
	_, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(s), s)
	return err
}

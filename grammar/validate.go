package grammar

import (
	"strings"

	chirpError "github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/limits"
)

// Every validation failure is a BADARG protocol error, so the dispatch loop
// can send it to the client as is. A plain error would reach the client as
// "internal error".
func badArg(format string, args ...any) error {
	return chirpError.ProtocolErrf(chirpError.CodeBadArg, format, args...)
}

// ValidateTopic checks a concrete topic (what CREATE, EXISTS and PUB take):
// dot-separated tokens, no empty tokens, no wildcard.
func ValidateTopic(s string) error { return validate(s, false) }

// ValidatePattern checks what SUB takes: a topic, except that the
// last token may end in the wildcard.
func ValidatePattern(s string) error { return validate(s, true) }

// ValidateSubID checks a subscription id chosen by the client.
func ValidateSubID(id string) error {
	if id == "" {
		return badArg("sub id is empty")
	}
	if len(id) > limits.MaxSubIDLen {
		return badArg("sub id too long (max %d bytes)", limits.MaxSubIDLen)
	}
	return nil
}

func validate(s string, allowWildcard bool) error {
	if s == "" {
		return badArg("topic is empty")
	}
	if len(s) > limits.MaxTopicLen {
		return badArg("topic too long (max %d bytes)", limits.MaxTopicLen)
	}

	tokens := strings.Split(s, TopicDelimiter)
	for i, tok := range tokens {
		if tok == "" {
			return badArg("topic has an empty token")
		}
		body := tok
		if strings.HasSuffix(tok, TopicWildcard) {
			if !allowWildcard {
				return badArg("wildcard not allowed here")
			}
			if i != len(tokens)-1 {
				return badArg("wildcard is only allowed in the last token")
			}
			body = strings.TrimSuffix(tok, TopicWildcard)
		}
		for _, r := range body {
			if !allowedRune(r) {
				return badArg("invalid character %q in topic", r)
			}
		}
	}
	return nil
}

func allowedRune(r rune) bool {
	return r >= 'a' && r <= 'z' ||
		r >= 'A' && r <= 'Z' ||
		r >= '0' && r <= '9' ||
		r == '_' || r == '-'
}

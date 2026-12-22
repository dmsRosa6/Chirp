package uuid

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// UUID is 16 bytes: a 48-bit Unix timestamp in milliseconds, the version and
// variant bits, and random bytes for the rest.
type UUID [16]byte

// NewV7 returns a new time-ordered UUID. It panics only if the operating
// system's random source fails, which is not recoverable.
//
// Two ids made in the same millisecond differ only in their random bits, so
// they are unique but not ordered. An id says which message it is. The order
// messages were accepted in is the topic's job, not the id's.
func NewV7() UUID {
	var u UUID

	// bytes 0-5: milliseconds since the Unix epoch, big-endian
	ms := uint64(time.Now().UnixMilli())
	u[0] = byte(ms >> 40)
	u[1] = byte(ms >> 32)
	u[2] = byte(ms >> 24)
	u[3] = byte(ms >> 16)
	u[4] = byte(ms >> 8)
	u[5] = byte(ms)

	if _, err := rand.Read(u[6:]); err != nil {
		panic("uuid: random source failed: " + err.Error())
	}

	u[6] = u[6]&0x0f | 0x70 // version 7
	u[8] = u[8]&0x3f | 0x80 // variant 10

	return u
}

func (u UUID) String() string { return hex.EncodeToString(u[:]) }

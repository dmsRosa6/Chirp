package broker

import "github.com/dmsRosa6/Chirp/uuid"

type Message struct {
	Topic string
	Body  string
	Time  int64
	ID    uuid.UUID
}

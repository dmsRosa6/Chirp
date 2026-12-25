package broker

import "github.com/dmsRosa6/Chirp/uuid"

type Message struct {
	Subject string
	Topic   string
	Body    string
	Time    int64
	ID      uuid.UUID
}

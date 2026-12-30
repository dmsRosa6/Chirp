package session

import (
	"net"
	"testing"

	"github.com/dmsRosa6/Chirp/broker"
)

func TestSlowConsumerIsDropped(t *testing.T) {
	b := broker.NewBroker()
	server, client := net.Pipe() // client never reads
	defer client.Close()

	s := New(b, server, "slow", Config{OutBuffer: 2})
	b.AddTopic("foo")
	if err := b.Subscribe(s, "foo", "a"); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		b.Publish("foo", "x")
	}
	s.Wait()
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("count = %d", n)
	}
}

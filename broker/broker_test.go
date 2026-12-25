package broker

import (
	"errors"
	"io"
	"net"
	"sync"
	"testing"

	"github.com/dmsRosa6/Chirp/chirperr"
)

func newSession(t *testing.T, b *Broker) *Session {
	t.Helper()
	s := NewSession(b, io.Discard, "test")
	t.Cleanup(func() { s.Close(); s.Wait() })
	return s
}

func publish(t *testing.T, b *Broker, topic string, want int) {
	t.Helper()
	if got, err := b.Publish(topic, "x"); err != nil || got != want {
		t.Fatalf("Publish(%s) = %d, %v; want %d", topic, got, err, want)
	}
}

func TestPatternCoversEverythingUnder(t *testing.T) {
	b := NewBroker(Config{})
	s := newSession(t, b)
	if err := b.Subscribe(s, "foo.*", "p"); err != nil {
		t.Fatal(err)
	}
	for _, topic := range []string{"foo", "foo.bar", "foo.bar.baz", "foobar"} {
		if err := b.AddTopic(topic); err != nil {
			t.Fatal(err)
		}
	}
	publish(t, b, "foo.bar", 1)
	publish(t, b, "foo.bar.baz", 1)
	publish(t, b, "foo", 0)
	publish(t, b, "foobar", 0)
}

func TestUnsubscribeAndClose(t *testing.T) {
	b := NewBroker(Config{})
	s := newSession(t, b)
	if err := b.Subscribe(s, "foo", "a"); !errors.Is(err, chirperr.ErrNoTopic) {
		t.Fatalf("got %v", err)
	}
	b.AddTopic("foo")
	b.Subscribe(s, "foo", "a")
	if err := b.Subscribe(s, "*", "a"); !errors.Is(err, chirperr.ErrSubInUse) {
		t.Fatalf("got %v", err)
	}
	b.Subscribe(s, "*", "b")
	publish(t, b, "foo", 2)
	if err := b.Unsubscribe(s, "a"); err != nil {
		t.Fatal(err)
	}
	if err := b.Unsubscribe(s, "a"); !errors.Is(err, chirperr.ErrNoSub) {
		t.Fatalf("got %v", err)
	}
	s.Close()
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("count = %d", n)
	}
}

func TestSlowConsumerIsDropped(t *testing.T) {
	b := NewBroker(Config{OutBuffer: 2})
	server, client := net.Pipe() // client never reads
	defer client.Close()
	s := NewSession(b, server, "slow")
	b.AddTopic("foo")
	b.Subscribe(s, "foo", "a")
	for range 10 {
		b.Publish("foo", "x")
	}
	s.Wait()
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("count = %d", n)
	}
}

func TestConcurrentUse(t *testing.T) {
	b := NewBroker(Config{})
	b.AddTopic("foo")
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := NewSession(b, io.Discard, "c")
			b.Subscribe(s, "foo", "a")
			b.Subscribe(s, "*", "b")
			b.Publish("foo", "x")
			b.Unsubscribe(s, "a")
			s.Close()
			s.Wait()
		}()
	}
	wg.Wait()
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("count = %d", n)
	}
}

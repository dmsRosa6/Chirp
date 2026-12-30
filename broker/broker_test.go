package broker

import (
	"errors"
	"sync"
	"testing"

	"github.com/dmsRosa6/Chirp/chirperr"
)

// fake records nothing: these tests only care about the broker's bookkeeping.
type fake uint64

func (f fake) ID() uint64            { return uint64(f) }
func (fake) Deliver(string, Message) {}

func newSubscriber(b *Broker) Subscriber {
	s := fake(b.NextID())
	b.Register(s)
	return s
}

func publish(t *testing.T, b *Broker, topic string, want int) {
	t.Helper()
	if got, err := b.Publish(topic, "x"); err != nil || got != want {
		t.Fatalf("Publish(%s) = %d, %v; want %d", topic, got, err, want)
	}
}

func TestPatternCoversEverythingUnder(t *testing.T) {
	b := NewBroker()
	s := newSubscriber(b)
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
	b := NewBroker()
	s := newSubscriber(b)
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
	b.Detach(s)
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("count = %d", n)
	}
}

func TestConcurrentUse(t *testing.T) {
	b := NewBroker()
	b.AddTopic("foo")
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := newSubscriber(b)
			b.Subscribe(s, "foo", "a")
			b.Subscribe(s, "*", "b")
			b.Publish("foo", "x")
			b.Unsubscribe(s, "a")
			b.Detach(s)
		}()
	}
	wg.Wait()
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("count = %d", n)
	}
}

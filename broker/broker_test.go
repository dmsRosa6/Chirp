package broker

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/dmsRosa6/Chirp/wire"
	chirpError "github.com/dmsRosa6/Chirp/error"
)

func newSession(b *Broker) (*Session, *bytes.Buffer) {
	var buf bytes.Buffer
	return NewSession(b, &buf, "test"), &buf
}

// frames closes the session, waits for the writer to flush, and parses
// everything it wrote.
func frames(t *testing.T, s *Session, buf *bytes.Buffer) []wire.Reply {
	t.Helper()
	s.Close()
	s.Wait()

	r := bufio.NewReader(buf)
	var out []wire.Reply
	for {
		reply, err := wire.ReadReply(r)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("ReadReply: %v", err)
		}
		out = append(out, reply)
	}
}

func mustAdd(t *testing.T, b *Broker, subjects ...string) {
	t.Helper()
	for _, subj := range subjects {
		if err := b.AddSubject(subj); err != nil {
			t.Fatalf("AddSubject(%q): %v", subj, err)
		}
	}
}

func mustSub(t *testing.T, b *Broker, s *Session, subject, id string) {
	t.Helper()
	if err := b.Subscribe(s, subject, id, ""); err != nil {
		t.Fatalf("Subscribe(%q, %q): %v", subject, id, err)
	}
}

func mustSubGroup(t *testing.T, b *Broker, s *Session, subject, id, group string) {
	t.Helper()
	if err := b.Subscribe(s, subject, id, group); err != nil {
		t.Fatalf("Subscribe(%q, %q, group %q): %v", subject, id, group, err)
	}
}

func mustPub(t *testing.T, b *Broker, pattern, payload string) int {
	t.Helper()
	n, err := b.Publish(pattern, payload)
	if err != nil {
		t.Fatalf("Publish(%q): %v", pattern, err)
	}
	return n
}

func TestAddSubject(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo.bar")
	if err := b.AddSubject("foo.bar"); !errors.Is(err, chirpError.ErrSubjectExists) {
		t.Fatalf("duplicate: got %v, want ErrSubjectExists", err)
	}
	// A path-only node can still be created as a subject of its own.
	mustAdd(t, b, "foo")
	if n := b.SubjectCount(); n != 2 {
		t.Fatalf("SubjectCount = %d, want 2", n)
	}
}

func TestSubscribeRequiresExistingSubject(t *testing.T) {
	b := NewBroker(Config{})
	s, _ := newSession(b)
	defer s.Close()

	if err := b.Subscribe(s, "nope", "a", ""); !errors.Is(err, chirpError.ErrNoSuchSubject) {
		t.Fatalf("got %v, want ErrNoSuchSubject", err)
	}
	// The failed attempt must not have burned the id.
	mustAdd(t, b, "nope")
	mustSub(t, b, s, "nope", "a")
}

func TestFanOut(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo.bar")
	const n = 3
	sessions := make([]*Session, n)
	bufs := make([]*bytes.Buffer, n)
	for i := range sessions {
		sessions[i], bufs[i] = newSession(b)
		mustSub(t, b, sessions[i], "foo.bar", "s")
	}

	if got := mustPub(t, b, "foo.bar", "hi"); got != n {
		t.Fatalf("Publish delivered %d, want %d", got, n)
	}

	for i := range sessions {
		got := frames(t, sessions[i], bufs[i])
		if len(got) != 1 {
			t.Fatalf("session %d got %d frames, want 1", i, len(got))
		}
		want := []string{"MSG", "s", "foo.bar", "hi"}
		for j := range want {
			if got[0].Type != wire.PushMessage || got[0].Args[j] != want[j] {
				t.Fatalf("session %d frame = %+v, want args %v", i, got[0], want)
			}
		}
	}
}

func TestPublishPatternReachesEverySubjectItCovers(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo.bar", "foo.baz", "foo.x", "foo.bar.deep")
	s, buf := newSession(b)
	mustSub(t, b, s, "foo.bar", "a")
	mustSub(t, b, s, "foo.baz", "b")
	mustSub(t, b, s, "foo.x", "c")
	mustSub(t, b, s, "foo.bar.deep", "d")

	if got := mustPub(t, b, "foo.ba*", "hi"); got != 2 {
		t.Fatalf("delivered %d, want 2", got)
	}

	got := frames(t, s, buf)
	if len(got) != 2 {
		t.Fatalf("got %d frames, want 2: %+v", len(got), got)
	}
	sort.Slice(got, func(i, j int) bool { return got[i].Args[2] < got[j].Args[2] })
	// Frames carry the concrete subject, never the pattern.
	if got[0].Args[2] != "foo.bar" || got[1].Args[2] != "foo.baz" {
		t.Fatalf("unexpected subjects: %+v", got)
	}
}

func TestPublishNoSuchSubject(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo.bar")

	for _, p := range []string{"nope", "nope.*", "foo.z*", "foo.bar.deeper"} {
		if _, err := b.Publish(p, "x"); !errors.Is(err, chirpError.ErrNoSuchSubject) {
			t.Errorf("Publish(%q): got %v, want ErrNoSuchSubject", p, err)
		}
	}
	// An existing subject nobody listens to is not an error.
	if got := mustPub(t, b, "foo.bar", "x"); got != 0 {
		t.Fatalf("delivered %d, want 0", got)
	}
}

func TestSubIDsAreScopedPerSession(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo", "bar")
	s1, _ := newSession(b)
	s2, _ := newSession(b)
	defer s1.Close()
	defer s2.Close()

	mustSub(t, b, s1, "foo", "sub1")
	mustSub(t, b, s2, "foo", "sub1") // same id, different session: fine

	if err := b.Subscribe(s1, "bar", "sub1", ""); !errors.Is(err, chirpError.ErrSubIDInUse) {
		t.Fatalf("duplicate id: got %v, want ErrSubIDInUse", err)
	}
}

func TestUnsubscribe(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo")
	s, _ := newSession(b)
	defer s.Close()
	mustSub(t, b, s, "foo", "a")

	if err := b.Unsubscribe(s, "nope"); !errors.Is(err, chirpError.ErrNoSuchSubscription) {
		t.Fatalf("unknown id: got %v, want ErrNoSuchSubscription", err)
	}
	if err := b.Unsubscribe(s, "a"); err != nil {
		t.Fatalf("Unsubscribe: %v", err)
	}
	if got := mustPub(t, b, "foo", "x"); got != 0 {
		t.Fatalf("delivered %d after unsubscribe, want 0", got)
	}
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("SubscriptionCount = %d, want 0", n)
	}
	// The subject outlives its subscribers, and the id is free again.
	mustSub(t, b, s, "foo", "a")
}

func TestCloseRemovesSubscriptionsButKeepsSubjects(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo", "bar.x")
	s, _ := newSession(b)
	mustSub(t, b, s, "foo", "a")
	mustSubGroup(t, b, s, "bar.x", "b", "workers")
	if n := b.SubscriptionCount(); n != 2 {
		t.Fatalf("SubscriptionCount = %d, want 2", n)
	}

	s.Close()
	s.Wait()

	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("SubscriptionCount after Close = %d, want 0", n)
	}
	if got := mustPub(t, b, "foo", "x"); got != 0 {
		t.Fatalf("publish reached %d subscriptions of a closed session", got)
	}
	if n := b.SubjectCount(); n != 2 {
		t.Fatalf("SubjectCount = %d, want 2 (subjects outlive subscribers)", n)
	}
	if err := b.Subscribe(s, "foo", "c", ""); !errors.Is(err, chirpError.ErrSessionClosed) {
		t.Fatalf("Subscribe on closed session: got %v, want ErrSessionClosed", err)
	}
	// Emptied groups are removed too.
	info, err := b.Get("bar.x")
	if err != nil || len(info[0].Groups) != 0 {
		t.Fatalf("Get(bar.x) = %+v, %v; want no groups", info, err)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	b := NewBroker(Config{})
	s, _ := newSession(b)
	s.Close()
	s.Close()
	s.Wait()
}

func TestDropSubject(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo", "bar")
	s1, buf1 := newSession(b)
	s2, _ := newSession(b)
	defer s2.Close()

	mustSub(t, b, s1, "foo", "a")
	mustSub(t, b, s1, "bar", "b")
	mustSubGroup(t, b, s2, "foo", "g", "workers")
	if n := b.SubscriptionCount(); n != 3 {
		t.Fatalf("SubscriptionCount = %d, want 3", n)
	}

	if err := b.DropSubject("foo"); err != nil {
		t.Fatalf("DropSubject: %v", err)
	}
	if err := b.DropSubject("foo"); !errors.Is(err, chirpError.ErrNoSuchSubject) {
		t.Fatalf("second drop: got %v, want ErrNoSuchSubject", err)
	}
	if n := b.SubscriptionCount(); n != 1 {
		t.Fatalf("SubscriptionCount = %d, want 1 (only bar's)", n)
	}
	if n := b.SubjectCount(); n != 1 {
		t.Fatalf("SubjectCount = %d, want 1", n)
	}
	if _, err := b.Publish("foo", "x"); !errors.Is(err, chirpError.ErrNoSuchSubject) {
		t.Fatalf("publish to dropped subject: got %v", err)
	}

	// Dropped subscriptions are gone from the sessions too: ids are free,
	// and the old ones can't be unsubscribed.
	if err := b.Unsubscribe(s1, "a"); !errors.Is(err, chirpError.ErrNoSuchSubscription) {
		t.Fatalf("Unsubscribe of dropped sub: got %v, want ErrNoSuchSubscription", err)
	}
	mustSub(t, b, s2, "bar", "g") // reuses the freed id

	// Unrelated subscriptions keep working, and a re-created subject starts empty.
	mustAdd(t, b, "foo")
	if got := mustPub(t, b, "foo", "x"); got != 0 {
		t.Fatalf("re-created subject delivered to %d, want 0", got)
	}
	if got := mustPub(t, b, "bar", "still here"); got != 2 {
		t.Fatalf("bar delivered %d, want 2", got)
	}

	got := frames(t, s1, buf1)
	if len(got) != 1 || got[0].Args[2] != "bar" || got[0].Args[3] != "still here" {
		t.Fatalf("s1 frames = %+v, want exactly the bar message", got)
	}
}

func TestDropOnlyAffectsThatSubject(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "a", "a.b", "a.c")
	s, _ := newSession(b)
	defer s.Close()
	mustSub(t, b, s, "a", "1")
	mustSub(t, b, s, "a.b", "2")

	if err := b.DropSubject("a"); err != nil {
		t.Fatal(err)
	}
	// The nested subject survives its parent being dropped.
	if got := mustPub(t, b, "a.b", "x"); got != 1 {
		t.Fatalf("a.b delivered %d, want 1", got)
	}
	if _, err := b.Publish("a", "x"); !errors.Is(err, chirpError.ErrNoSuchSubject) {
		t.Fatalf("a should be gone, got %v", err)
	}
	if got := mustPub(t, b, "a.*", "x"); got != 1 {
		t.Fatalf("a.* delivered %d, want 1 (only a.b has a subscriber)", got)
	}
}

func TestGroupDeliversToExactlyOneMember(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "jobs")

	const members, msgs = 3, 30
	sessions := make([]*Session, members)
	bufs := make([]*bytes.Buffer, members)
	for i := range sessions {
		sessions[i], bufs[i] = newSession(b)
		mustSubGroup(t, b, sessions[i], "jobs", "w", "workers")
	}
	plain, plainBuf := newSession(b)
	mustSub(t, b, plain, "jobs", "p")

	for i := 0; i < msgs; i++ {
		// One plain subscriber + one group member = 2 deliveries.
		if got := mustPub(t, b, "jobs", "j"); got != 2 {
			t.Fatalf("delivered %d, want 2", got)
		}
	}

	total := 0
	for i := range sessions {
		total += len(frames(t, sessions[i], bufs[i]))
	}
	if total != msgs {
		t.Fatalf("group received %d messages in total, want %d (one member each)", total, msgs)
	}
	if got := len(frames(t, plain, plainBuf)); got != msgs {
		t.Fatalf("plain subscriber got %d, want %d", got, msgs)
	}
}

func TestGroupFullRollsBackTheSubscription(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "jobs")
	s, _ := newSession(b)
	defer s.Close()

	for i := 0; i < MAX_GROUP_SIZE; i++ {
		mustSubGroup(t, b, s, "jobs", fmt.Sprintf("w%d", i), "workers")
	}
	if err := b.Subscribe(s, "jobs", "overflow", "workers"); err == nil {
		t.Fatal("expected an error for a full group")
	}
	if n := b.SubscriptionCount(); n != MAX_GROUP_SIZE {
		t.Fatalf("SubscriptionCount = %d, want %d", n, MAX_GROUP_SIZE)
	}
	// The id of the failed attempt is not leaked.
	if err := b.Unsubscribe(s, "overflow"); !errors.Is(err, ErrNoSuchSubscription) {
		t.Fatalf("got %v, want ErrNoSuchSubscription", err)
	}
}

func TestGet(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "foo.b", "foo.a", "other")
	s, _ := newSession(b)
	defer s.Close()
	mustSub(t, b, s, "foo.a", "x")
	mustSubGroup(t, b, s, "foo.b", "y", "g")

	info, err := b.Get("foo.*")
	if err != nil {
		t.Fatal(err)
	}
	if len(info) != 2 || info[0].Subject != "foo.a" || info[1].Subject != "foo.b" {
		t.Fatalf("Get(foo.*) = %+v, want foo.a then foo.b", info)
	}
	if len(info[0].Subscribers) != 1 || len(info[1].Groups) != 1 || info[1].Groups[0].ID != "g" {
		t.Fatalf("unexpected details: %+v", info)
	}
	if _, err := b.Get("nope.*"); !errors.Is(err, ErrNoSuchSubject) {
		t.Fatalf("got %v, want ErrNoSuchSubject", err)
	}
}

// blockedWriter never accepts a write until released, like a client that
// stopped reading.
type blockedWriter struct{ release chan struct{} }

func (w blockedWriter) Write(p []byte) (int, error) {
	<-w.release
	return len(p), nil
}

func TestSlowConsumerIsDisconnectedAndPublisherNeverBlocks(t *testing.T) {
	b := NewBroker(Config{OutBuffer: 4})
	mustAdd(t, b, "foo")
	w := blockedWriter{release: make(chan struct{})}
	slow := NewSession(b, w, "slow")
	mustSub(t, b, slow, "foo", "s")

	fast, fastBuf := newSession(b)
	mustSub(t, b, fast, "foo", "f")

	published := make(chan struct{})
	go func() {
		defer close(published)
		for i := 0; i < 20; i++ {
			b.Publish("foo", "x")
			time.Sleep(time.Millisecond) // lets the healthy session's writer drain
		}
	}()

	select {
	case <-published:
	case <-time.After(2 * time.Second):
		t.Fatal("publisher blocked behind a slow consumer")
	}

	select {
	case <-slow.Done():
	case <-time.After(time.Second):
		t.Fatal("slow consumer was not disconnected")
	}
	if n := b.SubscriptionCount(); n != 1 {
		t.Fatalf("SubscriptionCount = %d, want 1 (only the fast session)", n)
	}

	// The healthy subscriber is unaffected and saw every message.
	if got := frames(t, fast, fastBuf); len(got) != 20 {
		t.Fatalf("healthy subscriber got %d frames, want 20", len(got))
	}

	close(w.release)
	slow.Wait()
}

// Subscribers come and go while subjects are created, published to and
// dropped underneath them. Run under -race; the invariant is that nothing
// leaks once everyone has left.
func TestConcurrentChurn(t *testing.T) {
	b := NewBroker(Config{})
	mustAdd(t, b, "c.x")

	stop := make(chan struct{})
	var churn sync.WaitGroup
	churn.Add(1)
	go func() {
		defer churn.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = b.DropSubject("c.x")
			_ = b.AddSubject("c.x")
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := NewSession(b, io.Discard, "c")
			_ = b.Subscribe(s, "c.x", "s", "")
			_ = b.Subscribe(s, "c.x", "g", "grp")
			for j := 0; j < 20; j++ {
				_, _ = b.Publish("c.*", "p")
			}
			_ = b.Unsubscribe(s, "g")
			s.Close()
			s.Wait()
		}(i)
	}
	wg.Wait()
	close(stop)
	churn.Wait()

	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("SubscriptionCount = %d after everyone left, want 0", n)
	}
}

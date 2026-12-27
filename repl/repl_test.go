package repl

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/dmsRosa6/Chirp/broker"
	"github.com/dmsRosa6/Chirp/wire"
)

// session is a test harness: a real broker and session whose writer goroutine
// writes into a buffer.
type session struct {
	t   *testing.T
	b   *broker.Broker
	s   *broker.Session
	out *bytes.Buffer
}

func newSession(t *testing.T, b *broker.Broker) *session {
	if b == nil {
		b = broker.NewBroker(broker.Config{})
	}
	out := &bytes.Buffer{}
	return &session{t: t, b: b, s: broker.NewSession(b, out, "test"), out: out}
}

// run feeds the commands to Serve (which stops at end of input), waits for
// the writer to drain, and returns everything that was written.
func (h *session) run(cmds ...[]string) (string, error) {
	var in bytes.Buffer
	for _, c := range cmds {
		if err := wire.WriteCommand(&in, c...); err != nil {
			h.t.Fatal(err)
		}
	}
	return h.serve(&in)
}

func (h *session) serve(in *bytes.Buffer) (string, error) {
	err := Serve(h.s, bufio.NewReader(in))
	h.s.Close()
	h.s.Wait()
	return h.out.String(), err
}

func cmd(args ...string) []string { return args }

func TestPing(t *testing.T) {
	out, _ := newSession(t, nil).run(cmd("PING"), cmd("ping"))
	if want := "+PONG\r\n+PONG\r\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestUnknownCommand(t *testing.T) {
	out, _ := newSession(t, nil).run(cmd("BOGUS"))
	if want := "-ERR unknown command: BOGUS\r\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestRemovedCommandsAreUnknown(t *testing.T) {
	out, _ := newSession(t, nil).run(cmd("CREATE", "foo"), cmd("EXISTS", "foo"))
	if !strings.Contains(out, "unknown command: CREATE") || !strings.Contains(out, "unknown command: EXISTS") {
		t.Fatalf("got %q", out)
	}
}

func TestWrongArgCountShowsUsage(t *testing.T) {
	out, _ := newSession(t, nil).run(
		cmd("PUB", "foo"), cmd("SUB", "foo"), cmd("UNSUB"),
		cmd("CHANNEL"), cmd("DROP"), cmd("GET"),
	)
	want := "-ERR usage: PUB <pattern> <payload>\r\n" +
		"-ERR usage: SUB <subject> <sub_id> (<group_id>)?\r\n" +
		"-ERR usage: UNSUB <sub_id>\r\n" +
		"-ERR usage: CHANNEL <subject>\r\n" +
		"-ERR usage: DROP <subject>\r\n" +
		"-ERR usage: GET <pattern>\r\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestChannelAndDrop(t *testing.T) {
	out, _ := newSession(t, nil).run(
		cmd("CHANNEL", "foo.bar"),
		cmd("CHANNEL", "foo.bar"),
		cmd("DROP", "foo.bar"),
		cmd("DROP", "foo.bar"),
	)
	want := "+OK\r\n" +
		"-ERR subject already exists: foo.bar\r\n" +
		"+OK\r\n" +
		"-ERR no such subject: foo.bar\r\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestChannelAndDropRejectPatternsAndBadSubjects(t *testing.T) {
	for _, c := range []string{"CHANNEL", "DROP"} {
		for _, subject := range []string{"foo.*", "foo*", "a..b", ".a", "has space"} {
			out, _ := newSession(t, nil).run(cmd(c, subject))
			if !strings.HasPrefix(out, "-ERR ") {
				t.Errorf("%s %q: got %q, want an error", c, subject, out)
			}
		}
	}
}

func TestPubToMissingSubjectIsAnError(t *testing.T) {
	out, _ := newSession(t, nil).run(cmd("PUB", "never.seen", "hello"), cmd("PUB", "never.*", "hello"))
	want := "-ERR no such subject: never.seen\r\n-ERR no such subject: never.*\r\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestPubWithNoSubscribersIsOK(t *testing.T) {
	out, _ := newSession(t, nil).run(cmd("CHANNEL", "quiet"), cmd("PUB", "quiet", "hello"))
	if want := "+OK\r\n+OK\r\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestPubRejectsBadPattern(t *testing.T) {
	for _, pattern := range []string{"a..b", ".a", "has space", "a*.b", "a**"} {
		out, _ := newSession(t, nil).run(cmd("PUB", pattern, "x"))
		if !strings.HasPrefix(out, "-ERR ") {
			t.Errorf("PUB %q: got %q, want an error", pattern, out)
		}
	}
}

func TestSubRejectsPatternsBadIDsAndMissingSubjects(t *testing.T) {
	for _, tc := range [][]string{
		{"SUB", "foo.*", "s1"}, // SUB is exact; wildcards belong to PUB
		{"SUB", "a..b", "s1"},
		{"SUB", "foo", ""},
		{"SUB", "foo", "s1", ""},
		{"SUB", "missing", "s1"},
	} {
		out, _ := newSession(t, nil).run(cmd("CHANNEL", "foo"), tc)
		lines := strings.SplitN(out, "\r\n", 2)
		if len(lines) != 2 || !strings.HasPrefix(lines[1], "-ERR ") {
			t.Errorf("%v: got %q, want +OK then an error", tc, out)
		}
	}
}

func TestSubDuplicateIDAndUnsub(t *testing.T) {
	out, _ := newSession(t, nil).run(
		cmd("CHANNEL", "foo"),
		cmd("CHANNEL", "bar"),
		cmd("SUB", "foo", "s1"),
		cmd("SUB", "bar", "s1"),
		cmd("UNSUB", "s1"),
		cmd("UNSUB", "s1"),
	)
	want := "+OK\r\n+OK\r\n" +
		"+OK\r\n" +
		"-ERR sub id in use\r\n" +
		"+OK\r\n" +
		"-ERR no such subscription\r\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestDropDetachesSubscriptions(t *testing.T) {
	b := broker.NewBroker(broker.Config{})
	out, _ := newSession(t, b).run(
		cmd("CHANNEL", "foo"),
		cmd("SUB", "foo", "s1"),
		cmd("DROP", "foo"),
		cmd("UNSUB", "s1"),
	)
	want := "+OK\r\n+OK\r\n+OK\r\n-ERR no such subscription\r\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if n := b.SubscriptionCount(); n != 0 {
		t.Fatalf("SubscriptionCount = %d, want 0", n)
	}
}

func TestGet(t *testing.T) {
	out, _ := newSession(t, nil).run(
		cmd("CHANNEL", "foo.a"),
		cmd("CHANNEL", "foo.b"),
		cmd("SUB", "foo.a", "s1"),
		cmd("GET", "foo.*"),
		cmd("GET", "nope"),
	)
	for _, want := range []string{`"subject": "foo.a"`, `"subject": "foo.b"`, `"id": "s1"`, "-ERR no such subject: nope"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestSubscriberReceivesPublishFromAnotherSession(t *testing.T) {
	b := broker.NewBroker(broker.Config{})
	if err := b.AddTopic("foo.bar"); err != nil {
		t.Fatal(err)
	}
	sub := newSession(t, b)
	pub := newSession(t, b)

	// Drive the subscriber through its handler; its session stays open.
	if err := handleSub(sub.s, []string{"foo.bar", "s1"}); err != nil {
		t.Fatal(err)
	}
	// The publisher uses a pattern; the subscriber still sees the concrete subject.
	if out, _ := pub.run(cmd("PUB", "foo.*", "hello world")); out != "+OK\r\n" {
		t.Fatalf("PUB reply = %q", out)
	}

	sub.s.Close()
	sub.s.Wait()

	r := bufio.NewReader(sub.out)
	ok, err := wire.ReadReply(r)
	if err != nil || ok.Type != wire.SimpleString || ok.Value != "OK" {
		t.Fatalf("first frame = %+v, %v; want +OK", ok, err)
	}
	msg, err := wire.ReadReply(r)
	if err != nil || msg.Type != wire.PushMessage {
		t.Fatalf("second frame = %+v, %v; want a push", msg, err)
	}
	want := []string{"MSG", "s1", "foo.bar", "some id we dont care", "hello world"}
	for i, v := range want {

		//We dont care about the id it just needs to exist
		if i == 3 && v != "" {
			continue
		}
		if msg.Args[i] != want[i] {
			t.Fatalf("push args = %v, want %v", msg.Args, want)
		}
	}
}

func TestProtocolErrorGetsAnErrReplyAndEndsTheLoop(t *testing.T) {
	h := newSession(t, nil)
	out, err := h.serve(bytes.NewBufferString("not-a-frame\r\n"))
	if !wire.IsProtocolError(err) {
		t.Fatalf("err = %v, want a protocol error", err)
	}
	if !strings.HasPrefix(out, "-ERR protocol error") {
		t.Fatalf("out = %q, want an -ERR protocol error reply", out)
	}
}

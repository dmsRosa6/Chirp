package node

import (
	"bufio"
	"net"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/dmsRosa6/Chirp/wire"
)

type testClient struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func startNode(t *testing.T) (*Node, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	n := New(ln.Addr())
	go n.Serve(ln)
	t.Cleanup(func() { ln.Close() })
	return n, ln.Addr().String()
}

func dial(t *testing.T, addr string) *testClient {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &testClient{t: t, conn: conn, r: bufio.NewReader(conn)}
}

func (c *testClient) send(args ...string) {
	c.t.Helper()
	if err := wire.WriteCommand(c.conn, args...); err != nil {
		c.t.Fatal(err)
	}
}

func (c *testClient) read() wire.Reply {
	c.t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply, err := wire.ReadReply(c.r)
	if err != nil {
		c.t.Fatalf("ReadReply: %v", err)
	}
	return reply
}

// ok sends a command and expects a plain +OK.
func (c *testClient) ok(args ...string) {
	c.t.Helper()
	c.send(args...)
	if r := c.read(); r.Type != wire.SimpleString || r.Value != "OK" {
		c.t.Fatalf("%v: reply = %+v, want +OK", args, r)
	}
}

// fails sends a command and expects an -ERR containing substr.
func (c *testClient) fails(substr string, args ...string) {
	c.t.Helper()
	c.send(args...)
	if r := c.read(); r.Type != wire.ErrorReply || !strings.Contains(r.Value, substr) {
		c.t.Fatalf("%v: reply = %+v, want an error containing %q", args, r, substr)
	}
}

func (c *testClient) expectPush(subID, subject, payload string) {
	c.t.Helper()
	r := c.read()
	if r.Type != wire.PushMessage {
		c.t.Fatalf("got %+v, want a push", r)
	}
	want := []string{"MSG", subID, subject, payload}
	for i := range want {
		if r.Args[i] != want[i] {
			c.t.Fatalf("push = %v, want %v", r.Args, want)
		}
	}
}

// expectPushes reads len(want) pushes and compares them ignoring order
// ("subID|subject|payload"), since a pattern fans out in no particular order.
func (c *testClient) expectPushes(want ...string) {
	c.t.Helper()
	var got []string
	for range want {
		r := c.read()
		if r.Type != wire.PushMessage {
			c.t.Fatalf("got %+v, want a push", r)
		}
		got = append(got, strings.Join(r.Args[1:], "|"))
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		c.t.Fatalf("pushes = %v, want %v", got, want)
	}
}

func (c *testClient) expectSilence() {
	c.t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if r, err := wire.ReadReply(c.r); err == nil {
		c.t.Fatalf("unexpected frame: %+v", r)
	}
}

func TestPing(t *testing.T) {
	_, addr := startNode(t)
	c := dial(t, addr)
	c.send("PING")
	if r := c.read(); r.Value != "PONG" {
		t.Fatalf("reply = %+v", r)
	}
}

func TestSubscriberReceivesExactlyOneMessage(t *testing.T) {
	_, addr := startNode(t)
	a, b := dial(t, addr), dial(t, addr)

	a.ok("CHANNEL", "foo.bar")
	a.ok("SUB", "foo.bar", "s1")
	b.ok("PUB", "foo.bar", "hi there")

	a.expectPush("s1", "foo.bar", "hi there")
	a.expectSilence()
}

func TestPubPatternFansOutAcrossSubjects(t *testing.T) {
	_, addr := startNode(t)
	a, b := dial(t, addr), dial(t, addr)

	a.ok("CHANNEL", "foo.bar")
	a.ok("CHANNEL", "foo.baz")
	a.ok("CHANNEL", "foo.x")
	a.ok("SUB", "foo.bar", "s1")
	a.ok("SUB", "foo.baz", "s2")
	a.ok("SUB", "foo.x", "s3")

	b.ok("PUB", "foo.ba*", "hello")

	a.expectPushes("s1|foo.bar|hello", "s2|foo.baz|hello")
	a.expectSilence() // foo.x is not covered by foo.ba*
}

func TestSubjectsMustExist(t *testing.T) {
	_, addr := startNode(t)
	a := dial(t, addr)

	a.fails("no such subject", "SUB", "ghost", "s1")
	a.fails("no such subject", "PUB", "ghost", "x")
	a.fails("no such subject", "PUB", "ghost.*", "x")
	a.fails("no such subject", "DROP", "ghost")

	a.ok("CHANNEL", "ghost")
	a.fails("already exists", "CHANNEL", "ghost")
	a.ok("SUB", "ghost", "s1")
	a.fails("wildcard", "SUB", "gh*", "s2") // SUB is exact
}

func TestDropRemovesSubscribersAndStopsDelivery(t *testing.T) {
	n, addr := startNode(t)
	a, b := dial(t, addr), dial(t, addr)

	a.ok("CHANNEL", "foo")
	a.ok("SUB", "foo", "s1")
	if got := n.broker.SubscriptionCount(); got != 1 {
		t.Fatalf("SubscriptionCount = %d, want 1", got)
	}

	b.ok("DROP", "foo")
	b.fails("no such subject", "PUB", "foo", "x")
	a.fails("no such subscription", "UNSUB", "s1") // dropped under a live session

	// Re-creating the subject starts clean: the old subscription is gone.
	b.ok("CHANNEL", "foo")
	b.ok("PUB", "foo", "x")
	a.expectSilence()
	if got := n.broker.SubscriptionCount(); got != 0 {
		t.Fatalf("SubscriptionCount = %d, want 0", got)
	}

	// The freed id works again, and the session is still alive.
	a.ok("SUB", "foo", "s1")
	b.ok("PUB", "foo", "again")
	a.expectPush("s1", "foo", "again")
}

func TestUnsubStopsDelivery(t *testing.T) {
	_, addr := startNode(t)
	a, b := dial(t, addr), dial(t, addr)

	a.ok("CHANNEL", "foo")
	a.ok("SUB", "foo", "s1")
	a.ok("UNSUB", "s1")
	b.ok("PUB", "foo", "x")
	a.expectSilence()
}

func TestGroupMembersCompete(t *testing.T) {
	_, addr := startNode(t)
	a, b, p := dial(t, addr), dial(t, addr), dial(t, addr)

	p.ok("CHANNEL", "jobs")
	a.ok("SUB", "jobs", "w", "workers")
	b.ok("SUB", "jobs", "w", "workers")

	const msgs = 10
	for i := 0; i < msgs; i++ {
		p.ok("PUB", "jobs", "job")
	}

	got := 0
	for _, c := range []*testClient{a, b} {
		for {
			c.conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
			if _, err := wire.ReadReply(c.r); err != nil {
				break
			}
			got++
		}
	}
	if got != msgs {
		t.Fatalf("group received %d messages, want %d (one member each)", got, msgs)
	}
}

func TestDisconnectRemovesSubscriptionsButNotSubjects(t *testing.T) {
	n, addr := startNode(t)
	a := dial(t, addr)
	a.ok("CHANNEL", "foo")
	a.ok("CHANNEL", "bar")
	a.ok("SUB", "foo", "s1")
	a.ok("SUB", "bar", "s2")
	if got := n.broker.SubscriptionCount(); got != 2 {
		t.Fatalf("SubscriptionCount = %d, want 2", got)
	}

	a.conn.Close()

	deadline := time.Now().Add(2 * time.Second)
	for n.broker.SubscriptionCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("SubscriptionCount = %d, want 0 after disconnect", n.broker.SubscriptionCount())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := n.broker.SubjectCount(); got != 2 {
		t.Fatalf("SubjectCount = %d, want 2 (subjects are explicit, they outlive clients)", got)
	}
}

func TestProtocolErrorIsReportedThenDisconnected(t *testing.T) {
	_, addr := startNode(t)
	c := dial(t, addr)

	c.conn.Write([]byte("garbage\r\n"))
	if r := c.read(); r.Type != wire.ErrorReply {
		t.Fatalf("reply = %+v, want an error", r)
	}
	c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := wire.ReadReply(c.r); err == nil {
		t.Fatal("expected the server to close the connection")
	}
}

func TestPayloadsWithSpacesAndNewlines(t *testing.T) {
	_, addr := startNode(t)
	a, b := dial(t, addr), dial(t, addr)

	payload := "line one\nline two   with   spaces\r\nand a CRLF"
	a.ok("CHANNEL", "foo")
	a.ok("SUB", "foo", "s1")
	b.ok("PUB", "foo", payload)
	a.expectPush("s1", "foo", payload)
}

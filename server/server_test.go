package server

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/config"
	"github.com/dmsRosa6/Chirp/logging"
	"github.com/dmsRosa6/Chirp/wire"
	"golang.org/x/crypto/bcrypt"
)

func start(t *testing.T, skipAuth bool) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Auth.Skip = skipAuth
	cfg.Auth.UsersFilePath = filepath.Join(t.TempDir(), "users.yaml")
	users := "users:\n  alice:\n    hash_pwd: \"" + string(hash) + "\"\n"
	if err := os.WriteFile(cfg.Auth.UsersFilePath, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}

	srv, err := New(cfg, logging.New(logging.Options{}))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	t.Cleanup(func() {
		ln.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return ln.Addr().String()
}

type client struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func dial(t *testing.T, addr string) *client {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	t.Cleanup(func() { conn.Close() })
	return &client{t, conn, bufio.NewReader(conn)}
}

func (c *client) read() wire.Reply {
	c.t.Helper()
	r, err := wire.ReadReply(c.r)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func (c *client) do(args ...string) wire.Reply {
	c.t.Helper()
	if err := wire.WriteCommand(c.conn, args...); err != nil {
		c.t.Fatal(err)
	}
	return c.read()
}

func (c *client) ok(args ...string) {
	c.t.Helper()
	if r := c.do(args...); r.Type == wire.ErrorReply {
		c.t.Fatalf("%v: %s %s", args, r.Code, r.Msg)
	}
}

func (c *client) fails(code chirperr.Code, args ...string) {
	c.t.Helper()
	if r := c.do(args...); r.Code != code {
		c.t.Fatalf("%v: got %+v, want %s", args, r, code)
	}
}

func TestAuthIsEnforced(t *testing.T) {
	c := dial(t, start(t, false))
	c.fails(chirperr.CodeNoAuth, "CREATE", "foo")
	c.ok("CHIRP", wire.ProtocolVersion)
	c.fails(chirperr.CodeNoAuth, "PUB", "foo", "x")
	c.fails(chirperr.CodeAuth, "LOGIN", "alice", "wrong")
	c.ok("LOGIN", "alice", "secret")
	c.ok("CREATE", "foo")
}

func TestPublishReachesSubscriber(t *testing.T) {
	addr := start(t, true)
	a, b := dial(t, addr), dial(t, addr)
	a.ok("CHIRP", wire.ProtocolVersion)
	b.ok("CHIRP", wire.ProtocolVersion)
	a.ok("CREATE", "foo")
	a.ok("SUB", "foo", "s1")
	b.ok("PUB", "foo", "hello")

	r := a.read()
	if r.Type != wire.PushMessage || r.Args[1] != "s1" || r.Args[2] != "foo" || r.Args[4] != "hello" {
		t.Fatalf("got %+v", r)
	}
}

func TestWrongVersionDisconnects(t *testing.T) {
	c := dial(t, start(t, true))
	c.fails(chirperr.CodeVersion, "CHIRP", "9.9.9")
	if _, err := wire.ReadReply(c.r); err == nil {
		t.Fatal("expected the connection to close")
	}
}

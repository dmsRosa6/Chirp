package auth

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dmsRosa6/Chirp/logging"
	"golang.org/x/crypto/bcrypt"
)

func TestCheck(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "users.yaml")
	data := "users:\n  alice:\n    hash_pwd: \"" + string(hash) + "\"\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	a, err := New(false, path, &logging.Logger{})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Check("alice", "secret") {
		t.Error("right password rejected")
	}
	for _, c := range [][2]string{{"alice", "wrong"}, {"alice", "dummy"}, {"nobody", "dummy"}} {
		if a.Check(c[0], c[1]) {
			t.Errorf("accepted %v", c)
		}
	}
}

package uuid

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	s := NewV7().String()
	if len(s) != 32 {
		t.Fatalf("len = %d, want 32: %q", len(s), s)
	}
	if strings.Trim(s, "0123456789abcdef") != "" {
		t.Fatalf("not lower-case hex: %q", s)
	}
	if s[12] != '7' {
		t.Fatalf("version nibble = %c, want 7: %q", s[12], s)
	}
	if !strings.ContainsRune("89ab", rune(s[16])) {
		t.Fatalf("variant nibble = %c, want one of 8 9 a b: %q", s[16], s)
	}
}

func TestTimestamp(t *testing.T) {
	before := time.Now().UnixMilli()
	s := NewV7().String()
	after := time.Now().UnixMilli()

	ms, err := strconv.ParseInt(s[:12], 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	if ms < before || ms > after {
		t.Fatalf("embedded time %d not within [%d, %d]", ms, before, after)
	}
}

func TestUnique(t *testing.T) {
	seen := make(map[string]struct{}, 100000)
	for i := 0; i < 100000; i++ {
		s := NewV7().String()
		if _, dup := seen[s]; dup {
			t.Fatalf("duplicate id after %d: %s", i, s)
		}
		seen[s] = struct{}{}
	}
}

func TestLaterMillisecondSortsLater(t *testing.T) {
	a := NewV7().String()
	time.Sleep(3 * time.Millisecond)
	b := NewV7().String()
	if !(a < b) { // same length, lower-case hex: string order is numeric order
		t.Fatalf("%s should sort before %s", a, b)
	}
}

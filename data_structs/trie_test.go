package data_structs

import (
	"sort"
	"testing"
)

func newTestTrie(paths ...string) *Trie[string] {
	t := NewTrie[string](".", "*")
	for _, p := range paths {
		t.Add(p, p)
	}
	return t
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMatch(t *testing.T) {
	tr := newTestTrie("foo", "foo.bar", "foo.baz", "foo.qux", "foo.bar.deep", "other.bar")

	tests := []struct {
		pattern string
		want    []string
	}{
		{"foo.bar", []string{"foo.bar"}}, // exact
		{"foo.nope", nil},                // exact miss
		{"foo.ba*", []string{"foo.bar", "foo.baz"}},
		{"foo.bar*", []string{"foo.bar"}}, // key equal to the prefix matches
		{"foo.*", []string{"foo.bar", "foo.baz", "foo.qux"}},
		{"foo.bar.*", []string{"foo.bar.deep"}},
		{"*", []string{"foo"}},
		{"fo*", []string{"foo"}},
		{"nope.ba*", nil},        // missing parent
		{"foo.z*", nil},          // parent exists, nothing under the prefix
		{"foo.*.deep", nil},      // wildcard mid-path is a literal, never matches
		{"foo.bar.deep.x*", nil}, // too deep
	}
	for _, tc := range tests {
		got := sorted(tr.Match(tc.pattern))
		want := sorted(tc.want)
		if !equal(got, want) {
			t.Errorf("Match(%q) = %v, want %v", tc.pattern, got, want)
		}
	}
}

func TestMatchIgnoresPathOnlyNodes(t *testing.T) {
	// "a.b" exists only as a path to "a.b.c"; it has no value of its own.
	tr := newTestTrie("a.b.c")
	for _, p := range []string{"a.b", "a.*", "a.b*", "a"} {
		if got := tr.Match(p); len(got) != 0 {
			t.Fatalf("Match(%q) = %v, want nothing", p, got)
		}
	}
}

func TestFindOneIsExact(t *testing.T) {
	tr := newTestTrie("foo.bar")
	if _, ok := tr.FindOne("foo.b*"); ok {
		t.Fatal("FindOne must not interpret wildcards")
	}
	if _, ok := tr.FindOne("foo"); ok {
		t.Fatal("a path-only node is not a value")
	}
	if v, ok := tr.FindOne("foo.bar"); !ok || *v != "foo.bar" {
		t.Fatalf("FindOne(foo.bar) = %v, %v", v, ok)
	}
}

func TestRemove(t *testing.T) {
	tr := newTestTrie("a.b.c", "a.b", "a.x")

	if tr.Remove("a.b.q") {
		t.Fatal("removing a missing path should report false")
	}
	if tr.Remove("a") {
		t.Fatal("removing a value-less path node should report false")
	}

	if !tr.Remove("a.b.c") {
		t.Fatal("expected a.b.c to be removed")
	}
	if _, ok := tr.FindOne("a.b.c"); ok {
		t.Fatal("a.b.c still present")
	}
	if _, ok := tr.FindOne("a.b"); !ok {
		t.Fatal("a.b has its own value and must survive")
	}
	if _, ok := tr.root.children["a"].children["b"].children["c"]; ok {
		t.Fatal("empty node c was not pruned")
	}

	// Removing the rest prunes everything up to the root.
	tr.Remove("a.b")
	tr.Remove("a.x")
	if len(tr.root.children) != 0 {
		t.Fatalf("root should be empty, has %d children", len(tr.root.children))
	}
}

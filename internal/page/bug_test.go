package page

import (
	"bytes"
	"testing"
)

// Replacing a value with one that does not fit must not lose the old value.
func TestFailedReplaceKeepsOldValue(t *testing.T) {
	p := Init(make([]byte, Size), TypeLeaf)
	_ = p.Insert([]byte("a"), bytes.Repeat([]byte("1"), 1500))
	_ = p.Insert([]byte("b"), bytes.Repeat([]byte("2"), 1500))
	err := p.Insert([]byte("a"), bytes.Repeat([]byte("3"), 3000))
	if err == nil {
		t.Fatal("expected failure")
	}
	v, gerr := p.Get([]byte("a"))
	if gerr != nil || len(v) != 1500 || v[0] != '1' {
		t.Fatalf("old value lost: err=%v len=%d", gerr, len(v))
	}
}

// A cell that can never fit must report a distinct error, not ErrFull
// (callers treat ErrFull as "split and retry", which would loop forever).
func TestTooLarge(t *testing.T) {
	p := Init(make([]byte, Size), TypeLeaf)
	err := p.Insert([]byte("k"), make([]byte, Size))
	if err != ErrTooLarge {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

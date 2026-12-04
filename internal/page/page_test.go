package page

import (
	"bytes"
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

func TestInsertGetDelete(t *testing.T) {
	p := Init(make([]byte, Size), TypeLeaf)
	if err := p.Insert([]byte("b"), []byte("2")); err != nil {
		t.Fatal(err)
	}
	_ = p.Insert([]byte("a"), []byte("1"))
	_ = p.Insert([]byte("c"), []byte("3"))
	if string(p.KeyAt(0)) != "a" || string(p.KeyAt(2)) != "c" {
		t.Fatal("keys not sorted")
	}
	v, err := p.Get([]byte("b"))
	if err != nil || string(v) != "2" {
		t.Fatalf("get: %q %v", v, err)
	}
	if !p.Delete([]byte("b")) {
		t.Fatal("delete failed")
	}
	if _, err := p.Get([]byte("b")); err != ErrNotFound {
		t.Fatal("expected not found")
	}
}

func TestReplaceAndCompact(t *testing.T) {
	p := Init(make([]byte, Size), TypeLeaf)
	val := bytes.Repeat([]byte("x"), 200)
	for i := 0; i < 1000; i++ { // repeated overwrite must not leak space
		if err := p.Insert([]byte("k"), val); err != nil {
			t.Fatalf("iter %d: %v", i, err)
		}
	}
	if p.NumSlots() != 1 {
		t.Fatalf("slots=%d", p.NumSlots())
	}
}

func TestFull(t *testing.T) {
	p := Init(make([]byte, Size), TypeLeaf)
	var err error
	for i := 0; err == nil; i++ {
		err = p.Insert([]byte(fmt.Sprintf("key%06d", i)), make([]byte, 100))
	}
	if err != ErrFull {
		t.Fatalf("want ErrFull, got %v", err)
	}
}

func TestChecksum(t *testing.T) {
	buf := make([]byte, Size)
	p := Init(buf, TypeLeaf)
	_ = p.Insert([]byte("k"), []byte("v"))
	p.SetLSN(42)
	p.Seal()
	q, err := Load(buf)
	if err != nil || q.LSN() != 42 {
		t.Fatalf("load: %v", err)
	}
	buf[Size-1] ^= 0xFF // torn write
	if _, err := Load(buf); err != ErrChecksum {
		t.Fatalf("want ErrChecksum, got %v", err)
	}
}

// Model test: random ops must match a reference map.
func TestAgainstModel(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	p := Init(make([]byte, Size), TypeLeaf)
	model := map[string]string{}
	for i := 0; i < 20000; i++ {
		k := fmt.Sprintf("k%03d", rng.Intn(120))
		switch rng.Intn(3) {
		case 0, 1:
			v := fmt.Sprintf("v%d", rng.Intn(1<<20))
			if err := p.Insert([]byte(k), []byte(v)); err == nil {
				model[k] = v
			} else if _, ok := model[k]; ok {
				// replace failed after delete: model must drop it too
				delete(model, k)
			}
		case 2:
			p.Delete([]byte(k))
			delete(model, k)
		}
	}
	keys := make([]string, 0, len(model))
	for k := range model {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if p.NumSlots() != len(keys) {
		t.Fatalf("slots %d != model %d", p.NumSlots(), len(keys))
	}
	for i, k := range keys {
		if string(p.KeyAt(i)) != k || string(p.ValueAt(i)) != model[k] {
			t.Fatalf("mismatch at %d", i)
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	p := Init(make([]byte, Size), TypeLeaf)
	for i := 0; i < 100; i++ {
		_ = p.Insert([]byte(fmt.Sprintf("key%04d", i)), []byte("value"))
	}
	k := []byte("key0050")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = p.Get(k)
	}
}

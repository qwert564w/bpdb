package page

import (
	"bytes"
	"fmt"
	"math/rand"
	"testing"
)

func checkInvariants(t *testing.T, p *Page) {
	t.Helper()
	n := p.NumSlots()
	slotsEnd := headerSize + n*slotSize
	if p.freeEnd() < slotsEnd || p.freeEnd() > Size {
		t.Fatalf("freeEnd %d out of range (slotsEnd %d)", p.freeEnd(), slotsEnd)
	}
	type span struct{ lo, hi int }
	var spans []span
	for i := 0; i < n; i++ {
		off := p.cellOff(i)
		sz := cellHeader + len(p.KeyAt(i)) + len(p.ValueAt(i))
		if off < p.freeEnd() || off+sz > Size {
			t.Fatalf("cell %d [%d,%d) outside cell area", i, off, off+sz)
		}
		spans = append(spans, span{off, off + sz})
		if i > 0 && bytes.Compare(p.KeyAt(i-1), p.KeyAt(i)) >= 0 {
			t.Fatalf("keys not strictly sorted at %d", i)
		}
	}
	for i := range spans {
		for j := i + 1; j < len(spans); j++ {
			if spans[i].lo < spans[j].hi && spans[j].lo < spans[i].hi {
				t.Fatalf("cells %d and %d overlap", i, j)
			}
		}
	}
}

func TestRandomSizesInvariants(t *testing.T) {
	for seed := int64(0); seed < 5; seed++ {
		rng := rand.New(rand.NewSource(seed))
		p := Init(make([]byte, Size), TypeLeaf)
		model := map[string][]byte{}
		for i := 0; i < 1500; i++ {
			k := fmt.Sprintf("key-%02d", rng.Intn(40))
			if rng.Intn(4) == 0 {
				p.Delete([]byte(k))
				delete(model, k)
			} else {
				v := bytes.Repeat([]byte{byte('a' + rng.Intn(26))}, rng.Intn(900))
				if err := p.Insert([]byte(k), v); err == nil {
					model[k] = v
				} else if err != ErrFull {
					t.Fatal(err)
				}
			}
			checkInvariants(t, p)
			for mk, mv := range model {
				got, err := p.Get([]byte(mk))
				if err != nil || !bytes.Equal(got, mv) {
					t.Fatalf("seed %d iter %d: key %s corrupted", seed, i, mk)
				}
			}
			if p.NumSlots() != len(model) {
				t.Fatalf("seed %d iter %d: slots %d != model %d", seed, i, p.NumSlots(), len(model))
			}
		}
	}
}

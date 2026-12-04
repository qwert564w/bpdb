// Package page implements a fixed-size slotted page with CRC32C checksums.
//
// Layout (little endian):
//
//	[0:4)   checksum  CRC32C over bytes [4:Size)
//	[4:12)  LSN       last WAL record applied to this page
//	[12]    type      leaf / internal / meta
//	[13]    reserved
//	[14:16) nslots
//	[16:18) freeEnd   start of the cell area (cells grow downward)
//	[18:..) slot array, 2 bytes per slot: offset of the cell
//
// A cell is: keyLen(u16) valLen(u16) key value.
package page

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

const (
	Size       = 4096
	headerSize = 18
	slotSize   = 2
	cellHeader = 4
)

type Type uint8

const (
	TypeLeaf Type = iota + 1
	TypeInternal
	TypeMeta
)

var (
	ErrFull     = errors.New("page: not enough space")
	ErrChecksum = errors.New("page: checksum mismatch")
	ErrNotFound = errors.New("page: key not found")
	ErrTooLarge = errors.New("page: entry can never fit in a page")
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// Page is a view over a Size-byte buffer.
type Page struct{ buf []byte }

// Init formats buf as an empty page of the given type.
func Init(buf []byte, t Type) *Page {
	if len(buf) != Size {
		panic("page: buffer must be exactly page.Size bytes")
	}
	for i := range buf {
		buf[i] = 0
	}
	p := &Page{buf: buf}
	buf[12] = byte(t)
	p.setFreeEnd(Size)
	return p
}

// Load wraps an existing buffer and verifies its checksum.
func Load(buf []byte) (*Page, error) {
	if len(buf) != Size {
		return nil, errors.New("page: bad buffer size")
	}
	p := &Page{buf: buf}
	if binary.LittleEndian.Uint32(buf[0:4]) != crc32.Checksum(buf[4:], castagnoli) {
		return nil, ErrChecksum
	}
	return p, nil
}

// Seal recomputes the checksum. Call before writing the page to disk.
func (p *Page) Seal() {
	binary.LittleEndian.PutUint32(p.buf[0:4], crc32.Checksum(p.buf[4:], castagnoli))
}

func (p *Page) Bytes() []byte { return p.buf }
func (p *Page) Type() Type    { return Type(p.buf[12]) }
func (p *Page) LSN() uint64   { return binary.LittleEndian.Uint64(p.buf[4:12]) }
func (p *Page) SetLSN(l uint64) {
	binary.LittleEndian.PutUint64(p.buf[4:12], l)
}
func (p *Page) NumSlots() int { return int(binary.LittleEndian.Uint16(p.buf[14:16])) }
func (p *Page) setNumSlots(n int) {
	binary.LittleEndian.PutUint16(p.buf[14:16], uint16(n))
}
func (p *Page) freeEnd() int { return int(binary.LittleEndian.Uint16(p.buf[16:18])) }
func (p *Page) setFreeEnd(n int) {
	// Size (4096) fits in uint16.
	binary.LittleEndian.PutUint16(p.buf[16:18], uint16(n))
}

func (p *Page) slotOff(i int) int { return headerSize + i*slotSize }
func (p *Page) cellOff(i int) int {
	return int(binary.LittleEndian.Uint16(p.buf[p.slotOff(i):]))
}

// FreeSpace is the contiguous free bytes between slot array and cells.
func (p *Page) FreeSpace() int {
	return p.freeEnd() - (headerSize + p.NumSlots()*slotSize)
}

// KeyAt and ValueAt return slices that alias the page buffer (zero-copy).
// They are valid only while the page is pinned and unmodified.
func (p *Page) KeyAt(i int) []byte {
	off := p.cellOff(i)
	kl := int(binary.LittleEndian.Uint16(p.buf[off:]))
	return p.buf[off+cellHeader : off+cellHeader+kl]
}

func (p *Page) ValueAt(i int) []byte {
	off := p.cellOff(i)
	kl := int(binary.LittleEndian.Uint16(p.buf[off:]))
	vl := int(binary.LittleEndian.Uint16(p.buf[off+2:]))
	s := off + cellHeader + kl
	return p.buf[s : s+vl]
}

// Search returns the slot index of the first key >= key and whether it is equal.
func (p *Page) Search(key []byte) (int, bool) {
	lo, hi := 0, p.NumSlots()
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if bytes.Compare(p.KeyAt(mid), key) < 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, lo < p.NumSlots() && bytes.Equal(p.KeyAt(lo), key)
}

// Get looks up key. The returned slice aliases the page.
func (p *Page) Get(key []byte) ([]byte, error) {
	i, ok := p.Search(key)
	if !ok {
		return nil, ErrNotFound
	}
	return p.ValueAt(i), nil
}

// MaxEntry is the largest key+value payload that can ever fit in a page.
const MaxEntry = Size - headerSize - slotSize - cellHeader

// Insert adds or replaces key. Returns ErrFull if the caller must split, and
// ErrTooLarge if the entry can never fit. On any error the page is unchanged:
// a failed replace keeps the old value.
func (p *Page) Insert(key, val []byte) error {
	if len(key)+len(val) > MaxEntry || len(key) > 0xFFFF || len(val) > 0xFFFF {
		return ErrTooLarge
	}
	i, found := p.Search(key)
	if !found {
		return p.insertAt(i, key, val)
	}
	old := append([]byte(nil), p.ValueAt(i)...)
	p.Delete(key)
	i, _ = p.Search(key)
	if err := p.insertAt(i, key, val); err != nil {
		// The old cell fit before, so it fits again after compaction.
		j, _ := p.Search(key)
		if rerr := p.insertAt(j, key, old); rerr != nil {
			panic("page: failed to restore entry after failed replace")
		}
		return err
	}
	return nil
}

func (p *Page) insertAt(i int, key, val []byte) error {
	need := cellHeader + len(key) + len(val) + slotSize
	if p.FreeSpace() < need {
		p.compact()
		if p.FreeSpace() < need {
			return ErrFull
		}
	}
	end := p.freeEnd() - (cellHeader + len(key) + len(val))
	binary.LittleEndian.PutUint16(p.buf[end:], uint16(len(key)))
	binary.LittleEndian.PutUint16(p.buf[end+2:], uint16(len(val)))
	copy(p.buf[end+cellHeader:], key)
	copy(p.buf[end+cellHeader+len(key):], val)
	p.setFreeEnd(end)

	n := p.NumSlots()
	copy(p.buf[p.slotOff(i+1):p.slotOff(n+1)], p.buf[p.slotOff(i):p.slotOff(n)])
	binary.LittleEndian.PutUint16(p.buf[p.slotOff(i):], uint16(end))
	p.setNumSlots(n + 1)
	return nil
}

// Delete removes key. Space is reclaimed lazily by compact.
func (p *Page) Delete(key []byte) bool {
	i, ok := p.Search(key)
	if !ok {
		return false
	}
	n := p.NumSlots()
	copy(p.buf[p.slotOff(i):p.slotOff(n-1)], p.buf[p.slotOff(i+1):p.slotOff(n)])
	p.setNumSlots(n - 1)
	return true
}

// compact rewrites live cells contiguously, reclaiming holes.
func (p *Page) compact() {
	n := p.NumSlots()
	tmp := make([]byte, Size)
	end := Size
	for i := 0; i < n; i++ {
		k, v := p.KeyAt(i), p.ValueAt(i)
		sz := cellHeader + len(k) + len(v)
		end -= sz
		binary.LittleEndian.PutUint16(tmp[end:], uint16(len(k)))
		binary.LittleEndian.PutUint16(tmp[end+2:], uint16(len(v)))
		copy(tmp[end+cellHeader:], k)
		copy(tmp[end+cellHeader+len(k):], v)
		binary.LittleEndian.PutUint16(p.buf[p.slotOff(i):], uint16(end))
	}
	copy(p.buf[end:], tmp[end:])
	p.setFreeEnd(end)
}

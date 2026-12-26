// Package brawl reads and writes Brawl fighter files.
package brawl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
)

var be = binary.BigEndian

const (
	Int     = 0
	Scalar  = 1
	Pointer = 2
	Bool    = 3
	Var     = 5
	Req     = 6
)

type Arg struct{ Type, Value uint32 }

type Event struct {
	ID   uint32
	Args []Arg
}

func I(v int) Arg                 { return Arg{Int, uint32(int32(v))} }
func U(v uint32) Arg              { return Arg{Int, v} }
func F(v float64) Arg             { return Arg{Scalar, uint32(int32(math.Round(v * 60000)))} }
func V(v uint32) Arg              { return Arg{Var, v} }
func R(v uint32) Arg              { return Arg{Req, v} }
func B(v uint32) Arg              { return Arg{Bool, v} }
func E(id uint32, a ...Arg) Event { return Event{id, a} }

const (
	fNames, fVisible, fMisc   = 0x00, 0x04, 0x10
	fEntry, fExit             = 0x24, 0x28
	fMain, fGfx, fSfx, fOther = 0x30, 0x34, 0x38, 0x3C
)

// Moveset is append only. New events go at the end and pointers are moved to them,
// so data we do not parse is left alone.
type Moveset struct {
	arc     []byte
	entries [][2][]byte
	after   []byte

	rest   []byte
	Data   []byte
	lookup map[uint32]bool
	tail   []byte
	counts [2]uint32
	table  uint32
}

func OpenMoveset(raw []byte) (m *Moveset, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("moveset doesn't add up: %v", r)
		}
	}()
	if len(raw) < 0x40 || string(raw[:4]) != "ARC\x00" {
		return nil, errors.New("not a Brawl .pac (compressed .pcs files won't do)")
	}
	m = &Moveset{arc: raw[:0x40], lookup: map[uint32]bool{}}
	off := 0x40
	for i := 0; i < int(be.Uint16(raw[6:])); i++ {
		h := append([]byte{}, raw[off:off+0x20]...)
		n := int(be.Uint32(h[4:]))
		m.entries = append(m.entries, [2][]byte{h, raw[off+0x20 : off+0x20+n]})
		off += 0x20 + (n+0x1F)&^0x1F
	}
	m.after = raw[off:]
	b := m.entries[0][1]
	if be.Uint16(m.entries[0][0]) != 1 || int(be.Uint32(b)) != len(b) {
		return nil, errors.New("this .pac doesn't start with a moveset; use Fit<Name>.pac, not a costume or motion file")
	}
	lo, ln := be.Uint32(b[4:]), be.Uint32(b[8:])
	m.counts = [2]uint32{be.Uint32(b[12:]), be.Uint32(b[16:])}
	m.rest = b[0x14:0x20]
	b = b[0x20:]
	m.Data = append([]byte{}, b[:lo]...)
	for i := uint32(0); i < ln; i++ {
		m.lookup[be.Uint32(b[lo+4*i:])] = true
	}
	m.tail = b[lo+4*ln:]
	str := 8 * (m.counts[0] + m.counts[1])
	found := false
	for i := uint32(0); i < m.counts[0]+m.counts[1]; i++ {
		s := m.tail[str+be.Uint32(m.tail[8*i+4:]):]
		if string(s[:bytes.IndexByte(s, 0)]) == "data" {
			m.table, found = be.Uint32(m.tail[8*i:]), true
		}
	}
	if !found || int(m.table)+0x40 > len(m.Data) {
		return nil, errors.New("the moveset has no main table")
	}
	return m, nil
}

func (m *Moveset) Save() []byte {
	for len(m.Data)%4 != 0 {
		m.Data = append(m.Data, 0)
	}
	var l []uint32
	for o := range m.lookup {
		l = append(l, o)
	}
	sort.Slice(l, func(i, j int) bool { return l[i] < l[j] })
	b := make([]byte, 0x14)
	be.PutUint32(b, uint32(0x20+len(m.Data)+4*len(l)+len(m.tail)))
	be.PutUint32(b[4:], uint32(len(m.Data)))
	be.PutUint32(b[8:], uint32(len(l)))
	be.PutUint32(b[12:], m.counts[0])
	be.PutUint32(b[16:], m.counts[1])
	b = append(append(b, m.rest...), m.Data...)
	for _, o := range l {
		b = be.AppendUint32(b, o)
	}
	m.entries[0][1] = append(b, m.tail...)
	out := append([]byte{}, m.arc...)
	for _, e := range m.entries {
		be.PutUint32(e[0][4:], uint32(len(e[1])))
		out = append(append(out, e[0]...), e[1]...)
		for len(e[1])&0x1F != 0 && len(out)&0x1F != 0 {
			out = append(out, 0)
		}
	}
	return append(out, m.after...)
}

func (m *Moveset) Word(o uint32) uint32       { return be.Uint32(m.Data[o:]) }
func (m *Moveset) SetWord(o, v uint32)        { be.PutUint32(m.Data[o:], v) }
func (m *Moveset) IsPointer(o uint32) bool    { return m.lookup[o] }
func (m *Moveset) field(f uint32) uint32      { return m.Word(m.table + f) }
func (m *Moveset) Slot(kind, i uint32) uint32 { return m.field(kind) + 4*i }

// Attributes is where the walk speed, weight and so on start.
func (m *Moveset) Attributes() uint32 { return m.field(8) }

func (m *Moveset) Point(o, to uint32) {
	m.lookup[o] = true
	m.SetWord(o, to)
}

func (m *Moveset) unpoint(o uint32) {
	delete(m.lookup, o)
	m.SetWord(o, 0)
}

func (m *Moveset) Subactions() []string {
	n := (m.field(fGfx) - m.field(fMain)) / 4
	out := make([]string, n)
	for i := range out {
		o := m.field(fNames) + 8*uint32(i) + 4
		if m.IsPointer(o) {
			s := m.Data[m.Word(o):]
			out[i] = string(s[:bytes.IndexByte(s, 0)])
		}
	}
	return out
}

func (m *Moveset) Events(o uint32) (out []Event) {
	for ; m.Word(o) != 0; o += 8 {
		id, a := m.Word(o), m.Word(o+4)
		e := Event{ID: id}
		for i := uint32(0); i < id>>8&0xFF; i++ {
			e.Args = append(e.Args, Arg{m.Word(a + 8*i), m.Word(a + 8*i + 4)})
		}
		out = append(out, e)
	}
	return
}

func (m *Moveset) Append(ev []Event) uint32 {
	for len(m.Data)%4 != 0 {
		m.Data = append(m.Data, 0)
	}
	base := uint32(len(m.Data))
	b := make([]byte, 8*(len(ev)+1))
	for i, e := range ev {
		if int(e.ID>>8&0xFF) != len(e.Args) {
			panic(fmt.Sprintf("event %08X takes %d values, got %d", e.ID, e.ID>>8&0xFF, len(e.Args)))
		}
		be.PutUint32(b[8*i:], e.ID)
		if len(e.Args) == 0 {
			continue
		}
		be.PutUint32(b[8*i+4:], base+uint32(len(b)))
		m.lookup[base+uint32(8*i+4)] = true
		for _, a := range e.Args {
			if a.Type == Pointer {
				m.lookup[base+uint32(len(b))+4] = true
			}
			b = be.AppendUint32(be.AppendUint32(b, a.Type), a.Value)
		}
	}
	m.Data = append(m.Data, b...)
	return base
}

const (
	Main  = fMain
	Gfx   = fGfx
	Sfx   = fSfx
	Other = fOther
)

func (m *Moveset) Script(kind uint32, sub int) []Event {
	o := m.Slot(kind, uint32(sub))
	if !m.IsPointer(o) {
		return nil
	}
	return m.Events(m.Word(o))
}

func (m *Moveset) SetScript(kind uint32, sub int, ev []Event) {
	m.Point(m.Slot(kind, uint32(sub)), m.Append(ev))
}

// status 0x112 is the first one
func (m *Moveset) SetAction(status int, entry, exit []Event) {
	i := uint32(status-0x112) * 4
	m.Point(m.field(fEntry)+i, m.Append(entry))
	m.Point(m.field(fExit)+i, m.Append(exit))
}

func (m *Moveset) SetAnimation(sub int, name string) {
	at := uint32(len(m.Data))
	m.Data = append(append(m.Data, name...), 0)
	for len(m.Data)%4 != 0 {
		m.Data = append(m.Data, 0)
	}
	m.Point(m.field(fNames)+8*uint32(sub)+4, at)
}

func (m *Moveset) ShareAnimation(sub, from int) {
	n := m.field(fNames)
	m.Point(n+8*uint32(sub)+4, m.Word(n+8*uint32(from)+4))
}

// bones[old] = new
func (m *Moveset) Renumber(bones []int) (done int) {
	put := func(o, v uint32) { m.SetWord(o, v); done++ }
	in := func(v uint32) bool { return int(v) < len(bones) }
	misc := m.field(fMisc)
	for i := uint32(0); i < m.Word(misc+0x10); i++ {
		o := m.Word(misc+0x0C) + 0x20*i + 28
		if w := m.Word(o); in(w >> 23) {
			put(o, uint32(bones[w>>23])<<23|w&0x7FFFFF)
		}
	}
	for _, l := range [][2]uint32{{0x24, 10}, {0x28, 2}, {0x30, 1}} {
		if !m.IsPointer(misc + l[0]) {
			continue
		}
		for k := uint32(0); k < l[1]; k++ {
			o := m.Word(misc+l[0]) + 4*k
			if w := m.Word(o); in(w) {
				put(o, uint32(bones[w]))
			}
		}
	}
	m.clearSwitches()
	end := uint32(len(m.Data))
	for o := uint32(0); o+8 <= end; o += 4 {
		if !m.IsPointer(o + 4) {
			continue
		}
		a := m.Word(o + 4)
		if a+16 > end {
			continue
		}
		switch m.Word(o) {
		case 0x06000D00, 0x06150F00:
			if w := m.Word(a + 4); m.Word(a) == Int && in(w>>16) {
				put(a+4, uint32(bones[w>>16])<<16|w&0xFFFF)
			}
		case 0x06080200:
			if w := m.Word(a + 4); m.Word(a) == Int && in(w) {
				put(a+4, uint32(bones[w]))
			}
		case 0x060F0500:
			if w := m.Word(a + 12); m.Word(a+8) == Int && in(w) {
				put(a+12, uint32(bones[w]))
			}
		case 0x0B000200, 0x0B010200:
			m.SetWord(o, 0x00020000)
			m.unpoint(o + 4)
		case 0x060A0800, 0x11001000, 0x111A1000, 0x111B1000, 0x11010A00:
			if w := m.Word(a + 12); m.Word(a+8) == Int && in(w) {
				put(a+12, uint32(bones[w]))
			}
		}
	}
	return
}

// The game sets these mesh switches when the fighter appears, so they have to
// stay. Their bone lists are emptied, because the bones are not the same anymore.
func (m *Moveset) clearSwitches() {
	v := m.table + fVisible
	if !m.IsPointer(v) {
		return
	}
	p := m.Word(v)
	count := m.Word(p + 4)
	if !m.IsPointer(p) || count > 64 {
		return
	}
	for kind := uint32(0); kind < 2; kind++ {
		o := m.Word(p) + 4*kind
		if !m.IsPointer(o) {
			continue
		}
		for s := uint32(0); s < count; s++ {
			list, n := m.Word(m.Word(o)+8*s), m.Word(m.Word(o)+8*s+4)
			for i := uint32(0); i < n && n < 64; i++ {
				m.SetWord(list+8*i+4, 0)
			}
		}
	}
}

func (m *Moveset) Actions() int { return int(m.field(fExit)-m.field(fEntry)) / 4 }

func (m *Moveset) Action(status int) (entry, exit []Event) {
	i := uint32(status-0x112) * 4
	if o := m.field(fEntry) + i; m.IsPointer(o) {
		entry = m.Events(m.Word(o))
	}
	if o := m.field(fExit) + i; m.IsPointer(o) {
		exit = m.Events(m.Word(o))
	}
	return
}

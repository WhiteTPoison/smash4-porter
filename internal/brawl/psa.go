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
	fSpots, fShadow, fHands   = 0x40, 0x48, 0x4C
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

// PlayOnce takes away the flag that repeats a subaction's animation.
func (m *Moveset) PlayOnce(sub int) {
	o := m.field(fNames) + 8*uint32(sub)
	m.SetWord(o, m.Word(o)&^(2<<16))
}

func (m *Moveset) ShareAnimation(sub, from int) {
	n := m.field(fNames)
	m.Point(n+8*uint32(sub)+4, m.Word(n+8*uint32(from)+4))
}

// Kirby and Wario change models, and their bone numbers start here.
const convertedBones = 400

// Renumber points the moveset at the bones of another skeleton: bones[old] = new.
func (m *Moveset) Renumber(bones []int) {
	to := func(v uint32) (uint32, bool) {
		if v >= convertedBones && int(v-convertedBones) < len(bones) {
			return uint32(bones[v-convertedBones]) + convertedBones, true
		}
		if int(v) < len(bones) {
			return uint32(bones[v]), true
		}
		return v, false
	}
	seen := map[uint32]bool{} // some lists overlap
	put := func(o, shift uint32) {
		if int(o)+4 > len(m.Data) || seen[o] || m.IsPointer(o) {
			return
		}
		w := m.Word(o)
		if n, ok := to(w >> shift); ok {
			seen[o] = true
			m.SetWord(o, n<<shift|w&(1<<shift-1))
		}
	}
	list := func(o, step, n uint32) {
		for i := uint32(0); i < n && i < 256; i++ {
			put(o+step*i, 0)
		}
	}
	misc := m.field(fMisc)
	for i := uint32(0); i < m.Word(misc+0x10); i++ {
		put(m.Word(misc+0x0C)+0x20*i+28, 23)
	}
	if m.IsPointer(misc + 0x04) { // glow of the Final Smash
		list(m.Word(misc+0x04), 0x14, m.Word(misc+0x08))
	}
	if m.IsPointer(misc + 0x24) {
		list(m.Word(misc+0x24), 4, 10)
	}
	hands := m.field(fHands)
	if m.IsPointer(misc + 0x28) {
		p := m.Word(misc + 0x28)
		list(p, 4, 3)
		if hands > p+0x18 && hands < p+0x40 {
			list(p+0x18, 4, (hands-p-0x18)/4)
		}
	}
	if m.IsPointer(m.table + fHands) {
		list(hands, 4, 4)
		if m.IsPointer(hands + 0x14) {
			list(m.Word(hands+0x14), 4, m.Word(hands+0x10))
		}
	}
	if m.IsPointer(misc + 0x40) { // what touches the ground
		p := m.Word(misc + 0x40)
		for i := uint32(0); m.IsPointer(p) && i < m.Word(p+4) && i < 16; i++ {
			if e := m.Word(m.Word(p) + 4*i); m.Word(e) == 0 && m.IsPointer(e+4) {
				list(m.Word(e+4), 4, m.Word(e+8))
			}
		}
	}
	for _, f := range []uint32{fSpots, fSpots + 4} { // bone, offset, rotation
		if p := m.field(f); m.IsPointer(m.table + f) {
			list(p, 0x1C, (m.next(p)-p)/0x1C)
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
			if m.Word(a) == Int {
				put(a+4, 16)
			}
		case 0x06080200:
			if m.Word(a) == Int {
				put(a+4, 0)
			}
		case 0x0B000200, 0x0B010200:
			m.SetWord(o, 0x00020000)
			m.unpoint(o + 4)
		case 0x060F0500, 0x060A0800, 0x11001000, 0x111A1000, 0x111B1000, 0x11010A00:
			if m.Word(a+8) == Int {
				put(a+12, 0)
			}
		}
	}
}

// next is where the data after o starts.
func (m *Moveset) next(o uint32) uint32 {
	end := uint32(len(m.Data))
	for p := range m.lookup {
		if int(p)+4 <= len(m.Data) {
			if v := m.Word(p); v > o && v < end {
				end = v
			}
		}
	}
	return end
}

// SetShadowBones says which bone moves each bone of the shadow model.
func (m *Moveset) SetShadowBones(bones []int) {
	at := uint32(len(m.Data))
	for _, b := range bones {
		m.Data = be.AppendUint32(m.Data, uint32(b))
	}
	m.Point(m.table+fShadow, at)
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

// Common reports whether every character may use a sound.
func Common(sound uint32) bool { return sound < 0x10A || sound == NoSound }

const NoSound = 0xFFFFFFFF

func soundEvent(id uint32) bool { return id>>24 == 0x0A && id>>8&0xFF > 0 }

// ownEffect: the high half of an effect's id is the file it comes from.
func ownEffect(id, first uint32) bool {
	return id>>24 == 0x11 && (first>>16 != 0 || id == 0x11031400 || id == 0x11050100)
}

func IsSound(e Event) bool { return soundEvent(e.ID) }

func IsHitbox(id uint32) bool { return id == 0x06000D00 || id == 0x06150F00 || id == 0x061B0500 }

// Neutral takes out the events that show, play or hit with something only the
// original character has.
func (m *Moveset) Neutral(old int) {
	live := m.live()
	end := uint32(len(m.Data))
	for o := uint32(0); o+8 <= end; o += 4 {
		id := m.Word(o)
		if id>>8&0xFF == 0 || !m.IsPointer(o+4) {
			continue
		}
		a := m.Word(o + 4)
		if a+8*(id>>8&0xFF) > end || m.Word(a) > Req {
			continue
		}
		first := m.Word(a + 4)
		gone := false
		switch id >> 24 {
		case 0x0A:
			gone = m.Word(a) == Int && !Common(first)
		case 0x10: // articles
			gone = true
		case 0x11:
			gone = m.Word(a) == Int && ownEffect(id, first)
		case 0x06:
			gone = IsHitbox(id) && int(o) < old && !live[o]
		}
		if gone {
			m.SetWord(o, 0x00020000)
			m.unpoint(o + 4)
		}
	}
	m.quiet()
}

// live has the place of every event that a subaction or action gets to.
func (m *Moveset) live() map[uint32]bool {
	seen := map[uint32]bool{}
	var walk func(o uint32)
	walk = func(o uint32) {
		for ; int(o)+8 <= len(m.Data) && m.Word(o) != 0 && !seen[o]; o += 8 {
			seen[o] = true
			if !m.IsPointer(o + 4) {
				continue
			}
			a := m.Word(o + 4)
			for i := uint32(0); i < m.Word(o)>>8&0xFF; i++ {
				if q := a + 8*i; int(q)+8 <= len(m.Data) && m.Word(q) == Pointer && m.IsPointer(q+4) {
					walk(m.Word(q + 4))
				}
			}
		}
	}
	lists := [][2]uint32{{fEntry, uint32(m.Actions())}, {fExit, uint32(m.Actions())}}
	for _, k := range []uint32{fMain, fGfx, fSfx, fOther} {
		lists = append(lists, [2]uint32{k, (m.field(fGfx) - m.field(fMain)) / 4})
	}
	for _, l := range lists {
		for i := uint32(0); i < l[1]; i++ {
			if o := m.field(l[0]) + 4*i; m.IsPointer(o) {
				walk(m.Word(o))
			}
		}
	}
	return seen
}

// quiet empties the lists of voices for getting hurt, attacking and so on.
func (m *Moveset) quiet() {
	at := m.field(fMisc) + 0x2C
	if !m.IsPointer(at) {
		return
	}
	p := m.Word(at)
	n := m.Word(p + 4)
	if !m.IsPointer(p) || n > 64 {
		return
	}
	for i := uint32(0); i < n; i++ {
		o := m.Word(p) + 8*i
		if !m.IsPointer(o) || m.Word(o+4) > 64 {
			continue
		}
		for k := uint32(0); k < m.Word(o+4); k++ {
			if s := m.Word(o) + 4*k; !Common(m.Word(s)) {
				m.SetWord(s, NoSound)
			}
		}
	}
}

// Capsule is a part of the body that can be hit.
type Capsule struct {
	From, To   [3]float64
	Size       float64
	Bone       int
	Zone, Part int // zone: 0 body, 1 hands, 3 legs; part: 1 body and arms, 2 head
}

func (m *Moveset) SetHurtboxes(list []Capsule) {
	at := uint32(len(m.Data))
	f := func(v float64) { m.Data = be.AppendUint32(m.Data, floatBits(v)) }
	for _, c := range list {
		for _, v := range [][3]float64{c.From, c.To} {
			f(v[0])
			f(v[1])
			f(v[2])
		}
		f(c.Size)
		m.Data = be.AppendUint32(m.Data, uint32(c.Bone)<<23|uint32(c.Zone)<<21|uint32(c.Part)<<19|1<<16)
	}
	misc := m.field(fMisc)
	m.Point(misc+0x0C, at)
	m.SetWord(misc+0x10, uint32(len(list)))
}

// SetLedgeReach takes boxes of x, y, width and height.
func (m *Moveset) SetLedgeReach(list [][4]float64) {
	misc := m.field(fMisc)
	if !m.IsPointer(misc + 0x14) {
		return
	}
	for i := 0; i < min(len(list), int(m.Word(misc+0x18))); i++ {
		for k, v := range list[i] {
			m.SetWord(m.Word(misc+0x14)+uint32(16*i+4*k), floatBits(v))
		}
	}
}

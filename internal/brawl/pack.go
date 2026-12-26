package brawl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
)

func pad(b []byte, n int) []byte {
	for len(b)%n != 0 {
		b = append(b, 0)
	}
	return b
}

type Entry struct {
	Type, Index uint16
	Group       uint8
	head        [0x20]byte
	Data        []byte
}

const (
	TypeMisc    = 1
	TypeModel   = 2
	TypeTexture = 3
	TypeAnim    = 4
)

type Pac struct {
	head    [0x40]byte
	Entries []*Entry
}

func OpenPac(b []byte) (*Pac, error) {
	b, err := Unpack(b)
	if err != nil {
		return nil, err
	}
	if len(b) < 0x40 || string(b[:4]) != "ARC\x00" {
		return nil, errors.New("not a Brawl .pac")
	}
	p := &Pac{}
	copy(p.head[:], b)
	o := 0x40
	for i := 0; i < int(be.Uint16(b[6:])); i++ {
		if o+0x20 > len(b) {
			return nil, errors.New(".pac cut short")
		}
		e := &Entry{Type: be.Uint16(b[o:]), Index: be.Uint16(b[o+2:]), Group: b[o+8]}
		copy(e.head[:], b[o:])
		n := int(be.Uint32(b[o+4:]))
		o += 0x20
		if n < 0 || o+n > len(b) {
			return nil, errors.New(".pac cut short")
		}
		e.Data = b[o : o+n]
		p.Entries = append(p.Entries, e)
		o += (n + 0x1F) &^ 0x1F
	}
	return p, nil
}

func (p *Pac) Find(kind, index uint16, group uint8) *Entry {
	for _, e := range p.Entries {
		if e.Type == kind && e.Index == index && e.Group == group {
			return e
		}
	}
	return nil
}

func (p *Pac) Bytes() []byte {
	b := append([]byte{}, p.head[:]...)
	be.PutUint16(b[6:], uint16(len(p.Entries)))
	for _, e := range p.Entries {
		h := e.head
		if h[0] == 0 && h[1] == 0 {
			be.PutUint16(h[:], e.Type)
			be.PutUint16(h[2:], e.Index)
			h[8] = e.Group
			be.PutUint16(h[10:], 0xFFFF)
		}
		be.PutUint32(h[4:], uint32(len(e.Data)))
		b = append(append(b, h[:]...), e.Data...)
		b = pad(b, 0x20)
	}
	return b
}

func Unpack(b []byte) (out []byte, err error) {
	if len(b) < 8 || b[0] != 0x11 {
		return b, nil
	}
	defer func() {
		if recover() != nil {
			err = errors.New("compressed file cut short")
		}
	}()
	n, at := int(b[1])|int(b[2])<<8|int(b[3])<<16, 4
	if n == 0 {
		n, at = int(binary.LittleEndian.Uint32(b[4:])), 8
	}
	out = make([]byte, 0, n)
	for len(out) < n {
		flags := b[at]
		at++
		for bit := 0; bit < 8 && len(out) < n; bit++ {
			if flags&(0x80>>bit) == 0 {
				out = append(out, b[at])
				at++
				continue
			}
			c := int(b[at])
			run := 0
			switch c >> 4 {
			case 0:
				run = (c&15<<4 | int(b[at+1])>>4) + 0x11
				at++
			case 1:
				run = (c&15<<12 | int(b[at+1])<<4 | int(b[at+2])>>4) + 0x111
				at += 2
			default:
				run = c>>4 + 1
			}
			back := (int(b[at])&15<<8 | int(b[at+1])) + 1
			at += 2
			for ; run > 0; run-- {
				out = append(out, out[len(out)-back])
			}
		}
	}
	return out, nil
}

func Compress(b []byte) []byte {
	out := []byte{0x11, byte(len(b)), byte(len(b) >> 8), byte(len(b) >> 16)}
	const window, tries = 0x1000, 48
	head := map[uint32]int{}
	prev := make([]int, len(b))
	key := func(i int) uint32 { return uint32(b[i])<<16 | uint32(b[i+1])<<8 | uint32(b[i+2]) }
	enter := func(i int) {
		if i+3 > len(b) {
			return
		}
		if p, ok := head[key(i)]; ok {
			prev[i] = p
		} else {
			prev[i] = -1
		}
		head[key(i)] = i
	}
	for i := 0; i < len(b); {
		mark := len(out)
		out = append(out, 0)
		for bit := 0; bit < 8 && i < len(b); bit++ {
			run, back := 0, 0
			if i+3 <= len(b) {
				p, ok := head[key(i)]
				for t := 0; ok && p >= 0 && i-p <= window && t < tries; t++ {
					n := 3
					for i+n < len(b) && b[p+n] == b[i+n] && n < 0x10110 {
						n++
					}
					if n > run {
						run, back = n, i-p
					}
					p = prev[p]
				}
			}
			if run < 3 {
				out = append(out, b[i])
				enter(i)
				i++
				continue
			}
			out[mark] |= 0x80 >> bit
			d := back - 1
			switch {
			case run > 0x110:
				n := run - 0x111
				out = append(out, 0x10|byte(n>>12), byte(n>>4), byte(n<<4)|byte(d>>8), byte(d))
			case run > 0x10:
				n := run - 0x11
				out = append(out, byte(n>>4), byte(n<<4)|byte(d>>8), byte(d))
			default:
				out = append(out, byte(run-1)<<4|byte(d>>8), byte(d))
			}
			for ; run > 0; run-- {
				enter(i)
				i++
			}
		}
	}
	return out
}

// offset at At, relative to From, gets patched when the string table is written
type nameRef struct {
	At, From int
	Name     string
}

type buffer struct {
	b     []byte
	names []nameRef
}

func (x *buffer) u8(v ...uint8) { x.b = append(x.b, v...) }
func (x *buffer) u16(v ...int) {
	for _, q := range v {
		x.b = be.AppendUint16(x.b, uint16(q))
	}
}
func (x *buffer) u32(v ...int) {
	for _, q := range v {
		x.b = be.AppendUint32(x.b, uint32(q))
	}
}
func (x *buffer) f32(v ...float64) {
	for _, q := range v {
		x.b = be.AppendUint32(x.b, floatBits(q))
	}
}
func (x *buffer) at(o, v int) { be.PutUint32(x.b[o:], uint32(v)) }
func (x *buffer) pad(n int)   { x.b = pad(x.b, n) }
func (x *buffer) name(from int, s string) {
	x.names = append(x.names, nameRef{len(x.b), from, s})
	x.u32(0)
}

func (x *buffer) add(y *buffer) int {
	o := len(x.b)
	x.b = append(x.b, y.b...)
	for _, n := range y.names {
		x.names = append(x.names, nameRef{n.At + o, n.From + o, n.Name})
	}
	return o
}

// patricia tree over the name bits, same layout the game uses
func (x *buffer) index(names []string) (start int, slots []int) {
	type node struct{ id, left, right int }
	bit := func(s string, id int) bool { return id>>3 < len(s) && s[id>>3]>>(id&7)&1 == 1 }
	all := append([]string{""}, names...)
	n := make([]node, len(all))
	n[0] = node{id: 0xFFFF}
	find := func(s string, stop int) (parent, at int) {
		parent, at = 0, n[0].left
		for n[at].id < n[parent].id && n[at].id > stop {
			parent = at
			if bit(s, n[at].id) {
				at = n[at].right
			} else {
				at = n[at].left
			}
		}
		return
	}
	for i := 1; i < len(all); i++ {
		s := all[i]
		_, near := find(s, -1)
		id := 8*max(len(s), len(all[near])) - 1
		for id > 0 && bit(s, id) == bit(all[near], id) {
			id--
		}
		parent, at := find(s, id)
		n[i] = node{id, at, i}
		if !bit(s, id) {
			n[i].left, n[i].right = i, at
		}
		if parent != 0 && bit(s, n[parent].id) {
			n[parent].right = i
		} else {
			n[parent].left = i
		}
	}
	start = len(x.b)
	x.u32(8+16*len(all), len(names))
	for i, q := range n {
		x.u16(q.id, 0, q.left, q.right)
		if i == 0 {
			x.u32(0, 0)
			continue
		}
		x.name(start, all[i])
		slots = append(slots, len(x.b))
		x.u32(0)
	}
	return
}

type Res struct {
	Folder, Name string
	buffer
}

const (
	Models    = "3DModels(NW4R)"
	Palettes  = "Palettes(NW4R)"
	TexturesF = "Textures(NW4R)"
	AnimsF    = "AnmChr(NW4R)"
	AnimVis   = "AnmVis(NW4R)"
	AnimClr   = "AnmClr(NW4R)"
	AnimPat   = "AnmTexPat(NW4R)"
	AnimSrt   = "AnmTexSrt(NW4R)"
	AnimShp   = "AnmShp(NW4R)"
)

var folderOrder = []string{Models, Palettes, TexturesF, AnimsF, AnimVis, AnimClr, AnimPat, AnimSrt, AnimShp}

func WriteRes(list []*Res) []byte {
	x := &buffer{}
	x.b = append(x.b, "bres"...)
	x.u16(0xFEFF, 0)
	x.u32(0)
	x.u16(0x10, 1+len(list))
	x.b = append(x.b, "root"...)
	x.u32(0)
	byFolder := map[string][]*Res{}
	for _, r := range list {
		byFolder[r.Folder] = append(byFolder[r.Folder], r)
	}
	var folders []string
	for _, f := range folderOrder {
		if len(byFolder[f]) > 0 {
			folders = append(folders, f)
		}
	}
	start, slots := x.index(folders)
	type place struct {
		r           *Res
		slot, start int
	}
	var todo []place
	for i, f := range folders {
		x.at(slots[i], len(x.b)-start)
		var names []string
		for _, r := range byFolder[f] {
			names = append(names, r.Name)
		}
		s, sl := x.index(names)
		for k, r := range byFolder[f] {
			todo = append(todo, place{r, sl[k], s})
		}
	}
	x.at(0x14, len(x.b)-0x10)
	for _, t := range todo {
		if t.r.Folder == Models || t.r.Folder == TexturesF || t.r.Folder == Palettes {
			x.pad(0x20)
		} else {
			x.pad(4)
		}
		o := x.add(&t.r.buffer)
		x.at(o+12, -o)
		x.at(t.slot, o-t.start)
	}
	x.pad(4)
	where, names := map[string]int{}, []string{}
	for _, n := range x.names {
		if _, ok := where[n.Name]; !ok {
			where[n.Name] = 0
			names = append(names, n.Name)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		x.u32(len(n))
		where[n] = len(x.b)
		x.b = append(append(x.b, n...), 0)
		x.pad(4)
	}
	for _, n := range x.names {
		x.at(n.At, where[n.Name]-n.From)
	}
	x.pad(0x80)
	x.at(8, len(x.b))
	return x.b
}

func text(b []byte, o int) string {
	s, _, _ := strings.Cut(string(b[o:min(len(b), o+256)]), "\x00")
	return s
}

type slot struct {
	name string
	at   int
}

func readIndex(b []byte, o int) (out []slot) {
	for i := 1; i <= int(be.Uint32(b[o+4:])); i++ {
		e := o + 8 + 16*i
		out = append(out, slot{text(b, o+int(be.Uint32(b[e+8:]))), o + int(be.Uint32(b[e+12:]))})
	}
	return
}

func ReadRes(b []byte) (out []*Res, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("resource file doesn't add up: %v", r)
		}
	}()
	if len(b) < 0x20 || string(b[:4]) != "bres" {
		return nil, errors.New("not a resource file")
	}
	for _, f := range readIndex(b, int(be.Uint16(b[12:]))+8) {
		for _, e := range readIndex(b, f.at) {
			r := &Res{Folder: f.name, Name: e.name}
			out = append(out, r)
			if f.name == Models {
				continue
			}
			end := e.at + (int(be.Uint32(b[e.at+4:]))+3)&^3
			r.b = append([]byte{}, b[e.at:min(len(b), end)]...)
			ref := func(at, from int) {
				if v := int(be.Uint32(r.b[at:])); v != 0 {
					r.names = append(r.names, nameRef{at, from, text(b, e.at+from+v)})
				}
			}
			ref(0x14, 0)
			switch f.name {
			case AnimsF, AnimVis, AnimClr, AnimSrt:
				g := int(be.Uint32(r.b[0x10:]))
				for i := 1; i <= int(be.Uint32(r.b[g+4:])); i++ {
					q := g + 8 + 16*i
					ref(q+8, g)
					d := g + int(be.Uint32(r.b[q+12:]))
					ref(d, d)
				}
			case TexturesF, Palettes:
			default:
				r.b, r.names = nil, nil
			}
		}
	}
	return
}

func (r *Res) Frames() int {
	if r.Folder != AnimsF || len(r.b) < 0x28 {
		return 0
	}
	return int(be.Uint16(r.b[0x1C:]))
}

func (r *Res) Loops() bool { return len(r.b) >= 0x28 && be.Uint32(r.b[0x20:]) != 0 }

func (r *Res) Size() int { return len(r.b) }

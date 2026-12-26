package brawl

import "math"

func floatBits(v float64) uint32 { return math.Float32bits(float32(v)) }

type Key struct {
	F    int
	V, T float64
}

type Channels struct {
	Bone string
	Keys [9][]Key
	Rest [9]float64
}

type animHead struct {
	magic         string
	version, head int
}

func animation(magic string, version, headSize int, name string, frames, entries int, loop bool) *buffer {
	x := &buffer{}
	x.b = append(x.b, magic...)
	x.u32(0, version, 0, headSize)
	x.name(0, name)
	x.u32(0)
	x.u16(frames, entries)
	x.u32(0)
	if loop {
		x.at(0x20, 1)
	}
	for len(x.b) < headSize {
		x.u32(0)
	}
	return x
}

func one(k []Key) bool { return len(k) == 1 }

func Motion(name string, frames int, loop bool, bones []Channels) *Res {
	x := animation("CHR0", 4, 0x28, name, frames, len(bones), loop)
	var names []string
	for _, b := range bones {
		names = append(names, b.Bone)
	}
	start, slots := x.index(names)
	type late struct {
		slot, entry, format int
		keys                []Key
	}
	var todo []late
	for i, b := range bones {
		entry := len(x.b)
		x.at(slots[i], entry-start)
		x.name(entry, b.Bone)
		x.u32(0)
		code := uint32(1)
		for g := 0; g < 3; g++ {
			var ks [3][]Key
			plain, fixed := true, true
			neutral := 0.0
			if g == 0 {
				neutral = 1
			}
			for k := range ks {
				ks[k] = b.Keys[3*g+k]
				if len(ks[k]) == 0 {
					ks[k] = []Key{{0, b.Rest[3*g+k], 0}}
				}
				fixed = fixed && one(ks[k])
				plain = plain && one(ks[k]) && math.Abs(ks[k][0].V-neutral) < 1e-4
			}
			if plain {
				code |= 1<<(4+g) | 7<<(13+3*g)
				if g == 0 {
					code |= 1 << 3
				}
				continue
			}
			code |= 1 << (22 + g)
			format := 0
			if !fixed {
				format = keyFormat(frames, ks)
				if g == 0 {
					code |= uint32(format) << 25
				} else {
					code |= uint32(format) << (24 + 3*g)
				}
			}
			for k := range ks {
				if one(ks[k]) {
					code |= 1 << (13 + 3*g + k)
					x.f32(ks[k][0].V)
				} else {
					todo = append(todo, late{len(x.b), entry, format, ks[k]})
					x.u32(0)
				}
			}
		}
		x.at(entry+4, int(code))
	}
	for _, t := range todo {
		x.at(t.slot, len(x.b)-t.entry)
		x.keys(t.format, t.keys)
	}
	x.at(4, len(x.b))
	return &Res{Folder: AnimsF, Name: name, buffer: *x}
}

const (
	key4 = 1 // 8 bits of frame, 12 of value, 12 of slope
	key6 = 2 // 11, 16, 16
	keyF = 3
)

func keyFormat(frames int, ks [3][]Key) int {
	top := 0.0
	for _, k := range ks {
		for _, q := range k {
			top = max(top, math.Abs(q.T))
		}
	}
	switch {
	case frames <= 255 && top < 63.9:
		return key4
	case frames <= 2047 && top < 127.9:
		return key6
	}
	return keyF
}

func (x *buffer) keys(format int, ks []Key) {
	x.u16(len(ks), 0)
	x.f32(1 / float64(max(1, ks[len(ks)-1].F-ks[0].F)))
	if format == keyF {
		for _, k := range ks {
			x.f32(float64(k.F), k.V, k.T)
		}
		return
	}
	lo, hi := ks[0].V, ks[0].V
	for _, k := range ks {
		lo, hi = min(lo, k.V), max(hi, k.V)
	}
	most := 4095.0
	if format == key6 {
		most = 65535
	}
	step := (hi - lo) / most
	x.f32(step, lo)
	for _, k := range ks {
		v := 0
		if step > 0 {
			v = int(max(0, min(most, math.Round((k.V-lo)/step))))
		}
		if format == key4 {
			x.u32(k.F<<24 | v<<12 | int(math.Round(k.T*32))&0xFFF)
		} else {
			x.u16(k.F<<5, v, int(math.Round(k.T*256)))
		}
	}
	x.pad(4)
}

type Switch struct {
	Bone string
	On   []bool
}

func Visibility(name string, frames int, loop bool, list []Switch) *Res {
	x := animation("VIS0", 3, 0x24, name, frames, len(list), loop)
	var names []string
	for _, s := range list {
		names = append(names, s.Bone)
	}
	start, slots := x.index(names)
	for i, s := range list {
		x.at(slots[i], len(x.b)-start)
		x.name(len(x.b), s.Bone)
		same := true
		for _, on := range s.On {
			same = same && on == s.On[0]
		}
		if same {
			f := 2
			if len(s.On) > 0 && s.On[0] {
				f = 3
			}
			x.u32(f)
			continue
		}
		x.u32(0)
		bits := make([]int, frames/32+1)
		for f := 0; f < 32*len(bits); f++ {
			if s.On[min(f, len(s.On)-1)] {
				bits[f/32] |= 1 << (31 - f%32)
			}
		}
		x.u32(bits...)
	}
	x.at(4, len(x.b))
	return &Res{Folder: AnimVis, Name: name, buffer: *x}
}

package brawl

import (
	"fmt"
	"math"
)

func float(b []byte) float64 { return float64(math.Float32frombits(be.Uint32(b))) }

// Tracks reads an animation. Each bone has scale, rotation in degrees and position, with a
// value for every frame, a single one when it stays the same, or none.
func (r *Res) Tracks() (out map[string]*[9][]float64, err error) {
	defer func() {
		if e := recover(); e != nil {
			out, err = nil, fmt.Errorf("%s can't be read: %v", r.Name, e)
		}
	}()
	names := map[int]string{}
	for _, n := range r.names {
		names[n.At] = n.Name
	}
	out = map[string]*[9][]float64{}
	g := int(be.Uint32(r.b[0x10:]))
	for i := 1; i <= int(be.Uint32(r.b[g+4:])); i++ {
		d := g + int(be.Uint32(r.b[g+8+16*i+12:]))
		out[names[d]] = readTracks(r.b[d:], r.Frames())
	}
	return
}

func readTracks(b []byte, frames int) *[9][]float64 {
	code := be.Uint32(b[4:])
	v := &[9][]float64{}
	at := 8
	for g := range 3 {
		if code>>(22+g)&1 == 0 {
			if code>>(7+g)&1 == 0 {
				rest := 0.0
				if g == 0 {
					rest = 1
				}
				for k := range 3 {
					v[3*g+k] = []float64{rest}
				}
			}
			continue
		}
		format := code >> 25 & 3
		if g > 0 {
			format = code >> (24 + 3*g) & 7
		}
		same := code>>(4+g)&1 != 0
		for k := range 3 {
			if same && k > 0 {
				v[3*g+k] = v[3*g]
				continue
			}
			if code>>(13+3*g+k)&1 != 0 {
				v[3*g+k] = []float64{float(b[at:])}
			} else {
				v[3*g+k] = readKeys(b[be.Uint32(b[at:]):], format, frames)
			}
			at += 4
		}
	}
	return v
}

func readKeys(b []byte, format uint32, frames int) []float64 {
	out := make([]float64, max(1, frames))
	if format > keyF {
		for i := range out {
			switch format {
			case 4:
				out[i] = float(b[4:]) + float(b)*float64(b[8+i])
			case 5:
				out[i] = float(b[4:]) + float(b)*float64(be.Uint16(b[8+2*i:]))
			default:
				out[i] = float(b[4*i:])
			}
		}
		return out
	}
	type key struct{ f, v, t float64 }
	list := make([]key, be.Uint16(b))
	for i := range list {
		switch format {
		case key4:
			w := be.Uint32(b[16+4*i:])
			list[i] = key{float64(w >> 24), float(b[12:]) + float(b[8:])*float64(w>>12&0xFFF), float64(int32(w<<20)>>20) / 32}
		case key6:
			q := b[16+6*i:]
			list[i] = key{float64(int16(be.Uint16(q))) / 32, float(b[12:]) + float(b[8:])*float64(be.Uint16(q[2:])), float64(int16(be.Uint16(q[4:]))) / 256}
		default:
			q := b[8+12*i:]
			list[i] = key{float(q), float(q[4:]), float(q[8:])}
		}
	}
	n := 0
	for i := range out {
		f := float64(i)
		for n+1 < len(list) && list[n+1].f <= f {
			n++
		}
		p := list[n]
		if f <= p.f || n+1 == len(list) {
			out[i] = p.v
			continue
		}
		q := list[n+1]
		l := q.f - p.f
		u := (f - p.f) / l
		out[i] = p.v + u*u*(3-2*u)*(q.v-p.v) + l*u*(u-1)*((u-1)*p.t+u*q.t)
	}
	return out
}

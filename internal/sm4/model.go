package sm4

import (
	"errors"
	"fmt"
	"math"
)

type Weight struct {
	Bone int
	W    float64
}

type Vertex struct {
	P, N    [3]float64
	T, B    [3]float64
	Color   [4]float64
	UV      [2]float64
	UV2     [2]float64
	Weights []Weight
}

type Mesh struct {
	Object   string
	Part     int
	Verts    []Vertex
	Tris     [][3]int
	Textures []uint32
	Maps     []uint32 // every texture of the material, in file order
	Flags    uint32
	Blend    bool
	Mix      [2]uint16
	Cutout   bool
	Wrap     [2]uint8 // 1 repeat, 2 mirror, 3 clamp
	Wrap2    [2]uint8
	TwoSided bool
	Props    map[string][4]float64
}

func (m *Mesh) Name() string {
	if m.Part == 0 {
		return m.Object
	}
	return fmt.Sprintf("%s_M%d", m.Object, m.Part)
}

func half(b []byte) float64 {
	h := be.Uint16(b)
	s, e, m := float64(1), int(h>>10&31), float64(h&1023)
	if h>>15 != 0 {
		s = -1
	}
	switch e {
	case 0:
		return s * math.Ldexp(m, -24)
	case 31:
		return 0
	}
	return s * math.Ldexp(1+m/1024, e-15)
}

func properties(b, names []byte) map[string][4]float64 {
	out := map[string][4]float64{}
	for len(b) >= 32 {
		out[cstr(names[be.Uint32(b[4:]):])] = [4]float64{f32(b[16:]), f32(b[20:]), f32(b[24:]), f32(b[28:])}
		next := be.Uint32(b)
		if next == 0 {
			break
		}
		b = b[next:]
	}
	return out
}

// Unrigged objects use the bone in their header.
func Model(d []byte) (out []Mesh, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("model data doesn't add up: %v", r)
		}
	}()
	if len(d) < 0x30 || string(d[:4]) != "NDP3" {
		return nil, errors.New("not a Wii U .nud")
	}
	nobj := int(be.Uint16(d[10:]))
	poly, idx, vtx, add := int(be.Uint32(d[16:])), int(be.Uint32(d[20:])), int(be.Uint32(d[24:])), int(be.Uint32(d[28:]))
	ist := 0x30 + poly
	vst := ist + idx
	ast := vst + vtx
	nst := ast + add
	for i := 0; i < nobj; i++ {
		h := d[0x30+0x30*i+0x20:]
		name := cstr(d[nst+int(be.Uint32(h)):])
		kind, single := be.Uint16(h[6:]), int(int16(be.Uint16(h[8:])))
		count, pos := int(be.Uint16(h[10:])), int(be.Uint32(h[12:]))
		for k := 0; k < count; k++ {
			p := d[pos+0x30*k:]
			m := Mesh{Object: name, Part: k}
			io, vo, ao := int(be.Uint32(p)), int(be.Uint32(p[4:])), int(be.Uint32(p[8:]))
			vc, vf, uf := int(be.Uint16(p[12:])), int(p[14]), int(p[15])
			ic, pf := int(be.Uint16(p[0x20:])), p[0x23]
			if len(p) > 0x22 && p[0x22] != 0 {
				pf = p[0x22]
			}
			ntype, btype, nuv, ctype := vf&15, vf>>4, uf>>4, uf&14
			nsize := map[int]int{0: 4, 1: 16, 2: 36, 3: 52, 6: 8, 7: 24}
			ns, ok := nsize[ntype]
			if !ok {
				return nil, fmt.Errorf("%s: vertex layout %x", name, vf)
			}
			bsize := map[int]int{0: 0, 1: 32, 2: 16, 4: 8}[btype]
			csize := map[int]int{0: 0, 2: 4, 4: 8}[ctype]
			usize := 4
			if uf&1 != 0 {
				usize = 8
			}
			ustep := csize + nuv*usize
			pstep := 12 + ns + bsize
			for v := 0; v < vc; v++ {
				var a, u []byte
				if btype == 0 {
					a = d[vst+vo+(pstep+ustep)*v:]
					u = a[pstep:]
				} else {
					a = d[ast+ao+pstep*v:]
					u = d[vst+vo+ustep*v:]
				}
				x := Vertex{P: [3]float64{f32(a), f32(a[4:]), f32(a[8:])}}
				switch ntype {
				case 1, 2, 3:
					x.N = [3]float64{f32(a[16:]), f32(a[20:]), f32(a[24:])}
					if ntype == 3 {
						x.B = [3]float64{f32(a[32:]), f32(a[36:]), f32(a[40:])}
						x.T = [3]float64{f32(a[48:]), f32(a[52:]), f32(a[56:])}
					}
				case 6, 7:
					x.N = [3]float64{half(a[12:]), half(a[14:]), half(a[16:])}
					if ntype == 7 {
						x.B = [3]float64{half(a[20:]), half(a[22:]), half(a[24:])}
						x.T = [3]float64{half(a[28:]), half(a[30:]), half(a[32:])}
					}
				}
				x.Color = [4]float64{1, 1, 1, 1}
				for k := range x.Color {
					switch ctype {
					case 2:
						x.Color[k] = min(1, float64(u[k])/127)
					case 4:
						x.Color[k] = min(1, half(u[2*k:])*2)
					}
				}
				uv := func(k int) [2]float64 {
					q := u[csize+k*usize:]
					if usize == 8 {
						return [2]float64{f32(q), f32(q[4:])}
					}
					return [2]float64{half(q), half(q[2:])}
				}
				if nuv > 0 {
					x.UV = uv(0)
				}
				if nuv > 1 {
					x.UV2 = uv(1)
				}
				b := a[12+ns:]
				for j := 0; j < 4 && btype != 0; j++ {
					var w Weight
					switch btype {
					case 1:
						w = Weight{int(be.Uint32(b[4*j:])), f32(b[16+4*j:])}
					case 2:
						w = Weight{int(be.Uint16(b[2*j:])), half(b[8+2*j:])}
					case 4:
						w = Weight{int(b[j]), float64(b[4+j]) / 255}
					}
					if w.W > 0.001 {
						x.Weights = append(x.Weights, w)
					}
				}
				if btype == 0 || len(x.Weights) == 0 {
					x.Weights = []Weight{{max(0, single), 1}}
				}
				m.Verts = append(m.Verts, x)
			}
			_ = kind
			tri := func(a, b, c int) {
				if a != b && b != c && a != c {
					m.Tris = append(m.Tris, [3]int{a, b, c})
				}
			}
			ix := func(j int) int { return int(be.Uint16(d[ist+io+2*j:])) }
			if pf&0x40 != 0 {
				for j := 0; j+2 < ic; j += 3 {
					tri(ix(j), ix(j+1), ix(j+2))
				}
			} else {
				for j, run := 0, 0; j < ic; j++ {
					if ix(j) == 0xFFFF {
						run = 0
						continue
					}
					if run++; run >= 3 {
						if run%2 == 1 {
							tri(ix(j-2), ix(j-1), ix(j))
						} else {
							tri(ix(j-1), ix(j-2), ix(j))
						}
					}
				}
			}
			for q := 0; q < 4; q++ {
				at := int(be.Uint32(p[16+4*q:]))
				if at == 0 {
					continue
				}
				t := d[at:]
				n := int(be.Uint16(t[10:]))
				if q == 0 && n > 0 {
					m.Wrap = [2]uint8{t[0x20+12], t[0x20+13]}
				}
				if q == 0 && n > 1 {
					m.Wrap2 = [2]uint8{t[0x38+12], t[0x38+13]}
				}
				for j := 0; j < n; j++ {
					m.Textures = append(m.Textures, be.Uint32(t[0x20+0x18*j:]))
				}
				if q == 0 {
					m.Flags = be.Uint32(t)
					m.Blend = be.Uint16(t[8:]) != 0 && be.Uint16(t[12:]) != 0
					m.Mix = [2]uint16{be.Uint16(t[8:]), be.Uint16(t[12:])}
					m.Cutout = t[14] != 0
					m.TwoSided = be.Uint16(t[18:]) == 0
					m.Maps = append([]uint32{}, m.Textures...)
					m.Props = properties(t[0x20+0x18*n:], d[nst:])
				}
			}
			out = append(out, m)
		}
	}
	return out, nil
}

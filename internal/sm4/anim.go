package sm4

import (
	"errors"
	"fmt"
	"math"
	"regexp"
)

type Track struct{ T, R, S [][3]float64 } // R in radians, applied Z, Y, X

type Anim struct {
	Name   string
	Frames int
	Tracks map[int]*Track
}

var animName = regexp.MustCompile(`^Fit\w*?[A-Z]\d\d([A-Z]\w*)\.(omo|mta)$`)

func AnimName(file string) (string, bool) {
	m := animName.FindStringSubmatch(file)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func (a *Anim) Pose(rest, bones []Bone, frame int) {
	copy(bones, rest)
	at := func(v [][3]float64, into *[3]float64) {
		if len(v) > 0 {
			*into = v[min(frame, len(v)-1)]
		}
	}
	for i, t := range a.Tracks {
		at(t.T, &bones[i].T)
		at(t.R, &bones[i].R)
		at(t.S, &bones[i].S)
	}
	Pose(bones)
}

func euler(q [4]float64) [3]float64 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	s := max(-1, min(1, 2*(w*y-z*x)))
	if math.Abs(s) > 0.99999 {
		return [3]float64{2 * math.Atan2(x, w), math.Copysign(math.Pi/2, s), 0}
	}
	return [3]float64{math.Atan2(2*(w*x+y*z), 1-2*(x*x+y*y)), math.Asin(s), math.Atan2(2*(w*z+x*y), 1-2*(y*y+z*z))}
}

func near(e, p [3]float64) [3]float64 {
	turn := func(v, t float64) float64 { return v + 2*math.Pi*math.Round((t-v)/(2*math.Pi)) }
	var a, b [3]float64
	alt := [3]float64{e[0] + math.Pi, math.Pi - e[1], e[2] + math.Pi}
	da, db := 0.0, 0.0
	for k := range a {
		a[k], b[k] = turn(e[k], p[k]), turn(alt[k], p[k])
		da += math.Abs(a[k] - p[k])
		db += math.Abs(b[k] - p[k])
	}
	if db < da {
		return b
	}
	return a
}

func full(v [3]float64) [4]float64 {
	return [4]float64{v[0], v[1], v[2], math.Sqrt(max(0, 1-v[0]*v[0]-v[1]*v[1]-v[2]*v[2]))}
}

// top byte: 1 position, 2 rotation, 4 scale
// position: 08 range + u16, 20 constant, 04 floats
// rotation: 5 range + u16, 6 one axis, 7 constant, A 3x20 bit quaternion
// scale: bit 9 constant, else range + u16
func (a *Anim) Motion(b []byte, bones map[uint32]int) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("animation %s doesn't add up: %v", a.Name, r)
		}
	}()
	if len(b) < 32 || string(b[:3]) != "OMO" {
		return errors.New("not a .omo")
	}
	count, frames, size := int(be.Uint16(b[14:])), int(be.Uint16(b[16:])), int(be.Uint16(b[18:]))
	nodes, inter, keys := int(be.Uint32(b[20:])), int(be.Uint32(b[24:])), int(be.Uint32(b[28:]))
	a.Frames = max(a.Frames, frames)
	if a.Tracks == nil {
		a.Tracks = map[int]*Track{}
	}
	for i := 0; i < count; i++ {
		n := b[nodes+16*i:]
		flag, hash := be.Uint32(n), be.Uint32(n[4:])
		fixed, ko := inter+int(be.Uint32(n[8:])), int(be.Uint32(n[12:]))
		tk, rk, sk := flag>>16&0xFF, flag>>12&15, 8
		if flag>>8&2 != 0 {
			sk = 2
		}
		take := func(n int) (v [6]float64) {
			for k := 0; k < n; k++ {
				v[k] = f32(b[fixed:])
				fixed += 4
			}
			return
		}
		var tv, rv, sv [6]float64
		hasT, hasR, hasS := flag>>24&1 != 0, flag>>24&2 != 0, flag>>24&4 != 0
		if hasT {
			w, ok := map[uint32]int{0x08: 6, 0x20: 3, 0x04: 0}[tk]
			if !ok {
				return fmt.Errorf("position kind %x", tk)
			}
			tv = take(w)
		}
		if hasR {
			w, ok := map[uint32]int{5: 6, 6: 4, 7: 3, 10: 0}[rk]
			if !ok {
				return fmt.Errorf("rotation kind %x", rk)
			}
			rv = take(w)
		}
		if hasS {
			if sk == 2 {
				sv = take(3)
			} else {
				sv = take(6)
			}
		}
		var t Track
		for f := 0; f < frames; f++ {
			at := keys + size*f + ko
			u16 := func() float64 { v := be.Uint16(b[at:]); at += 2; return float64(v) }
			ranged := func(v [6]float64) (o [3]float64) {
				for k := range o {
					o[k] = v[k] + v[k+3]*u16()/65535
				}
				return
			}
			if hasT {
				v := [3]float64{tv[0], tv[1], tv[2]}
				switch tk {
				case 4:
					for k := range v {
						v[k] = f32(b[at:])
						at += 4
					}
				case 8:
					v = ranged(tv)
				}
				t.T = append(t.T, v)
			}
			if hasR {
				var q [4]float64
				switch rk {
				case 5:
					q = full(ranged(rv))
				case 7:
					q = full([3]float64{rv[0], rv[1], rv[2]})
				case 6:
					c, axis := [3]float64{rv[0], rv[1], rv[2]}, 0
					if c == [3]float64{} {
						axis = 2
					}
					for k := range c {
						if math.Abs(c[k]) > math.Abs(c[axis]) {
							axis = k
						}
					}
					c[axis] += rv[3] * u16() / 65535
					q = full(c)
				default:
					n := be.Uint64(b[at:])
					at += 8
					j, sum := 0, 0.0
					for k := range q {
						if k == int(n&3) {
							continue
						}
						v := (float64(n>>(44-20*j)&0xFFFFF)/0xFFFFF*2 - 1) / math.Sqrt2
						q[k] = v
						sum += v * v
						j++
					}
					q[n&3] = math.Sqrt(max(0, 1-sum))
				}
				e := euler(q)
				if len(t.R) > 0 {
					e = near(e, t.R[len(t.R)-1])
				}
				t.R = append(t.R, e)
			}
			if hasS {
				if sk == 2 {
					t.S = append(t.S, [3]float64{sv[0], sv[1], sv[2]})
				} else {
					t.S = append(t.S, ranged(sv))
				}
			}
		}
		if bone, ok := bones[hash]; ok {
			a.Tracks[bone] = &t
		}
	}
	return nil
}

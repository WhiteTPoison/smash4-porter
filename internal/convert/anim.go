package convert

import (
	"math"
	"regexp"

	"smash4-porter/internal/brawl"
	"smash4-porter/internal/sm4"
)

type Key = brawl.Key

type Clip struct {
	Name   string
	Frames int
	Loop   bool
	Bones  map[int]*[9][]Key
	Vis    map[string][]bool
}

// max error for scale, degrees, units
type Tol [3]float64

var Fine = Tol{0.02, 1, 0.05}

// a key on every frame of whatever moves
var Every = Tol{}

var loops = regexp.MustCompile(`^(Wait\d?|WaitItem|Walk(Slow|Middle|Fast)|Run|Fall\w*|DamageFall|SquatWait\w*|Guard|Attack100|` +
	`CatchWait|Capture(Wait)\w*|Down(Wait)\w|FuraFura|FuraSleepLoop|CliffWait|OttottoWait|SlipWait|Swim|SwimF|SwimDrown|` +
	`Win\dWait|Lose|ItemHammer\w+|ItemScrew\w*|Ladder(Wait|Up|Down)|GekikaraWait)$`)

// To == 0 means the last frame.
type Piece struct {
	Anim     string
	From, To int
}

func (p Piece) span(n int) (int, int) {
	to := p.To
	if to <= 0 || to > n {
		to = n
	}
	from := min(p.From, to-1)
	return max(0, from), to
}

func (m *Model) Clip(name string, pieces []Piece, tol Tol) (*Clip, error) {
	c := &Clip{Name: name, Loop: loops.MatchString(name), Bones: map[int]*[9][]Key{}, Vis: map[string][]bool{}}
	val := map[int]*[9][]float64{}
	for _, p := range pieces {
		a, err := m.F.Anim(p.Anim)
		if err != nil {
			return nil, err
		}
		from, to := p.span(a.Frames)
		for old, t := range a.Tracks {
			b := m.From[old]
			v := val[b]
			if v == nil {
				v = &[9][]float64{}
				val[b] = v
			}
			for g, src := range [3][][3]float64{t.S, t.R, t.T} {
				if len(src) == 0 {
					continue
				}
				unit := 1.0
				if g == 1 {
					unit = 180 / math.Pi
				}
				for k := 0; k < 3; k++ {
					ch := 3*g + k
					for len(v[ch]) < c.Frames {
						v[ch] = append(v[ch], channel(m.before[b], ch))
					}
					for f := from; f < to; f++ {
						x := src[min(f, len(src)-1)][k] * unit
						if g == 1 && len(v[ch]) > 0 && f == from {
							x += 360 * math.Round((v[ch][len(v[ch])-1]-x)/360)
						} else if g == 1 && f > from {
							x += 360 * math.Round((v[ch][len(v[ch])-1]-x)/360)
						}
						v[ch] = append(v[ch], x)
					}
				}
			}
		}
		m.vis(c, p, from, to)
		c.Frames += to - from
		for b, v := range val {
			for ch := range v {
				for len(v[ch]) > 0 && len(v[ch]) < c.Frames {
					v[ch] = append(v[ch], channel(m.before[b], ch))
				}
			}
		}
	}
	for b, v := range m.retarget(val, c.Frames) {
		k := &[9][]Key{}
		for ch := range v {
			if len(v[ch]) > 0 {
				k[ch] = thin(v[ch], tol[ch/3])
			}
		}
		c.Bones[b] = k
	}
	return c, nil
}

func (m *Model) rest(b, ch int) float64 { return channel(m.first[b], ch) }

func channel(q sm4.Bone, ch int) float64 {
	switch ch / 3 {
	case 0:
		return q.S[ch]
	case 1:
		return q.R[ch-3] * 180 / math.Pi
	}
	return q.T[ch-6]
}

func (m *Model) vis(c *Clip, p Piece, from, to int) {
	v := m.F.Vis(p.Anim)
	plain := false
	for o := range m.excluded {
		for f := from; f < to && !plain; f++ {
			plain = m.F.IsFace(o) && v.Shown(o, f)
		}
	}
	rest := m.F.Vis("Wait1")
	done := map[string]bool{}
	for o, bone := range m.pattern {
		if done[bone] {
			continue
		}
		done[bone] = true
		for f := from; f < to; f++ {
			on := v.Shown(o, f)
			if plain && m.F.IsFace(o) {
				on = rest.Shown(o, 0)
			}
			c.Vis[bone] = append(c.Vis[bone], on)
		}
	}
}

func thin(v []float64, tol float64) []Key {
	n := len(v)
	lo, hi, sum := v[0], v[0], 0.0
	for _, x := range v {
		lo, hi, sum = min(lo, x), max(hi, x), sum+x
	}
	if hi-lo <= max(tol/2, 1e-4) {
		return []Key{{F: 0, V: sum / float64(n)}}
	}
	tan := func(i int) float64 {
		a, b := max(0, i-1), min(n-1, i+1)
		return (v[b] - v[a]) / float64(b-a)
	}
	ks := []int{0, n - 1}
	if tol == 0 {
		ks = ks[:0]
		for i := range v {
			ks = append(ks, i)
		}
	}
	for j := 0; j+1 < len(ks); {
		a, b := ks[j], ks[j+1]
		worst, at := tol, -1
		for i := a + 1; i < b; i++ {
			x := hermite(Key{F: a, V: v[a], T: tan(a)}, Key{F: b, V: v[b], T: tan(b)}, float64(i))
			if d := math.Abs(x - v[i]); d > worst {
				worst, at = d, i
			}
		}
		if at < 0 {
			j++
			continue
		}
		ks = append(ks, 0)
		copy(ks[j+2:], ks[j+1:])
		ks[j+1] = at
	}
	// I4 grid: 12 bit values, slopes in 1/32
	klo, khi := v[ks[0]], v[ks[0]]
	for _, k := range ks {
		klo, khi = min(klo, v[k]), max(khi, v[k])
	}
	step := (khi - klo) / 4095
	out := make([]Key, len(ks))
	for i, k := range ks {
		x := v[k]
		if step > 1e-9 {
			x = klo + math.Round((x-klo)/step)*step
		}
		out[i] = Key{F: k, V: x, T: math.Round(tan(k)*32) / 32}
	}
	return out
}

func hermite(a, b Key, f float64) float64 {
	l := float64(b.F - a.F)
	u := (f - float64(a.F)) / l
	return (2*u*u*u-3*u*u+1)*a.V + (u*u*u-2*u*u+u)*l*a.T + (3*u*u-2*u*u*u)*b.V + (u*u*u-u*u)*l*b.T
}

func at(ks []Key, f int) float64 {
	for i := range ks {
		if ks[i].F >= f {
			if i == 0 || ks[i].F == f {
				return ks[i].V
			}
			return hermite(ks[i-1], ks[i], float64(f))
		}
	}
	return ks[len(ks)-1].V
}

func (m *Model) Pose(c *Clip, into []sm4.Bone, frame int) {
	copy(into, m.Bones)
	for b, chans := range c.Bones {
		for ch, ks := range chans {
			x := m.rest(b, ch)
			if len(ks) > 0 {
				x = at(ks, frame)
			}
			switch ch / 3 {
			case 0:
				into[b].S[ch] = x
			case 1:
				into[b].R[ch-3] = x * math.Pi / 180
			default:
				into[b].T[ch-6] = x
			}
		}
	}
	sm4.Pose(into)
}

func (m *Model) ShownAt(c *Clip, frame int) func(object string) bool {
	return func(o string) bool {
		b := m.pattern[o]
		if b == "" {
			return true
		}
		if v := c.Vis[b]; len(v) > 0 {
			return v[min(frame, len(v)-1)]
		}
		return m.Shown[b]
	}
}

func (m *Model) Resources(c *Clip) (motion, shows *brawl.Res) {
	var bones []brawl.Channels
	for b := range m.Bones {
		k := c.Bones[b]
		if k == nil {
			continue
		}
		ch := brawl.Channels{Bone: m.Bones[b].Name, Keys: *k}
		for i := range ch.Rest {
			ch.Rest[i] = m.rest(b, i)
		}
		bones = append(bones, ch)
	}
	motion = brawl.Motion(c.Name, c.Frames, c.Loop, bones)
	var list []brawl.Switch
	for _, b := range m.Bones {
		if v := c.Vis[b.Name]; len(v) > 0 {
			list = append(list, brawl.Switch{Bone: b.Name, On: v})
		}
	}
	if len(list) > 0 {
		shows = brawl.Visibility(c.Name, c.Frames, c.Loop, list)
	}
	return
}

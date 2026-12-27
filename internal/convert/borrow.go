package convert

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"smash4-porter/internal/brawl"
	"smash4-porter/internal/sm4"
)

// Swap is an animation of a Brawl character that goes in place of a converted one.
type Swap struct {
	Folder string `json:"folder"`
	Name   string `json:"animation"`
}

type Swaps map[string]Swap

var opened struct {
	sync.Mutex
	list map[string]*Base
}

// OpenOnce is OpenBase for folders that are used again and again.
func OpenOnce(dir string) (*Base, error) {
	opened.Lock()
	defer opened.Unlock()
	key := Disc + "|" + dir
	if b := opened.list[key]; b != nil {
		return b, nil
	}
	b, err := OpenBase(dir)
	if err != nil {
		return nil, err
	}
	if opened.list == nil || len(opened.list) > 8 {
		opened.list = map[string]*Base{}
	}
	opened.list[key] = b
	return b, nil
}

// useSwaps marks the animations that come from Brawl. Animations that were the same as one of
// those need a copy of their own.
func useSwaps(slots []Slot, with Swaps) {
	for i := range slots {
		s := &slots[i]
		q, ok := with[s.Name]
		if !ok {
			continue
		}
		s.Swap, s.Same, s.Guess = &q, "", false
		first := ""
		for k := range slots {
			if slots[k].Same != s.Name {
				continue
			}
			slots[k].Same = first
			if first == "" {
				first = slots[k].Name
			}
		}
	}
}

// Swapped makes the clip for an animation that comes from a Brawl character.
func (m *Model) Swapped(name string, q Swap, tol Tol) (*Clip, error) {
	b, err := OpenOnce(q.Folder)
	if err != nil {
		return nil, err
	}
	return m.Borrow(b, q.Name, name, tol)
}

func bonesOf(b *Base) []sm4.Bone {
	var out []sm4.Bone
	for _, q := range b.Bones {
		o := sm4.Bone{Name: q.Name, Parent: q.Parent, T: q.T, S: q.S}
		for k := range q.R {
			o.R[k] = q.R[k] * math.Pi / 180
		}
		out = append(out, o)
	}
	sm4.Pose(out)
	return out
}

func find(bones []sm4.Bone, name string) int {
	for i, b := range bones {
		if strings.EqualFold(b.Name, name) {
			return i
		}
	}
	return -1
}

// turns has the rotation of each bone in the world, without any scale.
func turns(bones []sm4.Bone) []sm4.Mat {
	out := make([]sm4.Mat, len(bones))
	for i, b := range bones {
		out[i] = sm4.TRS([3]float64{}, b.R, [3]float64{1, 1, 1})
		if b.Parent >= 0 {
			out[i] = out[b.Parent].Mul(out[i])
		}
	}
	return out
}

func spotOf(b sm4.Bone) [3]float64 { return [3]float64{b.World[0][3], b.World[1][3], b.World[2][3]} }

func sub(a, b [3]float64) [3]float64  { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func plus(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func times(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func size3(a [3]float64) float64  { return math.Sqrt(dot(a, a)) }

// strand is a cape, a skirt panel or a strand of hair: a row of bones that hangs from the body.
type strand struct {
	from  int
	bones []int
}

func strands(bones []sm4.Bone) (out []strand) {
	next := map[int][]int{}
	body := func(i int) bool { return standard.MatchString(bones[i].Name) }
	for i, b := range bones {
		if b.Parent >= 0 {
			next[b.Parent] = append(next[b.Parent], i)
		}
	}
	for i, b := range bones {
		if b.Parent < 0 || body(i) || !body(b.Parent) {
			continue
		}
		s := strand{b.Parent, []int{i}}
		for at := i; len(next[at]) == 1 && !body(next[at][0]); {
			at = next[at][0]
			s.bones = append(s.bones, at)
		}
		if len(s.bones) > 1 {
			out = append(out, s)
		}
	}
	return
}

// pair finds the bone of a Brawl character that each bone follows, or -1. Capes and hair
// have other names in every game, so those go by where they hang.
func pair(mine, theirs []sm4.Bone, ratio float64) []int {
	to := make([]int, len(mine))
	taken := map[int]bool{}
	for i, b := range mine {
		to[i] = -1
		if i > 0 {
			to[i] = find(theirs, b.Name)
			taken[to[i]] = true
		}
	}
	other := strands(theirs)
	for _, s := range strands(mine) {
		if to[s.bones[0]] >= 0 || to[s.from] < 0 {
			continue
		}
		best, least := -1, 3.0
		end := func(b []sm4.Bone, s strand, last bool) [3]float64 {
			i := s.bones[0]
			if last {
				i = s.bones[len(s.bones)-1]
			}
			return sub(spotOf(b[i]), spotOf(b[s.from]))
		}
		for k, o := range other {
			if o.from != to[s.from] || taken[o.bones[0]] {
				continue
			}
			root := size3(sub(end(mine, s, false), times(end(theirs, o, false), ratio)))
			tip := size3(sub(end(mine, s, true), times(end(theirs, o, true), ratio)))
			if d := root + tip/3; root < 2 && d < least {
				best, least = k, d
			}
		}
		if best < 0 {
			continue
		}
		o := other[best]
		taken[o.bones[0]] = true
		for i, b := range s.bones {
			to[b] = o.bones[i*(len(o.bones)-1)/(len(s.bones)-1)]
		}
	}
	return to
}

// leg is a hip, knee and ankle.
type leg [3]int

func legs(b []sm4.Bone) (out [2]leg, ok bool) {
	for i, side := range []string{"L", "R"} {
		for k, n := range []string{"LegJ", "KneeJ", "FootJ"} {
			if out[i][k] = find(b, side+n); out[i][k] < 0 {
				return out, false
			}
		}
	}
	return out, true
}

// between is the shortest turn from one direction to another.
func between(a, b [3]float64) sm4.Mat {
	a, b = times(a, 1/max(1e-9, size3(a))), times(b, 1/max(1e-9, size3(b)))
	v := [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	c := dot(a, b)
	if c < -0.9999 {
		return sm4.Identity
	}
	x := sm4.Mat{{0, -v[2], v[1], 0}, {v[2], 0, -v[0], 0}, {-v[1], v[0], 0, 0}, {}}
	x2 := x.Mul(x)
	m := sm4.Identity
	for i := range 3 {
		for j := range 3 {
			m[i][j] += x[i][j] + x2[i][j]/(1+c)
		}
	}
	return m
}

// Borrow fits an animation of a Brawl character to this model. The joints turn as they do
// on the original. The movement is scaled by the length of the legs, and the feet are put
// where they were on the ground.
func (m *Model) Borrow(from *Base, anim, name string, tol Tol) (*Clip, error) {
	res := from.clip(anim)
	if res == nil {
		return nil, fmt.Errorf("%s has no animation called %s.", from.Name, anim)
	}
	tracks, err := res.Tracks()
	if err != nil {
		return nil, err
	}
	theirs := bonesOf(from)
	mine := append([]sm4.Bone{}, m.first...)
	sm4.Pose(mine)
	hip, hip2 := find(mine, "HipN"), find(theirs, "HipN")
	if hip < 0 || hip2 < 0 {
		return nil, fmt.Errorf("%s has no hip bone to go by.", from.Name)
	}
	low, low2 := 0.0, 0.0
	leg1, ok1 := legs(mine)
	leg2, ok2 := legs(theirs)
	walks := ok1 && ok2
	if walks {
		low = (mine[leg1[0][2]].World[1][3] + mine[leg1[1][2]].World[1][3]) / 2
		low2 = (theirs[leg2[0][2]].World[1][3] + theirs[leg2[1][2]].World[1][3]) / 2
	}
	ratio := (mine[hip].World[1][3] - low) / (theirs[hip2].World[1][3] - low2)
	if !(ratio > 0.1 && ratio < 10) {
		ratio = 1
	}
	to := pair(mine, theirs, ratio)
	rest, rest2 := turns(mine), turns(theirs)
	root, root2 := find(mine, "TransN"), find(theirs, "TransN")

	c := &Clip{Name: name, Frames: max(1, res.Frames()), Loop: res.Loops(), Bones: map[int]*[9][]Key{}, Vis: map[string][]bool{}}
	val := make([]*[9][]float64, len(mine))
	last := make([][3]float64, len(mine))
	for i := range mine {
		if to[i] >= 0 {
			val[i] = &[9][]float64{}
			for k := range 3 {
				last[i][k] = mine[i].R[k] * 180 / math.Pi
			}
		}
	}
	now, now2 := make([]sm4.Bone, len(mine)), make([]sm4.Bone, len(theirs))
	turn := make([]sm4.Mat, len(mine))
	for f := range c.Frames {
		copy(now2, theirs)
		for i := range now2 {
			t := tracks[now2[i].Name]
			if t == nil {
				continue
			}
			for ch, v := range t {
				if len(v) == 0 {
					continue
				}
				x := v[min(f, len(v)-1)]
				switch ch / 3 {
				case 0:
					now2[i].S[ch] = x
				case 1:
					now2[i].R[ch-3] = x * math.Pi / 180
				default:
					now2[i].T[ch-6] = x
				}
			}
		}
		sm4.Pose(now2)
		turn2 := turns(now2)
		copy(now, mine)
		set := func(i int, w sm4.Mat) {
			turn[i] = w
			if p := now[i].Parent; p >= 0 {
				w = flip(turn[p]).Mul(w)
			}
			_, now[i].R, _ = sm4.Split(w)
		}
		for i := range now {
			p, j := now[i].Parent, to[i]
			if j < 0 {
				turn[i] = sm4.TRS([3]float64{}, now[i].R, [3]float64{1, 1, 1})
				if p >= 0 {
					turn[i] = turn[p].Mul(turn[i])
				}
				continue
			}
			set(i, turn2[j].Mul(flip(rest2[j])).Mul(rest[i]))
			d := sub(now2[j].T, theirs[j].T)
			if q := theirs[j].Parent; q >= 0 {
				d = rest2[q].Dir(d)
			}
			if p >= 0 {
				d = flip(rest[p]).Dir(d)
			}
			now[i].T = plus(now[i].T, times(d, ratio))
			grown := [3]float64{}
			for k := range grown {
				grown[k] = now2[j].S[k] / theirs[j].S[k]
			}
			if grown != [3]float64{1, 1, 1} {
				grown = swap(flip(rest2[j]).Mul(rest[i]), grown)
				for k := range grown {
					now[i].S[k] *= grown[k]
				}
			}
		}
		sm4.Pose(now)
		var ground, ground2 [3]float64
		if root >= 0 && root2 >= 0 {
			ground, ground2 = spotOf(now[root]), spotOf(now2[root2])
		}
		place := func(v [3]float64) [3]float64 {
			v = times(sub(v, plus(ground2, [3]float64{1: low2})), ratio)
			return plus(v, plus(ground, [3]float64{1: low}))
		}
		if p := now[hip].Parent; p >= 0 {
			now[hip].T = now[p].World.Inverse().Point(place(spotOf(now2[hip2])))
			sm4.Pose(now)
		}
		if walks {
			for i, l := range leg1 {
				step(now, turn, rest, l, place(spotOf(now2[leg2[i][2]])), set)
			}
		}
		for i, v := range val {
			if v == nil {
				continue
			}
			r := now[i].R
			for k := range r {
				r[k] *= 180 / math.Pi
			}
			r = near(r, last[i])
			last[i] = r
			for g, q := range [3][3]float64{now[i].S, r, now[i].T} {
				for k := range q {
					v[3*g+k] = append(v[3*g+k], q[k])
				}
			}
		}
	}
	for i, v := range val {
		if v == nil {
			continue
		}
		k := &[9][]Key{}
		for ch := range v {
			k[ch] = thin(v[ch], tol[ch/3])
		}
		c.Bones[i] = k
	}
	shown := m.F.Vis("Wait1")
	for o, bone := range m.pattern {
		if c.Vis[bone] == nil {
			for range c.Frames {
				c.Vis[bone] = append(c.Vis[bone], shown.Shown(o, 0))
			}
		}
	}
	return c, nil
}

// step bends a leg so that the ankle is at a point. The foot keeps its direction.
func step(now []sm4.Bone, turn, rest []sm4.Mat, l leg, to [3]float64, set func(int, sm4.Mat)) {
	h, k, a := spotOf(now[l[0]]), spotOf(now[l[1]]), spotOf(now[l[2]])
	upper, lower := size3(sub(k, h)), size3(sub(a, k))
	way := sub(to, h)
	d := size3(way)
	if d < 1e-6 || upper < 1e-6 || lower < 1e-6 {
		return
	}
	way = times(way, 1/d)
	d = min(max(d, math.Abs(upper-lower)+1e-3), (upper+lower)*0.9999)
	across := func(v [3]float64) [3]float64 { return sub(v, times(way, dot(v, way))) }
	// a straight leg bends forward
	front := turn[l[0]].Mul(flip(rest[l[0]])).Dir([3]float64{0, 0, 1})
	bend := plus(across(sub(k, h)), times(across(front), 0.05*upper))
	n := size3(bend)
	if n < 1e-6 {
		return
	}
	along := (upper*upper - lower*lower + d*d) / (2 * d)
	out := math.Sqrt(max(0, upper*upper-along*along))
	knee := plus(h, plus(times(way, along), times(bend, out/n)))
	ankle := plus(h, times(way, d))
	foot := turn[l[2]]
	thigh, shin := between(sub(k, h), sub(knee, h)).Mul(turn[l[0]]), between(sub(a, k), sub(ankle, knee)).Mul(turn[l[1]])
	set(l[0], thigh)
	set(l[1], shin)
	set(l[2], foot)
}

// clip is one of the character's own animations.
func (b *Base) clip(name string) *brawl.Res {
	for _, r := range b.clips {
		if r.Name == name {
			return r
		}
	}
	return nil
}

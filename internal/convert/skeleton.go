package convert

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"smash4-porter/internal/sm4"
)

// In Brawl these bones have no rotation in the rest pose. On the right side the arm and
// leg are half a turn around X. Smash 4 points each of them along its limb instead.
var standard = regexp.MustCompile(`^(HipN|WaistN|BustN|NeckN|HeadN|[LR](ShoulderN|ShoulderJ|ArmJ|HandN|LegJ|KneeJ|FootJ|ToeN|ThumbN[abc]|[1-4](st|nd|rd|th)N[abc]))$`)

var fingers = strings.NewReplacer("Thumb1N", "ThumbNa", "Thumb2N", "ThumbNb", "Thumb3N", "ThumbNc",
	"Index1N", "1stNa", "Index2N", "1stNb", "Index3N", "1stNc", "Middle1N", "2ndNa", "Middle2N", "2ndNb", "Middle3N", "2ndNc",
	"Ring1N", "3rdNa", "Ring2N", "3rdNb", "Ring3N", "3rdNc", "Pinky1N", "4thNa", "Pinky2N", "4thNb", "Pinky3N", "4thNc")

var (
	finger  = regexp.MustCompile(`^[LR](Thumb|Index|Middle|Ring|Pinky)[123]N$`)
	knuckle = regexp.MustCompile(`^[LR](ThumbN|[1-4](st|nd|rd|th)N)a$`)
	helper  = regexp.MustCompile(`^(SWG|HLP)_|(_BILLBOARD)?__\w*$`)
)

// boneName is what Brawl calls a bone, or would.
func boneName(s string) string {
	switch {
	case s == "RotN":
		return "XRotN"
	case finger.MatchString(s):
		return fingers.Replace(s)
	}
	n := clean(helper.ReplaceAllString(s, ""))
	if n == "" {
		return s
	}
	if n != s && n[len(n)-1] >= '0' && n[len(n)-1] <= '9' {
		n += "N"
	}
	return n
}

func (m *Model) skeleton() {
	f := m.F
	one := [3]float64{1, 1, 1}
	used := map[string]bool{}
	add := func(name string, parent int) int {
		n := name
		for i := 2; used[n]; i++ {
			n = fmt.Sprintf("%s_%d", name, i)
		}
		used[n] = true
		m.Bones = append(m.Bones, sm4.Bone{Name: n, Parent: parent, S: one})
		return len(m.Bones) - 1
	}
	top := add("TopN", -1)
	kids := map[int][]int{}
	for i, b := range f.Bones {
		kids[b.Parent] = append(kids[b.Parent], i)
	}
	var walk func(i, parent int)
	walk = func(i, parent int) {
		n := boneName(f.Bones[i].Name)
		if m.held[i] {
			parent = add(n+"_Base", parent)
		}
		at := add(n, parent)
		m.From[i] = at
		if n == "XRotN" {
			at = add("YRotN", at)
		}
		for _, k := range kids[i] {
			walk(k, at)
		}
	}
	for _, k := range kids[-1] {
		walk(k, top)
	}
	// keep these last so bone ids match across costumes
	var vis []string
	for n := range m.Shown {
		vis = append(vis, n)
	}
	sort.Strings(vis)
	for _, n := range vis {
		add(n, top)
	}
	m.chains()
	m.before = m.posed(f.First)
	m.turn = make([]sm4.Mat, len(m.Bones))
	stretched := map[int]bool{}
	for i := range m.uneven {
		stretched[m.From[i]] = true
	}
	for i, b := range m.before {
		m.turn[i] = sm4.Identity
		if standard.MatchString(b.Name) {
			m.turn[i] = facing(b)
			if stretched[i] {
				m.turn[i] = square(m.turn[i])
			}
		}
	}
	m.first = m.place(f.First)
	m.Bones = m.place(f.Bones)
}

// chains hangs fingers from the hand. m.chain has the bones that were in between.
func (m *Model) chains() {
	m.chain = make([][]int, len(m.Bones))
	m.old = make([]int, len(m.Bones))
	for i, b := range m.Bones {
		m.old[i], m.chain[i] = b.Parent, []int{i}
	}
	for i := range m.Bones {
		b := &m.Bones[i]
		if !knuckle.MatchString(b.Name) {
			continue
		}
		hand := b.Parent
		var path []int
		for hand >= 0 && m.Bones[hand].Name != b.Name[:1]+"HandN" {
			path = append([]int{hand}, path...)
			hand = m.old[hand]
		}
		if hand >= 0 {
			b.Parent, m.chain[i] = hand, append(path, i)
		}
	}
}

// facing is the turn from the way a bone points in Smash 4 to the way it does in Brawl.
func facing(b sm4.Bone) sm4.Mat {
	to := sm4.Identity
	if b.Name[0] == 'R' {
		to[1][1], to[2][2] = -1, -1
	}
	_, r, _ := sm4.Split(b.World)
	return sm4.TRS([3]float64{}, r, [3]float64{1, 1, 1}).Inverse().Mul(to)
}

// square is the closest rotation in quarter turns. A stretch along one axis stays along
// one axis with it.
func square(a sm4.Mat) sm4.Mat {
	best, most := sm4.Identity, -4.0
	for _, p := range [6][3]int{{0, 1, 2}, {1, 2, 0}, {2, 0, 1}, {0, 2, 1}, {2, 1, 0}, {1, 0, 2}} {
		for sign := range 8 {
			q := sm4.Mat{3: {3: 1}}
			sum := 0.0
			for k, row := range p {
				q[row][k] = 1 - 2*float64(sign>>k&1)
				sum += q[row][k] * a[row][k]
			}
			t := [3]float64{q[1][0]*q[2][1] - q[2][0]*q[1][1], q[2][0]*q[0][1] - q[0][0]*q[2][1], q[0][0]*q[1][1] - q[1][0]*q[0][1]}
			if sum > most && t == [3]float64{q[0][2], q[1][2], q[2][2]} {
				best, most = q, sum
			}
		}
	}
	return best
}

// posed puts a costume's bones where they are at rest, as in Smash 4. Where costumes
// differ in a bone that no animation moves, the bone's parent has the position.
func (m *Model) posed(from []sm4.Bone) []sm4.Bone {
	out := append([]sm4.Bone{}, m.Bones...)
	for i := range out {
		out[i].Parent = m.old[i]
	}
	for i, b := range from {
		o := &out[m.From[i]]
		o.T, o.R, o.S = b.T, b.R, b.S
		if m.held[i] {
			out[o.Parent].T, o.T = b.T, [3]float64{}
		}
	}
	sm4.Pose(out)
	return out
}

// place is the rest pose for Brawl.
func (m *Model) place(from []sm4.Bone) []sm4.Bone {
	old := m.posed(from)
	out := append([]sm4.Bone{}, old...)
	for i := range out {
		out[i].Parent = m.Bones[i].Parent
		if m.turned(i) {
			out[i].T, out[i].R, out[i].S = m.local(i, func(b int) (t, r, s [3]float64) { return old[b].T, old[b].R, old[b].S })
		}
	}
	sm4.Pose(out)
	return out
}

// turned reports whether a bone's own values differ from those in Smash 4.
func (m *Model) turned(i int) bool {
	p := m.Bones[i].Parent
	return len(m.chain[i]) > 1 || m.turn[i] != sm4.Identity || p >= 0 && m.turn[p] != sm4.Identity
}

// local turns the values of a bone in Smash 4 into the ones for Brawl.
func (m *Model) local(i int, get func(b int) (t, r, s [3]float64)) (t, r, s [3]float64) {
	one := [3]float64{1, 1, 1}
	at := sm4.Identity
	turned := sm4.Identity // without the scale
	for _, b := range m.chain[i] {
		t, r, s = get(b)
		turned = turned.Mul(sm4.TRS([3]float64{}, r, one))
		at = at.Mul(sm4.TRS(t, r, s))
	}
	up := sm4.Identity
	if p := m.Bones[i].Parent; p >= 0 {
		up = flip(m.turn[p])
	}
	t = up.Point([3]float64{at[0][3], at[1][3], at[2][3]})
	_, r, _ = sm4.Split(up.Mul(turned).Mul(m.turn[i]))
	switch {
	case len(m.chain[i]) > 1:
		at = at.Mul(m.turn[i])
		for k := range s {
			s[k] = math.Sqrt(at[0][k]*at[0][k] + at[1][k]*at[1][k] + at[2][k]*at[2][k])
		}
	case s != one:
		s = swap(m.turn[i], s)
	}
	return
}

// flip is the inverse of a rotation.
func flip(a sm4.Mat) (b sm4.Mat) {
	for i := range a {
		for j := range a {
			b[i][j] = a[j][i]
		}
	}
	return
}

// swap gives the scale along the turned axes.
func swap(turn sm4.Mat, s [3]float64) (out [3]float64) {
	for k := range out {
		for j := range s {
			out[k] += turn[j][k] * turn[j][k] * s[j]
		}
	}
	return
}

// spot moves an offset on a Smash 4 bone to the same bone in Brawl.
func (m *Model) spot(bone int, at [3]float64) [3]float64 {
	if m.turn[bone] == sm4.Identity {
		return at
	}
	return flip(m.turn[bone]).Dir(at)
}

// near picks the way to write a rotation, in degrees, that is closest to another.
func near(r, to [3]float64) [3]float64 {
	best, least := r, math.Inf(1)
	for _, q := range [2][3]float64{r, {r[0] + 180, 180 - r[1], r[2] + 180}} {
		d := 0.0
		for k := range q {
			q[k] += 360 * math.Round((to[k]-q[k])/360)
			d += math.Abs(q[k] - to[k])
		}
		if d < least {
			best, least = q, d
		}
	}
	return best
}

// retarget turns the values of each frame. val has scale, rotation and position of the
// bones as they are in Smash 4.
func (m *Model) retarget(val map[int]*[9][]float64, frames int) map[int]*[9][]float64 {
	out := map[int]*[9][]float64{}
	for i := range m.Bones {
		if !m.turned(i) {
			if val[i] != nil {
				out[i] = val[i]
			}
			continue
		}
		var moves [3]bool
		for _, b := range m.chain[i] {
			for ch := range 9 {
				if val[b] != nil && len(val[b][ch]) > 0 {
					moves[ch/3] = true
				}
			}
		}
		if len(m.chain[i]) > 1 && moves[1] {
			moves[2] = true
		}
		if moves == [3]bool{} {
			continue
		}
		v := &[9][]float64{}
		var last [3]float64
		for f := range frames {
			t, r, s := m.local(i, func(b int) (t, r, s [3]float64) {
				q := m.before[b]
				t, r, s = q.T, q.R, q.S
				if w := val[b]; w != nil {
					for k := range 3 {
						if len(w[k]) > 0 {
							s[k] = w[k][f]
						}
						if len(w[3+k]) > 0 {
							r[k] = w[3+k][f] * math.Pi / 180
						}
						if len(w[6+k]) > 0 {
							t[k] = w[6+k][f]
						}
					}
				}
				return
			})
			for k := range r {
				r[k] *= 180 / math.Pi
			}
			r = near(r, last)
			last = r
			for g, q := range [3][3]float64{s, r, t} {
				for k := range q {
					if moves[g] {
						v[3*g+k] = append(v[3*g+k], q[k])
					}
				}
			}
		}
		out[i] = v
	}
	return out
}

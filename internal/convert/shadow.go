package convert

import (
	"math"
	"sort"

	"smash4-porter/internal/brawl"
	"smash4-porter/internal/sm4"
)

const shadowTris = 500

// Shadow builds FitXxxShd. Its bones are flat under TopN, the game copies each
// matrix from the fighter bone with the same name.
func (m *Model) Shadow(name string) ([]byte, error) {
	low, high := [3]float64{1e9, 1e9, 1e9}, [3]float64{-1e9, -1e9, -1e9}
	var body []*Mesh
	for i := range m.Meshes {
		q := &m.Meshes[i]
		if q.Blend || q.Vis != "" && !m.Shown[q.Vis] || m.F.IsFace(q.Object) {
			continue
		}
		body = append(body, q)
		for _, v := range q.Verts {
			for k, x := range v.P {
				low[k], high[k] = min(low[k], x), max(high[k], x)
			}
		}
	}
	size := max(high[0]-low[0], high[1]-low[1], high[2]-low[2])
	var o brawl.Object
	for cells := 40.0; ; cells *= 0.85 {
		o = decimate(body, low, size/cells)
		if len(o.Tris) <= shadowTris || cells < 4 {
			break
		}
	}
	if len(o.Tris) == 0 {
		return nil, nil
	}
	used := map[int]bool{}
	for _, v := range o.Verts {
		used[v.Weights[0].Bone] = true
	}
	var list []int
	for b := range used {
		if b != 0 {
			list = append(list, b)
		}
	}
	sort.Slice(list, func(i, j int) bool { return m.Bones[list[i]].Name < m.Bones[list[j]].Name })
	bones, to := []sm4.Bone{m.Bones[0]}, map[int]int{0: 0}
	for _, b := range list {
		to[b] = len(bones)
		q := m.Bones[b]
		q.Parent = 0
		q.T, q.R, q.S = sm4.Split(q.World)
		bones = append(bones, q)
	}
	sm4.Pose(bones)
	for i := range o.Verts {
		w := &o.Verts[i].Weights[0]
		w.Bone = to[w.Bone]
	}
	r, err := brawl.Model(name, bones, []brawl.Object{o}, nil)
	if err != nil {
		return nil, err
	}
	return brawl.WriteRes([]*brawl.Res{r}), nil
}

func decimate(body []*Mesh, low [3]float64, cell float64) brawl.Object {
	type sum struct {
		p, n [3]float64
		c    float64
		by   map[int]float64
	}
	at := map[[3]int]int{}
	var sums []*sum
	o := brawl.Object{Name: "Shadow"}
	seen := map[[3]int]bool{}
	for _, q := range body {
		ids := make([]int, len(q.Verts))
		for i, v := range q.Verts {
			var k [3]int
			for a := range k {
				k[a] = int(math.Floor((v.P[a] - low[a]) / cell))
			}
			n, ok := at[k]
			if !ok {
				n = len(sums)
				at[k] = n
				sums = append(sums, &sum{by: map[int]float64{}})
			}
			s := sums[n]
			for a := range k {
				s.p[a] += v.P[a]
				s.n[a] += v.N[a]
			}
			s.c++
			for _, w := range v.Weights {
				s.by[w.Bone] += w.W
			}
			ids[i] = n
		}
		for _, t := range q.Tris {
			a, b, c := ids[t[0]], ids[t[1]], ids[t[2]]
			if a == b || b == c || a == c {
				continue
			}
			for a > b || a > c {
				a, b, c = b, c, a
			}
			if k := [3]int{a, b, c}; !seen[k] {
				seen[k] = true
				o.Tris = append(o.Tris, k)
			}
		}
	}
	for _, s := range sums {
		v := sm4.Vertex{N: s.n}
		for a := range v.P {
			v.P[a] = s.p[a] / s.c
		}
		best, top := 0, -1.0
		for b, w := range s.by {
			if w > top || w == top && b < best {
				best, top = b, w
			}
		}
		v.Weights = []sm4.Weight{{Bone: best, W: 1}}
		o.Verts = append(o.Verts, v)
	}
	return o
}

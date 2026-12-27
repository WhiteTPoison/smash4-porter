package brawl

import (
	"fmt"
	"math"
	"sort"

	"smash4-porter/internal/sm4"
)

type Object struct {
	Name     string
	Bone     string
	Verts    []sm4.Vertex
	Tris     [][3]int
	Texture  string
	Wrap     [2]uint8 // 1 repeat, 2 mirror, 3 clamp
	Blend    bool
	Cutout   bool
	TwoSided bool
}

type influence struct {
	bones   []int
	weights []float64
}

// Every bone and every mix of bones takes a matrix, and the game has little memory
// for them. The original characters go up to 511, but with smaller models.
const mostMatrices = 480

const weightSteps = 32

func (w influence) key() string { return fmt.Sprint(w.bones, w.weights) }

func influenceOf(list []sm4.Weight) influence {
	by := map[int]float64{}
	for _, q := range list {
		by[q.Bone] += q.W
	}
	sum := 0.0
	for _, w := range by {
		sum += w
	}
	type part struct {
		bone, n int
		left    float64
	}
	var ps []part
	total := 0
	for b, w := range by {
		x := w / sum * weightSteps
		n := int(x)
		ps = append(ps, part{b, n, x - float64(n)})
		total += n
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].left != ps[j].left {
			return ps[i].left > ps[j].left
		}
		return ps[i].bone < ps[j].bone
	})
	for i := 0; total < weightSteps && len(ps) > 0; i++ {
		ps[i%len(ps)].n++
		total++
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].bone < ps[j].bone })
	var w influence
	for _, p := range ps {
		if p.n > 0 {
			w.bones = append(w.bones, p.bone)
			w.weights = append(w.weights, float64(p.n)/weightSteps)
		}
	}
	return w
}

// apart is how much weight has to move to turn one mix into the other.
func apart(a, b influence) float64 {
	same := 0.0
	for i, j := 0, 0; i < len(a.bones) && j < len(b.bones); {
		switch {
		case a.bones[i] < b.bones[j]:
			i++
		case a.bones[i] > b.bones[j]:
			j++
		default:
			same += min(a.weights[i], b.weights[j])
			i++
			j++
		}
	}
	return 1 - same
}

// merge brings the number of mixes under the limit. The common ones stay, and the
// others turn into the nearest of those.
func merge(hang [][]influence, limit int) {
	uses, all := map[string]int{}, map[string]influence{}
	single := map[string]influence{}
	for _, list := range hang {
		for _, w := range list {
			k := w.key()
			uses[k]++
			all[k] = w
			if len(w.bones) == 1 {
				single[k] = w
			}
		}
	}
	if len(all)-len(single) <= limit {
		return
	}
	var keys, kept []string
	for k := range all {
		if single[k].bones == nil {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if uses[keys[i]] != uses[keys[j]] {
			return uses[keys[i]] > uses[keys[j]]
		}
		return keys[i] < keys[j]
	})
	var alone []string
	for k := range single {
		alone = append(alone, k)
	}
	sort.Strings(alone)
	pick := func(reach float64) []string {
		list := append([]string{}, alone...)
	next:
		for _, k := range keys {
			for _, o := range list {
				if apart(all[k], all[o]) <= reach {
					continue next
				}
			}
			list = append(list, k)
		}
		return list
	}
	low, high := 0.0, 1.0
	for range 8 {
		mid := (low + high) / 2
		if list := pick(mid); len(list)-len(alone) <= limit {
			high, kept = mid, list
		} else {
			low = mid
		}
	}
	if kept == nil {
		kept = alone
	}
	if len(kept) == 0 {
		return
	}
	to := map[string]influence{}
	off := map[string]float64{}
	near := func(from []string) {
		for _, k := range keys {
			for _, o := range from {
				d := apart(all[k], all[o])
				if old, ok := off[k]; !ok || d < old {
					off[k], to[k] = d, all[o]
				}
			}
		}
	}
	near(kept)
	// room that is left goes to the ones that are off the most
	sort.SliceStable(keys, func(i, j int) bool {
		return off[keys[i]]*float64(uses[keys[i]]) > off[keys[j]]*float64(uses[keys[j]])
	})
	near(append([]string{}, keys[:min(len(keys), max(0, limit-len(kept)+len(alone)))]...))
	for _, list := range hang {
		for i, w := range list {
			if len(w.bones) > 1 {
				list[i] = to[w.key()]
			}
		}
	}
}

type table struct {
	at   map[[3]int]int
	list [][3]int
}

func (t *table) put(v [3]int) int {
	if t.at == nil {
		t.at = map[[3]int]int{}
	}
	n, ok := t.at[v]
	if !ok {
		n = len(t.list)
		t.at[v] = n
		t.list = append(t.list, v)
	}
	return n
}

type corner struct{ node, pos, nrm, uv int }

type ready struct {
	pos, nrm, uv       table
	posShift, uvShift  int
	min, max           [3]float64
	uvMin, uvMax       [2]float64
	corners            [][3]corner
	draw               []byte
	nodes              []int
	points, faces, mat int
}

func shift(top float64) int {
	s := 0
	for s < 14 && top*float64(int(2)<<s) < 32767 {
		s++
	}
	return s
}

func Model(name string, bones []sm4.Bone, objects []Object, hidden map[string]bool) (*Res, error) {
	// node order: weighted bones, mixes, other bones
	hang := make([][]influence, len(objects))
	for i, o := range objects {
		for _, v := range o.Verts {
			w := influenceOf(v.Weights)
			if len(w.bones) == 0 {
				return nil, fmt.Errorf("%s has a loose vertex", o.Name)
			}
			hang[i] = append(hang[i], w)
		}
	}
	merge(hang, mostMatrices-len(bones))
	single, mixes, mixAt := map[int]bool{}, []influence{}, map[string]int{}
	for _, list := range hang {
		for _, w := range list {
			if len(w.bones) == 1 {
				single[w.bones[0]] = true
			} else if _, ok := mixAt[w.key()]; !ok {
				mixAt[w.key()] = len(mixes)
				mixes = append(mixes, w)
			}
		}
	}
	node := make([]int, len(bones))
	var nodes []int
	for i := range bones {
		if single[i] {
			node[i] = len(nodes)
			nodes = append(nodes, i)
		}
	}
	firstMix := len(nodes)
	for range mixes {
		nodes = append(nodes, -1)
	}
	for i := range bones {
		if !single[i] {
			node[i] = len(nodes)
			nodes = append(nodes, i)
		}
	}
	if len(nodes) > 0x7FFF {
		return nil, fmt.Errorf("too many weight mixes: %d", len(nodes))
	}
	inv := make([]sm4.Mat, len(bones))
	index := map[string]int{}
	for i, b := range bones {
		inv[i] = b.World.Inverse()
		index[b.Name] = i
	}

	type material struct {
		name, texture           string
		wrap                    [2]uint8
		blend, cutout, twoSided bool
	}
	var mats []material
	matAt := map[material]int{}
	rs := make([]*ready, len(objects))
	points, faces := 0, 0
	low, high := [3]float64{1e9, 1e9, 1e9}, [3]float64{-1e9, -1e9, -1e9}
	for i, o := range objects {
		k := material{"", o.Texture, o.Wrap, o.Blend, o.Cutout, o.TwoSided}
		m, ok := matAt[k]
		if !ok {
			m = len(mats)
			matAt[k] = m
			k.name = o.Name
			mats = append(mats, k)
		}
		r := &ready{mat: m, faces: len(o.Tris)}
		rs[i] = r
		// single bind vertices are in bone space
		type spot struct {
			p, n [3]float64
			node int
		}
		spots := make([]spot, len(o.Verts))
		r.min, r.max = [3]float64{1e9, 1e9, 1e9}, [3]float64{-1e9, -1e9, -1e9}
		r.uvMin, r.uvMax = [2]float64{1e9, 1e9}, [2]float64{-1e9, -1e9}
		top, uvTop := 0.0, 0.0
		uvs := normalizeUVs(o)
		for j, v := range o.Verts {
			s := spot{v.P, v.N, 0}
			for a := range v.P {
				low[a], high[a] = min(low[a], v.P[a]), max(high[a], v.P[a])
			}
			if w := hang[i][j]; len(w.bones) == 1 {
				s.node = node[w.bones[0]]
				s.p, s.n = inv[w.bones[0]].Point(v.P), inv[w.bones[0]].Dir(v.N)
			} else {
				s.node = firstMix + mixAt[w.key()]
			}
			l := math.Sqrt(s.n[0]*s.n[0] + s.n[1]*s.n[1] + s.n[2]*s.n[2])
			if l == 0 {
				s.n, l = [3]float64{0, 1, 0}, 1
			}
			for a := range s.p {
				s.n[a] /= l
				r.min[a], r.max[a] = min(r.min[a], s.p[a]), max(r.max[a], s.p[a])
				top = max(top, math.Abs(s.p[a]))
			}
			for a, t := range uvs[j] {
				r.uvMin[a], r.uvMax[a] = min(r.uvMin[a], t), max(r.uvMax[a], t)
				uvTop = max(uvTop, math.Abs(t))
			}
			spots[j] = s
		}
		r.posShift, r.uvShift = shift(top), shift(uvTop)
		cs := make([]corner, len(o.Verts))
		for j, s := range spots {
			var p, n, t [3]int
			for a := range p {
				p[a] = int(math.Round(s.p[a] * float64(int(1)<<r.posShift)))
				n[a] = int(math.Round(s.n[a] * 16383))
			}
			for a, q := range uvs[j] {
				t[a] = int(math.Round(q * float64(int(1)<<r.uvShift)))
			}
			cs[j] = corner{s.node, r.pos.put(p), r.nrm.put(n), r.uv.put(t)}
		}
		for _, t := range o.Tris {
			r.corners = append(r.corners, [3]corner{cs[t[0]], cs[t[2]], cs[t[1]]})
		}
		if len(r.pos.list) > 0xFFFF || len(r.nrm.list) > 0xFFFF || len(r.uv.list) > 0xFFFF {
			return nil, fmt.Errorf("%s has too many vertices", o.Name)
		}
		r.batches(o.Texture != "")
		points += r.points
		faces += r.faces
	}

	if len(objects) == 0 {
		low, high = [3]float64{}, [3]float64{}
	}
	x := &buffer{}
	x.b = append(x.b, "MDL0"...)
	x.u32(0, 9, 0)
	for i := 0; i < 11; i++ {
		x.u32(0)
	}
	x.name(0, name)
	x.u32(0x40, -0x40, 0, 0, points, faces, 0, len(nodes))
	x.u8(1, 0, 0, 0)
	x.u32(0x40)
	x.f32(low[0], low[1], low[2], high[0], high[1], high[2])
	x.u32(len(nodes))
	x.u32(nodes...)

	section := func(i int, names []string) (start int, slots []int) {
		start, slots = x.index(names)
		x.at(0x10+4*i, start)
		return
	}
	var boneNames, matNames, objNames, texNames []string
	for _, b := range bones {
		boneNames = append(boneNames, b.Name)
	}
	users := map[string][]int{}
	solid, clear := false, false
	for i, m := range mats {
		matNames = append(matNames, m.name)
		if m.texture != "" {
			if users[m.texture] == nil {
				texNames = append(texNames, m.texture)
			}
			users[m.texture] = append(users[m.texture], i)
		}
		solid, clear = solid || !m.blend, clear || m.blend
	}
	sort.Strings(texNames)
	for _, o := range objects {
		objNames = append(objNames, o.Name)
	}
	lists := []string{"NodeTree", "NodeMix"}
	if solid {
		lists = append(lists, "DrawOpa")
	}
	if clear {
		lists = append(lists, "DrawXlu")
	}
	defStart, defSlot := section(0, lists)
	boneStart, boneSlot := section(1, boneNames)
	posStart, nrmStart, matStart, shStart, objStart := 0, 0, 0, 0, 0
	var posSlot, nrmSlot, matSlot, shSlot, objSlot []int
	if len(objects) > 0 {
		posStart, posSlot = section(2, objNames)
		nrmStart, nrmSlot = section(3, objNames)
	}
	uvStart, uvSlot := 0, []int(nil)
	if len(texNames) > 0 {
		uvStart, uvSlot = section(5, objNames)
	}
	if len(objects) > 0 {
		matStart, matSlot = section(6, matNames)
		shStart, shSlot = section(7, matNames)
		objStart, objSlot = section(8, objNames)
	}
	link := make([][2]int, len(mats))
	if len(texNames) > 0 {
		start, slots := section(9, texNames)
		for i, t := range texNames {
			o := len(x.b)
			x.at(slots[i], o-start)
			x.u32(len(users[t]))
			for _, m := range users[t] {
				link[m] = [2]int{len(x.b), o}
				x.u32(0, 0)
			}
		}
	}

	d := 0
	begin := func() { x.at(defSlot[d], len(x.b)-defStart); d++ }
	begin()
	for i, b := range bones {
		x.u8(2)
		x.u16(i, max(0, b.Parent))
		if b.Parent >= 0 {
			be.PutUint16(x.b[len(x.b)-2:], uint16(node[b.Parent]))
		}
	}
	x.u8(1)
	begin()
	uses := map[int]bool{}
	for b := range single {
		uses[b] = true
	}
	for _, m := range mixes {
		for _, b := range m.bones {
			uses[b] = true
		}
	}
	for i := range bones {
		if uses[i] {
			x.u8(5)
			x.u16(node[i], i)
		}
	}
	for i, m := range mixes {
		x.u8(3)
		x.u16(firstMix + i)
		x.u8(uint8(len(m.bones)))
		for k, b := range m.bones {
			x.u16(node[b])
			x.f32(m.weights[k])
		}
	}
	x.u8(1)
	for _, blend := range []bool{false, true} {
		if blend && !clear || !blend && !solid {
			continue
		}
		begin()
		for i, o := range objects {
			if o.Blend == blend {
				x.u8(4)
				x.u16(rs[i].mat, i, index[o.Bone])
				x.u8(0)
			}
		}
		x.u8(1)
	}
	x.pad(4)

	x.bones(bones, node, single, hidden, boneStart, boneSlot)

	refs := make([]int, len(mats))
	matPos := make([]int, len(mats))
	for i, m := range mats {
		line := 0
		if m.texture != "" {
			line = 4
		}
		for x.pad(4); len(x.b)%0x20 != line; { // DL has to be 32 byte aligned
			x.u32(0)
		}
		matPos[i] = len(x.b)
		x.at(matSlot[i], len(x.b)-matStart)
		refs[i] = x.material(m.name, i, m.texture, m.wrap, m.blend, m.cutout, m.twoSided)
		if m.texture != "" {
			x.at(link[i][0], matPos[i]-link[i][1])
			x.at(link[i][0]+4, refs[i]-link[i][1])
		}
	}
	x.pad(0x20)
	for i, m := range mats {
		o := len(x.b)
		x.at(shSlot[i], o-shStart)
		x.at(matPos[i]+0x28, o-matPos[i])
		x.shader(i, m.texture != "")
	}
	for i, r := range rs {
		x.pad(0x20)
		x.at(objSlot[i], len(x.b)-objStart)
		x.object(objects[i].Name, i, r, objects[i].Texture != "")
	}
	for i, r := range rs {
		x.pad(0x20)
		o := len(x.b)
		x.at(posSlot[i], o-posStart)
		x.u32(0, -o, 0x40)
		x.name(o, objects[i].Name)
		x.u32(i, 1, 3)
		x.u8(uint8(r.posShift), 6)
		x.u16(len(r.pos.list))
		x.f32(r.min[0], r.min[1], r.min[2], r.max[0], r.max[1], r.max[2])
		x.u32(0, 0)
		for _, v := range r.pos.list {
			x.u16(v[0], v[1], v[2])
		}
		x.pad(0x20)
		x.at(o, len(x.b)-o)
	}
	for i, r := range rs {
		x.pad(0x20)
		o := len(x.b)
		x.at(nrmSlot[i], o-nrmStart)
		x.u32(0, -o, 0x20)
		x.name(o, objects[i].Name)
		x.u32(i, 0, 3)
		x.u8(14, 6)
		x.u16(len(r.nrm.list))
		for _, v := range r.nrm.list {
			x.u16(v[0], v[1], v[2])
		}
		x.pad(0x20)
		x.at(o, len(x.b)-o)
	}
	for i, r := range rs {
		if uvSlot == nil {
			break
		}
		x.pad(0x20)
		o := len(x.b)
		x.at(uvSlot[i], o-uvStart)
		x.u32(0, -o, 0x40)
		x.name(o, objects[i].Name)
		x.u32(i, 1, 3)
		x.u8(uint8(r.uvShift), 4)
		x.u16(len(r.uv.list))
		x.f32(r.uvMin[0], r.uvMin[1], r.uvMax[0], r.uvMax[1])
		x.u32(0, 0, 0, 0)
		for _, v := range r.uv.list {
			x.u16(v[0], v[1])
		}
		x.pad(0x20)
		x.at(o, len(x.b)-o)
	}
	x.at(4, len(x.b))
	return &Res{Folder: Models, Name: name, buffer: *x}, nil
}

// shift repeating UVs back near 0 so they fit in s16
func normalizeUVs(o Object) [][2]float64 {
	out := make([][2]float64, len(o.Verts))
	for i, v := range o.Verts {
		out[i] = v.UV
	}
	up := make([]int, len(out))
	for i := range up {
		up[i] = i
	}
	var top func(i int) int
	top = func(i int) int {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	for _, t := range o.Tris {
		up[top(t[1])] = top(t[0])
		up[top(t[2])] = top(t[0])
	}
	for a := 0; a < 2; a++ {
		if o.Wrap[a] == 3 {
			continue
		}
		low := map[int]float64{}
		for i := range out {
			t := top(i)
			if l, ok := low[t]; !ok || out[i][a] < l {
				low[t] = out[i][a]
			}
		}
		for i := range out {
			out[i][a] -= 2 * math.Floor(low[top(i)]/2)
		}
	}
	return out
}

func (x *buffer) bones(bones []sm4.Bone, node []int, single map[int]bool, hidden map[string]bool, start int, slots []int) {
	const size = 0xD0
	base := len(x.b)
	kid, last, next, prev := make([]int, len(bones)), make([]int, len(bones)), make([]int, len(bones)), make([]int, len(bones))
	for i := range bones {
		kid[i], last[i], next[i], prev[i] = -1, -1, -1, -1
	}
	for i, b := range bones {
		if p := b.Parent; p >= 0 {
			if last[p] < 0 {
				kid[p] = i
			} else {
				next[last[p]], prev[i] = i, last[p]
			}
			last[p] = i
		}
	}
	for i, b := range bones {
		o := len(x.b)
		x.at(slots[i], o-start)
		x.u32(size, -o)
		x.name(o, b.Name)
		zero := func(v [3]float64, w float64) bool {
			return math.Abs(v[0]-w) < 1e-5 && math.Abs(v[1]-w) < 1e-5 && math.Abs(v[2]-w) < 1e-5
		}
		flags := 0
		if zero(b.T, 0) {
			flags |= 2
		}
		if zero(b.R, 0) {
			flags |= 4
		}
		if zero(b.S, 1) {
			flags |= 8
		}
		if b.S[0] == b.S[1] && b.S[1] == b.S[2] {
			flags |= 0x10
		}
		if flags == 0x1E {
			flags |= 1
		}
		if !hidden[b.Name] {
			flags |= 0x100
		}
		if single[i] {
			flags |= 0x200
		}
		x.u32(i, node[i], flags, 0, 0)
		x.f32(b.S[0], b.S[1], b.S[2])
		x.f32(b.R[0]*180/math.Pi, b.R[1]*180/math.Pi, b.R[2]*180/math.Pi)
		x.f32(b.T[0], b.T[1], b.T[2])
		x.f32(0, 0, 0, 0, 0, 0)
		for _, k := range []int{b.Parent, kid[i], next[i], prev[i]} {
			if k < 0 {
				x.u32(0)
			} else {
				x.u32(base + size*k - o)
			}
		}
		x.u32(0)
		for _, m := range []sm4.Mat{b.World, b.World.Inverse()} {
			for r := 0; r < 3; r++ {
				x.f32(m[r][0], m[r][1], m[r][2], m[r][3])
			}
		}
	}
}

func (x *buffer) bp(reg uint8, v int) { x.u8(0x61, reg, uint8(v>>16), uint8(v>>8), uint8(v)) }

func (x *buffer) fill(to int) {
	for len(x.b) < to {
		x.u8(0)
	}
}

func (x *buffer) material(name string, index int, texture string, wrap [2]uint8, blend, cutout, twoSided bool) int {
	o := len(x.b)
	x.u32(0x5DC, -o)
	x.name(o, name)
	x.u32(index)
	if blend {
		x.u32(1 << 31)
	} else {
		x.u32(0)
	}
	size, cmds, texs, stages := 0x5A0, 0x420, 0, 1
	if texture != "" {
		size, cmds, texs, stages = 0x5DC, 0x45C, 1, 3
	}
	x.at(o, size)
	x.u8(uint8(texs), 1, uint8(stages), 0)
	if twoSided {
		x.u32(0)
	} else {
		x.u32(2)
	}
	early := uint8(1)
	if blend || cutout {
		early = 0
	}
	if texs > 0 {
		x.u8(early, 20, 4, 0)
	} else {
		x.u8(1, 0xFF, 0xFF, 0)
	}
	x.u32(0, -1, 0, texs)
	if texs > 0 {
		x.u32(0x414)
	} else {
		x.u32(0)
	}
	x.u32(0, cmds, 0)
	x.fill(o + 0x1A4)
	x.u32(0xF*texs, 0)
	for i := 0; i < 8; i++ {
		x.f32(1, 1, 0, 0, 0)
	}
	for i := 0; i < 8; i++ {
		x.u8(0xFF, 0xFF, 0, 1)
		x.f32(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0)
	}
	if texs > 0 {
		x.u32(0x3F, 0x808080FF, 0xFFFFFFFF, 0x702, 0x700)
	} else {
		x.u32(0x3F, 0xFF, 0xFF, 0x700, 0x700)
	}
	x.u32(0x0F, 0xFF, 0, 0, 0)
	ref := len(x.b)
	if texs > 0 {
		x.name(ref, texture)
		mode := func(w uint8) int { return map[uint8]int{1: 1, 2: 2}[w] }
		x.u32(0, 0, 0, 0, 0, mode(wrap[0]), mode(wrap[1]), 1, 1, 0, 0, 0)
	}
	x.fill(o + cmds)
	dl := len(x.b)
	switch {
	case blend:
		x.bp(0xF3, 0x3C0000)
	case cutout:
		x.bp(0xF3, 0x1EFF80)
	default:
		x.bp(0xF3, 0x3F0000)
	}
	x.bp(0x40, 0x17)
	x.bp(0xFE, 0xFFE3)
	if blend {
		x.bp(0x41, 0x34A1)
	} else {
		x.bp(0x41, 0x34A0)
	}
	x.bp(0x42, 0)
	x.fill(dl + 0x20)
	for _, r := range []uint8{0xE2, 0xE4, 0xE6} {
		x.bp(r, 0)
		x.bp(r+1, 0)
		x.bp(r+1, 0)
		x.bp(r+1, 0)
	}
	x.fill(dl + 0x60)
	for r := uint8(0xE0); r < 0xE8; r++ {
		x.bp(r, 0x800000)
	}
	x.fill(dl + 0xA0)
	x.bp(0x25, 0)
	x.bp(0x26, 0)
	x.fill(dl + 0xE0)
	if texs > 0 {
		x.u8(0x10)
		x.u16(0, 0x1040)
		x.u32(0x5280)
		x.u8(0x10)
		x.u16(0, 0x1050)
		x.u32(0)
	}
	x.fill(o + size)
	return ref
}

// texture * light * 2
func (x *buffer) shader(index int, textured bool) {
	o := len(x.b)
	x.u32(0x200, -o, index)
	if textured {
		x.u8(3, 0, 0, 0)
		x.u32(0x00FFFFFF, 0xFFFFFFFF)
	} else {
		x.u8(1, 0, 0, 0)
		x.u32(0xFFFFFFFF, 0xFFFFFFFF)
	}
	x.u32(0, 0)
	for i, v := range []int{4, 0xE, 0, 0xC, 5, 0xD, 0xA, 0xE} {
		x.bp(0xFE, 0xF)
		x.bp(uint8(0xF6+i), v)
	}
	x.bp(0x27, 0xFFFFFF)
	x.fill(o + 0x80)
	x.bp(0xFE, 0xFFFFF0)
	if textured {
		x.bp(0xF6, 0xE378C0)
		x.bp(0x28, 0x03F040)
		x.bp(0xC0, 0x28F8AF)
		x.bp(0xC2, 0x08FEB0)
		x.bp(0xC1, 0x08F2F0)
		x.bp(0xC3, 0x081FF0)
		x.bp(0x10, 0)
		x.bp(0x11, 0)
		x.fill(o + 0xB0)
		x.bp(0xFE, 0xFFFFF0)
		x.bp(0xF7, 0x0038C0)
		x.bp(0x29, 0x3BF3BF)
		x.bp(0xC4, 0x0806EF)
		x.fill(len(x.b) + 5)
		x.bp(0xC5, 0x081FF0)
		x.fill(len(x.b) + 5)
		x.bp(0x12, 0)
	} else {
		x.bp(0xF6, 0x0038C0)
		x.bp(0x28, 0x3BF03F)
		x.bp(0xC0, 0x08AFFF)
		x.fill(len(x.b) + 5)
		x.bp(0xC1, 0x08FFF0)
		x.fill(len(x.b) + 5)
		x.bp(0x10, 0)
	}
	x.fill(o + 0x200)
}

func (x *buffer) object(name string, index int, r *ready, textured bool) {
	o := len(x.b)
	lo, hi, spec, arrays, uv := 0x1E01, 3, 0x14, 0x2601, index
	if !textured {
		hi, spec, arrays, uv = 0, 4, 0x601, -1
	}
	x.u32(0, -o, -1, lo, hi, spec)
	defs := len(x.b)
	x.u32(0xE0, 0x80, 0)
	prim := len(x.b)
	x.u32(len(r.draw), len(r.draw), 0, arrays, 0)
	x.name(o, name)
	x.u32(index, r.points, r.faces)
	x.u16(index, index, -1, -1, uv, -1, -1, -1, -1, -1, -1, -1)
	x.u32(0x64, len(r.nodes))
	x.u16(r.nodes...)
	x.pad(0x20)
	x.at(defs+8, len(x.b)-defs)
	at := len(x.b)
	x.fill(at + 10)
	cp := func(reg uint8, v int) { x.u8(8, reg); x.u32(v) }
	cp(0x50, lo)
	cp(0x60, hi)
	x.u8(0x10)
	x.u16(0, 0x1008)
	x.u32(spec)
	x.fill(at + 0x20) // the game skips the first half when the mesh before had the same layout
	// VAT group 0: s16 pos/nrm/uv
	cp(0x70, 1<<30|r.uvShift<<25|3<<22|1<<21|5<<18|1<<17|5<<14|1<<13|3<<10|r.posShift<<4|3<<1|1)
	cp(0x80, 0xC8241209)
	cp(0x90, 0x04824120)
	x.fill(at + 0xE0)
	x.at(prim+8, len(x.b)-prim)
	x.b = append(x.b, r.draw...)
	x.at(o, len(x.b)-o)
}

type Bone struct {
	Name    string
	Parent  int
	S, R, T [3]float64 // the rest pose, in degrees
}

// ReadModel gives the name and bones of the first model in a resource file.
func ReadModel(b []byte) (name string, bones []Bone, err error) {
	list, err := ReadRes(b)
	if err != nil {
		return "", nil, err
	}
	if len(list) == 0 || list[0].Folder != Models {
		return "", nil, fmt.Errorf("no model in this file")
	}
	all, err := readModels(b)
	if err != nil {
		return "", nil, err
	}
	return list[0].Name, all[0], nil
}

func readModels(b []byte) (out [][]Bone, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("model doesn't add up: %v", r)
		}
	}()
	for _, f := range readIndex(b, int(be.Uint16(b[12:]))+8) {
		if f.name != Models {
			continue
		}
		for _, m := range readIndex(b, f.at) {
			list := readIndex(b, m.at+int(be.Uint32(b[m.at+0x14:])))
			at := map[int]int{}
			for i, q := range list {
				at[q.at] = i
			}
			var bones []Bone
			for _, q := range list {
				parent := -1
				if p := int(int32(be.Uint32(b[q.at+0x5C:]))); p != 0 {
					parent = at[q.at+p]
				}
				o := Bone{Name: q.name, Parent: parent}
				for k := range 3 {
					o.S[k], o.R[k], o.T[k] = float(b[q.at+0x20+4*k:]), float(b[q.at+0x2C+4*k:]), float(b[q.at+0x38+4*k:])
				}
				bones = append(bones, o)
			}
			out = append(out, bones)
		}
	}
	return
}

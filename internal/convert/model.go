// Package convert ports a Smash 4 fighter to Brawl.
package convert

import (
	"fmt"
	"image"
	"regexp"
	"slices"
	"sort"
	"strings"

	"smash4-porter/internal/blend"
	"smash4-porter/internal/brawl"
	"smash4-porter/internal/fighter"
	"smash4-porter/internal/sm4"
	"smash4-porter/internal/view"
)

type Options struct {
	Texture   int
	Room      int // most bytes of texture; the biggest pictures are halved until they fit
	Triangles int
}

var Defaults = Options{Texture: 512, Room: 420 << 10, Triangles: 20000}

type Mesh struct {
	Name, Object, Texture string
	Vis                   string
	view.Mesh
}

type Model struct {
	F        *fighter.Fighter
	Opt      Options
	Bones    []sm4.Bone
	From     map[int]int
	Meshes   []Mesh
	Textures []*brawl.Res
	Shown    map[string]bool
	Dropped  []string
	Tris     int

	anims    []string
	pattern  map[string]string
	excluded map[string]bool
	cut      map[string]bool
	held     map[int]bool
	first    []sm4.Bone
}

func Build(f *fighter.Fighter, anims []string, opt Options) *Model {
	m := &Model{F: f, Opt: opt, anims: anims, From: map[int]int{},
		Shown: map[string]bool{}, pattern: map[string]string{}, excluded: map[string]bool{}, cut: map[string]bool{}, held: map[int]bool{}}
	aim(f)
	m.pick()
	m.skeleton()
	m.meshes()
	return m
}

// pick decides what is shown when. The animations are shared, so it goes by the
// meshes of all costumes.
func (m *Model) pick() {
	f := m.F
	rest := f.Vis("Wait1")
	sig, uses := map[string][]byte{}, map[string]int{}
	moved := map[int]bool{}
	for _, a := range m.anims {
		v := f.Vis(a)
		n := 1
		if an, err := f.Anim(a); err == nil {
			n = an.Frames
			for b, t := range an.Tracks {
				moved[b] = moved[b] || len(t.T) > 0
			}
		}
		for _, o := range f.Objects {
			on := false
			for fr := 0; fr < n; fr++ {
				b := byte('0')
				if v.Shown(o, fr) {
					b, on = '1', true
				}
				sig[o] = append(sig[o], b)
			}
			if on {
				uses[o]++
			}
		}
	}
	for _, i := range f.Uneven() {
		if !moved[i] {
			m.held[i] = true
		}
	}
	var spare []string
	for _, o := range f.Objects {
		start := rest.Shown(o, 0)
		if uses[o] == 0 && !start {
			m.excluded[o] = true
		} else if f.IsFace(o) && !start {
			spare = append(spare, o)
		}
	}
	// over budget, drop the least used faces
	most := map[string]int{}
	for _, size := range f.Sizes {
		for o, n := range size {
			most[o] = max(most[o], n)
		}
	}
	sort.SliceStable(spare, func(i, j int) bool { return uses[spare[i]]*most[spare[j]] < uses[spare[j]]*most[spare[i]] })
	for len(spare) > 0 && m.heaviest() > m.Opt.Triangles {
		m.excluded[spare[0]], m.cut[spare[0]] = true, true
		spare = spare[1:]
	}
	names := map[string]string{}
	used := map[string]bool{}
	for _, o := range f.Objects {
		if m.excluded[o] {
			continue
		}
		s := string(sig[o])
		start := rest.Shown(o, 0)
		if start && !strings.Contains(s, "0") {
			continue
		}
		s += fmt.Sprint(start)
		if names[s] == "" {
			n := clean(fighter.Short(o)) + "M"
			for i := 2; used[n] || f.Bone(n) >= 0; i++ {
				n = fmt.Sprintf("%sM%d", clean(fighter.Short(o)), i)
			}
			used[n] = true
			names[s] = n
			m.Shown[n] = start
		}
		m.pattern[o] = names[s]
	}
}

// heaviest is the triangle count of the costume with the most.
func (m *Model) heaviest() int {
	shots, top := 0, 0
	for _, s := range m.F.Meshes {
		if m.F.IsShot(s.Object) && !m.excluded[s.Object] {
			shots += len(s.Tris)
		}
	}
	for _, size := range m.F.Sizes {
		n := shots
		for o, c := range size {
			if !m.excluded[o] {
				n += c
			}
		}
		top = max(top, n)
	}
	return top
}

var odd = regexp.MustCompile(`\W+`)

func clean(s string) string { return strings.Trim(odd.ReplaceAllString(s, "_"), "_") }

func (m *Model) skeleton() {
	f := m.F
	old := f.Bones
	one := [3]float64{1, 1, 1}
	add := func(name string, parent int) int {
		m.Bones = append(m.Bones, sm4.Bone{Name: name, Parent: parent, S: one})
		return len(m.Bones) - 1
	}
	top := add("TopN", -1)
	kids := map[int][]int{}
	for i, b := range old {
		kids[b.Parent] = append(kids[b.Parent], i)
	}
	var walk func(i, parent int)
	walk = func(i, parent int) {
		b := old[i]
		b.Parent = parent
		if b.Name == "RotN" {
			b.Name = "XRotN"
		}
		if m.held[i] {
			b.Parent = add(b.Name+"_Base", parent)
		}
		m.Bones = append(m.Bones, b)
		at := len(m.Bones) - 1
		m.From[i] = at
		if b.Name == "XRotN" {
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
	m.first = m.place(f.First)
	m.Bones = m.place(f.Bones)
}

// place puts a costume's bones where they are at rest. Where costumes differ in a
// bone that no animation moves, the bone's parent has the position.
func (m *Model) place(from []sm4.Bone) []sm4.Bone {
	out := append([]sm4.Bone{}, m.Bones...)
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

type picture struct {
	name   string
	im     *image.NRGBA
	smooth bool
}

func (p picture) size() int {
	n := p.im.Rect.Dx() * p.im.Rect.Dy()
	if p.smooth {
		return 2 * n
	}
	return n / 2
}

func (m *Model) meshes() {
	f := m.F
	type use struct {
		tex   uint32
		solid bool
	}
	m.Tris, m.Dropped = 0, nil
	names := map[use]string{}
	taken := map[string]bool{}
	var pics []picture
	seen := map[string]int{}
	for _, s := range f.Meshes {
		if m.excluded[s.Object] {
			if n := fighter.Short(s.Object); m.cut[s.Object] && !slices.Contains(m.Dropped, n) {
				m.Dropped = append(m.Dropped, n)
			}
			continue
		}
		if len(s.Tris) == 0 {
			continue
		}
		m.Tris += len(s.Tris)
		n := clean(fighter.Short(s.Object))
		seen[n]++
		if seen[n] > 1 {
			n = fmt.Sprintf("%s_%d", n, seen[n])
		}
		q := Mesh{Name: n, Object: s.Object, Vis: m.pattern[s.Object], Mesh: view.Mesh{Object: s.Object,
			Tris: s.Tris, Wrap: s.Wrap, Blend: s.Blend, Cutout: s.Cutout, TwoSided: s.TwoSided}}
		for _, v := range s.Verts {
			w := make([]sm4.Weight, len(v.Weights))
			for i, x := range v.Weights {
				w[i] = sm4.Weight{Bone: m.From[x.Bone], W: x.W}
			}
			v.Weights = w
			q.Verts = append(q.Verts, v)
		}
		var h uint32 // 0: no picture, plain grey
		im := plain
		if len(s.Textures) > 0 && f.Textures[s.Textures[0]] != nil {
			h = s.Textures[0]
			im = f.Textures[h]
		}
		u := use{h, !s.Blend && !s.Cutout}
		if names[u] == "" {
			t := "Tex_" + n
			for i := 2; taken[t]; i++ {
				t = fmt.Sprintf("Tex_%s_%d", n, i)
			}
			names[u], taken[t] = t, true
			if u.solid {
				im = opaque(im)
			}
			limit := m.Opt.Texture
			if h>>28 == 0xE || s.Blend {
				limit = min(limit, 128)
			}
			pics = append(pics, picture{names[u], darken(shrink(im, limit)), s.Blend})
		}
		q.Texture = names[u]
		m.Meshes = append(m.Meshes, q)
	}
	for {
		total, big := 0, 0
		for i, p := range pics {
			total += p.size()
			if p.size() > pics[big].size() {
				big = i
			}
		}
		if total <= m.Opt.Room || pics[big].size() <= 2048 {
			break
		}
		pics[big].im = shrink(pics[big].im, max(pics[big].im.Rect.Dx(), pics[big].im.Rect.Dy())/2)
	}
	decoded := map[string]*image.NRGBA{}
	for _, p := range pics {
		r, im := brawl.Texture(p.name, p.im, p.smooth)
		m.Textures = append(m.Textures, r)
		decoded[p.name] = im
	}
	sort.Slice(m.Textures, func(i, j int) bool { return m.Textures[i].Name < m.Textures[j].Name })
	for i := range m.Meshes {
		m.Meshes[i].Tex = decoded[m.Meshes[i].Texture]
	}
	sort.SliceStable(m.Meshes, func(i, j int) bool { return !m.Meshes[i].Blend && m.Meshes[j].Blend })
}

var plain = func() *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range im.Pix {
		im.Pix[i] = 190
	}
	for i := 3; i < len(im.Pix); i += 4 {
		im.Pix[i] = 255
	}
	return im
}()

func (m *Model) View() *view.Model {
	v := &view.Model{Rest: m.Bones}
	for _, q := range m.Meshes {
		v.Meshes = append(v.Meshes, q.Mesh)
	}
	return v
}

// Brawl's materials double the light, and its textures are painted darker to match.
const brightness = 0.72

// Solid materials keep other things in the alpha channel, such as a shine mask.
func opaque(im *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(im.Rect)
	copy(out.Pix, im.Pix)
	for i := 3; i < len(out.Pix); i += 4 {
		out.Pix[i] = 255
	}
	return out
}

func darken(im *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(im.Rect)
	copy(out.Pix, im.Pix)
	for i := range out.Pix {
		if i%4 != 3 {
			out.Pix[i] = uint8(float64(out.Pix[i])*brightness + 0.5)
		}
	}
	return out
}

func shrink(im *image.NRGBA, limit int) *image.NRGBA {
	side := func(n int) int {
		s := 8
		for s*2 <= n {
			s *= 2
		}
		return s
	}
	w, h := side(im.Rect.Dx()), side(im.Rect.Dy())
	for max(w, h) > limit && max(w, h) > 8 {
		w, h = max(8, w/2), max(8, h/2)
	}
	if w == im.Rect.Dx() && h == im.Rect.Dy() {
		return im
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	fx, fy := float64(im.Rect.Dx())/float64(w), float64(im.Rect.Dy())/float64(h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var c, flat [3]float64
			a, n := 0.0, 0.0
			for j := int(float64(y) * fy); j < max(int(float64(y)*fy)+1, int(float64(y+1)*fy)); j++ {
				for i := int(float64(x) * fx); i < max(int(float64(x)*fx)+1, int(float64(x+1)*fx)); i++ {
					p := im.Pix[j*im.Stride+4*i:]
					for k := range c {
						c[k] += float64(p[k]) * float64(p[3])
						flat[k] += float64(p[k])
					}
					a += float64(p[3])
					n++
				}
			}
			o := out.Pix[y*out.Stride+4*x:]
			for k := range c {
				if a > 0 {
					o[k] = uint8(c[k]/a + 0.5)
				} else {
					o[k] = uint8(flat[k]/n + 0.5)
				}
			}
			o[3] = uint8(a/n + 0.5)
		}
	}
	return out
}

func (m *Model) Files(name string) (model, textures []byte, err error) {
	r, err := m.resource(name)
	if err != nil {
		return nil, nil, err
	}
	return brawl.WriteRes([]*brawl.Res{r}), brawl.WriteRes(m.Textures), nil
}

// File is the model with its textures inside.
func (m *Model) File(name string) ([]byte, error) {
	r, err := m.resource(name)
	if err != nil {
		return nil, err
	}
	return brawl.WriteRes(append([]*brawl.Res{r}, m.Textures...)), nil
}

func (m *Model) resource(name string) (*brawl.Res, error) {
	var list []brawl.Object
	for _, q := range m.Meshes {
		list = append(list, brawl.Object{Name: q.Name, Bone: q.Vis, Verts: q.Verts, Tris: q.Tris, Texture: q.Texture,
			Wrap: q.Wrap, Blend: q.Blend, Cutout: q.Cutout, TwoSided: q.TwoSided})
	}
	hidden := map[string]bool{}
	for b, on := range m.Shown {
		hidden[b] = !on
	}
	return brawl.Model(name, m.Bones, list, hidden)
}

// WithCostume is the same model made from another costume of the fighter.
func (m *Model) WithCostume(f *fighter.Fighter) *Model {
	q := *m
	q.F = f
	q.Bones = m.place(f.Bones)
	q.Meshes, q.Textures = nil, nil
	q.meshes()
	return &q
}

func (m *Model) WithOptions(opt Options) *Model {
	q := *m
	q.Opt = opt
	q.Meshes, q.Textures = nil, nil
	q.meshes()
	return &q
}

func (q *Mesh) look() string { return fmt.Sprint(q.Texture, q.Wrap, q.Blend, q.Cutout, q.TwoSided) }

// materials has the names of the materials in the model file.
func (m *Model) materials() (names []string) {
	seen := map[string]bool{}
	for _, q := range m.Meshes {
		if k := q.look(); !seen[k] {
			seen[k] = true
			names = append(names, q.Name)
		}
	}
	return
}

// Blend is the converted model as a .blend, with the names it has in the game's files.
func (m *Model) Blend(name string) ([]byte, error) {
	var list []blend.Mesh
	textures := map[string]*image.NRGBA{}
	material := map[string]string{}
	for _, q := range m.Meshes {
		k := q.look()
		if material[k] == "" {
			material[k] = q.Name
		}
		textures[q.Texture] = q.Tex
		on, some := m.Shown[q.Vis]
		list = append(list, blend.Mesh{Name: q.Name, Material: material[k], Texture: q.Texture, Shown: on || !some, Bone: q.Vis,
			Verts: q.Verts, Tris: q.Tris, Wrap: q.Wrap, Blend: q.Blend, Cutout: q.Cutout, TwoSided: q.TwoSided})
	}
	return blend.Model(name, m.Bones, list, textures)
}

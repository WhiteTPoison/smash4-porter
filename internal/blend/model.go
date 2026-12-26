package blend

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"slices"

	"smash4-porter/internal/sm4"
)

type Mesh struct {
	Name, Material, Texture string
	Shown                   bool
	Bone                    string // shows and hides the mesh in the game
	Verts                   []sm4.Vertex
	Tris                    [][3]int
	Wrap                    [2]uint8 // 1 repeat, 2 mirror, 3 clamp
	Blend, Cutout, TwoSided bool
}

const (
	frameRate = 60

	typeMesh, typeArmature = 1, 25
	modArmature            = 8

	layerVert, layerDeform, layerEdge, layerUV, layerPoly, layerLoop = 0, 2, 3, 16, 25, 26

	hidden  = 1 | 4 // viewport, render
	inFront = 64
	stick   = 1
)

type socket struct {
	name  string
	value any
}

// The inputs of the Principled shader in Blender 2.93.
var principled = []socket{
	{"Base Color", [4]float64{0.8, 0.8, 0.8, 1}}, {"Subsurface", 0.0}, {"Subsurface Radius", [3]float64{1, 0.2, 0.1}},
	{"Subsurface Color", [4]float64{0.8, 0.8, 0.8, 1}}, {"Subsurface IOR", 1.4}, {"Subsurface Anisotropy", 0.0},
	{"Metallic", 0.0}, {"Specular", 0.0}, {"Specular Tint", 0.0}, {"Roughness", 1.0},
	{"Anisotropic", 0.0}, {"Anisotropic Rotation", 0.0}, {"Sheen", 0.0}, {"Sheen Tint", 0.5},
	{"Clearcoat", 0.0}, {"Clearcoat Roughness", 0.03}, {"IOR", 1.45}, {"Transmission", 0.0}, {"Transmission Roughness", 0.0},
	{"Emission", [4]float64{0, 0, 0, 1}}, {"Emission Strength", 1.0}, {"Alpha", 1.0},
	{"Normal", [3]float64{}}, {"Clearcoat Normal", [3]float64{}}, {"Tangent", [3]float64{}},
}

// Model makes a scene with the bones as an armature and the meshes bound to it.
func Model(name string, bones []sm4.Bone, meshes []Mesh, textures map[string]*image.NRGBA) ([]byte, error) {
	f := &file{}
	g := f.make("GLOB", "FileGlobal", 1)
	f.blocks = append(f.blocks, g)
	g.set("subversion", 18)
	g.set("minversion", 280)

	images := map[string]*block{}
	materials := map[string]*block{}
	for _, m := range meshes {
		if materials[m.Material] != nil {
			continue
		}
		im := textures[m.Texture]
		if im != nil && images[m.Texture] == nil {
			b, err := f.image(m.Texture, im)
			if err != nil {
				return nil, err
			}
			images[m.Texture] = b
		}
		materials[m.Material] = f.material(m, images[m.Texture])
	}

	arm := f.armature(name, bones)
	rig := f.object(name, typeArmature, arm)
	rig.set("dtx", inFront)
	pose := f.data(rig, "bPose", 1)
	pose.set("flag", 1) // to be filled in from the bones
	rig.set("pose", pose)
	objects := []*block{rig}
	for _, m := range meshes {
		objects = append(objects, f.mesh(m, bones, rig, materials[m.Material]))
	}

	col := f.id("GR", "Collection", name)
	var list []*block
	for _, o := range objects {
		c := f.data(col, "CollectionObject", 1)
		c.set("ob", o)
		list = append(list, c)
	}
	col.chain("gobject", list...)
	g.set("curscene", f.scene(col))
	return f.bytes(), nil
}

func (f *file) scene(col *block) *block {
	s := f.id("SC", "Scene", "Scene")
	s.set("r.cfra", 1)
	s.set("r.sfra", 1)
	s.set("r.efra", 250)
	s.set("r.images", 100)
	s.set("r.framapto", 100)
	s.set("r.framelen", 1.0)
	s.set("r.size", 100)
	s.set("r.xsch", 1920)
	s.set("r.ysch", 1080)
	s.set("r.xasp", 1.0)
	s.set("r.yasp", 1.0)
	s.set("r.frs_sec", frameRate)
	s.set("r.frs_sec_base", 1.0)
	s.set("r.gauss", 1.5)
	s.set("r.border", 0.0, 1.0, 0.0, 1.0)
	s.set("r.engine", "BLENDER_EEVEE")
	s.set("r.pic", "//")
	s.set("r.im_format.imtype", 17)
	s.set("r.im_format.depth", 2)
	s.set("r.im_format.planes", 32)
	s.set("r.im_format.quality", 90)
	s.set("r.im_format.compress", 15)
	s.set("unit.scale_length", 1.0)
	for _, v := range []string{"r.im_format.", ""} {
		s.set(v+"view_settings.view_transform", "Standard")
		s.set(v+"view_settings.look", "None")
		s.set(v+"view_settings.gamma", 1.0)
		s.set(v+"display_settings.display_device", "sRGB")
	}
	s.set("sequencer_colorspace_settings.name", "sRGB")

	settings(s)

	t := f.data(s, "ToolSettings", 1)
	t.set("vgroup_weight", 1.0)
	t.set("uvcalc_margin", 0.001)
	t.set("unified_paint_settings.size", 50)
	t.set("unified_paint_settings.unprojected_radius", 0.29, 0.5, 0.5)
	t.set("doublimit", 0.001)
	t.set("selectmode", 1)
	t.set("uv_selectmode", 1)
	t.set("proportional_size", 1.0)
	s.set("toolsettings", t)

	top := f.data(s, "Collection", 1)
	top.set("id.name", "GRMaster Collection")
	top.set("id.flag", 1<<10) // part of the scene
	top.set("flag", 1<<4)
	child := f.data(s, "CollectionChild", 1)
	child.set("collection", col)
	top.chain("children", child)
	s.set("master_collection", top)

	v := f.data(s, "ViewLayer", 1)
	v.set("name", "ViewLayer")
	v.set("flag", 1)
	v.set("layflag", 0x7FFF)
	v.set("passflag", 3)
	v.set("pass_alpha_threshold", 0.5)
	s.chain("view_layers", v)
	a, b := f.data(s, "LayerCollection", 1), f.data(s, "LayerCollection", 1)
	a.set("collection", top)
	b.set("collection", col)
	v.chain("layer_collections", a)
	a.chain("layer_collections", b)
	v.set("active_collection", b)
	return s
}

// settings fills in what a new scene starts with. Blender divides by some of these.
func settings(s *block) {
	s.set("r.threads", 1)
	s.set("r.dither_intensity", 1.0)
	s.set("cursor.rotation_quaternion", 1.0)
	s.set("cursor.rotation_axis", 0.0, 1.0)
	s.set("cursor.rotation_mode", 1)
	s.set("audio.mixrate", 48000)
	s.set("audio.main", 1.0, 343.3, 1.0)
	s.set("audio.distance_model", 2)
	s.set("audio.volume", 1.0)
	s.set("physics_settings.gravity", 0.0, 0.0, -9.81)
	s.set("physics_settings.flag", 1)

	s.set("display.light_direction", -math.Sqrt(1.0/3), -math.Sqrt(1.0/3), math.Sqrt(1.0/3), 0.1, 0.0, 0.2, 1.0)
	s.set("display.matcap_ssao_samples", 16)
	s.set("display.viewport_aa", 5, 8)
	s.set("display.shading.type", 3, 3)
	s.set("display.shading.flag", 1<<7)
	s.set("display.shading.studio_light", "Default")
	s.set("display.shading.lookdev_light", "Default")
	s.set("display.shading.matcap", "basic_1.exr")
	s.set("display.shading.shadow_intensity", 0.5, 0.8, 0.8, 0.8, 0.0, 0.0, 1.0, 0.5, 0.0, 0.0, 0.0,
		0.5, 0.5, 1.0, 1.0, 0.05, 0.05, 0.05, 1.0, 1.0)

	for name, v := range map[string][]any{
		"gi_diffuse_bounces": {3, 512, 32}, "gi_irradiance_smoothing": {0.1, 0.0, 3.0, 0.3, 0.1},
		"taa_samples": {16, 64, 7}, "sss_jitter_threshold": {0.3, 0.25, 0.5, 0.2, 0.075, 10.0, 0.1, 100.0},
		"volumetric_tile_size": {8, 64}, "volumetric_sample_distribution": {0.8, 0.0}, "volumetric_shadow_samples": {16},
		"gtao_distance": {0.2, 1.0, 0.25, 100.0, 1.0, 3.0, 0.01}, "motion_blur_samples": {8, 32, 1},
		"motion_blur_shutter": {0.5, 100.0}, "shadow_method": {1, 512, 1024},
	} {
		s.set("eevee."+name, v...)
	}
}

var identity = []float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

func (f *file) object(name string, kind int, data *block) *block {
	o := f.id("OB", "Object", name)
	o.set("type", kind)
	o.set("data", data)
	o.set("size", 1.0, 1.0, 1.0)
	o.set("dscale", 1.0, 1.0, 1.0)
	o.set("quat", 1.0)
	o.set("dquat", 1.0)
	o.set("rotAxis", 0.0, 1.0)
	o.set("drotAxis", 0.0, 1.0)
	o.set("rotmode", 1)
	o.set("parentinv", identity)
	o.set("constinv", identity)
	o.set("lay", 1)
	o.set("trackflag", 4)
	o.set("upflag", 2)
	o.set("dt", 5)
	o.set("empty_drawsize", 1.0)
	o.set("col", 1.0, 1.0, 1.0, 1.0)
	return o
}

func (f *file) image(name string, im *image.NRGBA) (*block, error) {
	var p bytes.Buffer
	if err := png.Encode(&p, im); err != nil {
		return nil, err
	}
	path := "//" + name + ".png"
	b := f.id("IM", "Image", name)
	b.set("name", path)
	b.set("source", 1)
	b.set("aspx", 1.0)
	b.set("aspy", 1.0)
	b.set("gen_x", im.Rect.Dx())
	b.set("gen_y", im.Rect.Dy())
	b.set("colorspace_settings.name", "sRGB")
	list, pack, tile := f.data(b, "ImagePackedFile", 1), f.data(b, "PackedFile", 1), f.data(b, "ImageTile", 1)
	pack.set("size", p.Len())
	pack.set("data", f.raw(b, p.Bytes()))
	list.set("packedfile", pack)
	list.set("filepath", path)
	b.chain("packedfiles", list)
	b.set("packedfile", pack)
	tile.set("tile_number", 1001)
	b.chain("tiles", tile)
	return b, nil
}

func (f *file) material(m Mesh, im *block) *block {
	b := f.id("MA", "Material", m.Material)
	b.set("r", 0.8, 0.8, 0.8, 1.0)
	b.set("specr", 1.0, 1.0, 1.0)
	b.set("roughness", 1.0)
	b.set("use_nodes", 1)
	b.set("pr_type", 1)
	b.set("alpha_threshold", 0.5)
	switch {
	case m.Blend:
		b.set("blend_method", 5)
		b.set("blend_shadow", 3)
	case m.Cutout:
		b.set("blend_method", 3)
		b.set("blend_shadow", 2)
	default:
		b.set("blend_shadow", 1)
	}
	if !m.TwoSided {
		b.set("blend_flag", 4)
	}
	t := f.data(b, "bNodeTree", 1)
	t.set("id.name", "NTShader Nodetree")
	t.set("id.flag", 1<<10)
	t.set("idname", "ShaderNodeTree")
	t.set("chunksize", 256)
	b.set("nodetree", t)

	out := f.node(b, "Material Output", "ShaderNodeOutputMaterial", 124, 300, 300)
	out.set("custom1", 0)
	out.set("flag", 1<<6) // the active one
	surface := f.socket(b, out, true, "Surface", nil)
	out.chain("inputs", surface, f.socket(b, out, true, "Volume", nil), f.socket(b, out, true, "Displacement", [3]float64{}))

	shade := f.node(b, "Principled BSDF", "ShaderNodeBsdfPrincipled", 193, 10, 300)
	shade.set("custom1", 2)
	shade.set("width", 240.0)
	in := map[string]*block{}
	var list []*block
	for _, s := range principled {
		in[s.name] = f.socket(b, shade, true, s.name, s.value)
		list = append(list, in[s.name])
	}
	shade.chain("inputs", list...)
	done := f.socket(b, shade, false, "BSDF", nil)
	shade.chain("outputs", done)
	links := []*block{f.link(b, shade, done, out, surface)}
	nodes := []*block{out, shade}

	if im != nil {
		tex := f.node(b, "Image Texture", "ShaderNodeTexImage", 143, -300, 300)
		tex.set("width", 240.0)
		tex.set("id", im)
		st := f.data(b, "NodeTexImage", 1)
		st.set("base.tex_mapping.size", 1.0, 1.0, 1.0)
		st.set("base.tex_mapping.mat", identity)
		st.set("base.tex_mapping.max", 1.0, 1.0, 1.0)
		st.set("base.tex_mapping.projx", 1, 2, 3)
		st.set("base.color_mapping.bright", 1.0, 1.0, 1.0)
		st.set("base.color_mapping.blend_color", 0.8, 0.8, 0.8)
		st.set("iuser.frames", 100)
		st.set("iuser.sfra", 1)
		switch {
		case m.Wrap[0] == 2 || m.Wrap[1] == 2:
			st.set("extension", 3)
		case m.Wrap[0] == 3 && m.Wrap[1] == 3:
			st.set("extension", 1)
		}
		tex.set("storage", st)
		uv := f.socket(b, tex, true, "Vector", [3]float64{})
		colour, alpha := f.socket(b, tex, false, "Color", [4]float64{}), f.socket(b, tex, false, "Alpha", 0.0)
		tex.chain("inputs", uv)
		tex.chain("outputs", colour, alpha)
		links = append(links, f.link(b, tex, colour, shade, in["Base Color"]))
		if m.Blend || m.Cutout {
			links = append(links, f.link(b, tex, alpha, shade, in["Alpha"]))
		}
		nodes = append(nodes, tex)
	}
	t.chain("nodes", nodes...)
	t.chain("links", links...)
	return b
}

func (f *file) node(owner *block, name, kind string, id int, x, y float64) *block {
	n := f.data(owner, "bNode", 1)
	n.set("name", name)
	n.set("idname", kind)
	n.set("type", id)
	n.set("locx", x)
	n.set("locy", y)
	n.set("width", 140.0)
	n.set("height", 100.0)
	n.set("miniwidth", 42.0)
	n.set("color", 0.608, 0.608, 0.608)
	return n
}

func (f *file) socket(owner, node *block, in bool, name string, value any) *block {
	s := f.data(owner, "bNodeSocket", 1)
	s.set("name", name)
	s.set("identifier", name)
	if in {
		s.set("in_out", 1)
		s.set("limit", 1)
	} else {
		s.set("in_out", 2)
		s.set("limit", 4095)
	}
	switch v := value.(type) {
	case nil:
		s.set("type", 3)
		s.set("idname", "NodeSocketShader")
	case float64:
		d := f.data(owner, "bNodeSocketValueFloat", 1)
		d.set("value", v, 0.0, 1.0)
		if name == "IOR" || name == "Emission Strength" {
			d.set("max", 1000.0)
			s.set("idname", "NodeSocketFloat")
		} else {
			d.set("subtype", 15) // 0 to 1
			s.set("idname", "NodeSocketFloatFactor")
		}
		s.set("default_value", d)
	case [3]float64:
		d := f.data(owner, "bNodeSocketValueVector", 1)
		d.set("value", v[:])
		d.set("min", -10000.0, 10000.0)
		s.set("type", 1)
		s.set("idname", "NodeSocketVector")
		s.set("default_value", d)
	case [4]float64:
		d := f.data(owner, "bNodeSocketValueRGBA", 1)
		d.set("value", v[:])
		s.set("type", 2)
		s.set("idname", "NodeSocketColor")
		s.set("default_value", d)
	}
	return s
}

func (f *file) link(owner, a, from, b, to *block) *block {
	l := f.data(owner, "bNodeLink", 1)
	l.set("fromnode", a)
	l.set("fromsock", from)
	l.set("tonode", b)
	l.set("tosock", to)
	l.set("flag", 1)
	to.set("link", l)
	return l
}

type mat3 [3][3]float64 // columns

func (m mat3) mul(o mat3) (r mat3) {
	for c := range 3 {
		for k := range 3 {
			for i := range 3 {
				r[c][i] += m[k][i] * o[c][k]
			}
		}
	}
	return
}

func (m mat3) flip() (r mat3) {
	for c := range 3 {
		for i := range 3 {
			r[c][i] = m[i][c]
		}
	}
	return
}

func (m mat3) dir(v [3]float64) (r [3]float64) {
	for k := range 3 {
		for i := range 3 {
			r[i] += m[k][i] * v[k]
		}
	}
	return
}

// turn takes the scale out of a bone's matrix.
func turn(w sm4.Mat) (r mat3) {
	for c := range 3 {
		for i := range 3 {
			r[c][i] = w[i][c]
		}
	}
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	unit := func(a [3]float64) [3]float64 {
		n := math.Sqrt(dot(a, a))
		if n < 1e-9 {
			return a
		}
		return [3]float64{a[0] / n, a[1] / n, a[2] / n}
	}
	r[1] = unit(r[1])
	k := dot(r[0], r[1])
	for i := range 3 {
		r[0][i] -= k * r[1][i]
	}
	r[0] = unit(r[0])
	x, y := r[0], r[1]
	r[2] = [3]float64{x[1]*y[2] - x[2]*y[1], x[2]*y[0] - x[0]*y[2], x[0]*y[1] - x[1]*y[0]}
	if dot(r[1], r[1]) < 0.5 || dot(r[0], r[0]) < 0.5 {
		return mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	return
}

// roll is the angle Blender keeps for a bone next to its head and tail: how far it
// is turned from the plainest rotation that brings Y to where the bone points.
func roll(m mat3) float64 {
	x, y, z := m[1][0], m[1][1], m[1][2]
	r := mat3{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	theta, flat := 1+y, x*x+z*z
	if theta > 6.1e-3 || flat > 2.5e-4*2.5e-4 {
		if theta <= 6.1e-3 {
			theta = flat*0.5 + flat*flat*0.125
		}
		r = mat3{{1 - x*x/theta, -x, -x * z / theta}, {x, y, z}, {-x * z / theta, -z, 1 - z*z/theta}}
	}
	d := r.flip().mul(m)
	return math.Atan2(d[2][0], d[2][2])
}

func (f *file) armature(name string, bones []sm4.Bone) *block {
	a := f.id("AR", "bArmature", name)
	a.set("drawtype", stick)
	a.set("layer", 1)
	a.set("layer_used", 1)
	a.set("flag", 1<<5) // one colour per bone
	list := make([]*block, len(bones))
	kids := map[int][]int{}
	for i, b := range bones {
		list[i] = f.data(a, "Bone", 1)
		kids[b.Parent] = append(kids[b.Parent], i)
	}
	at := func(i int) [3]float64 {
		w := bones[i].World
		return [3]float64{w[0][3], w[1][3], w[2][3]}
	}
	var walk func(i int, tail [3]float64, up mat3, length float64)
	walk = func(i int, tail [3]float64, up mat3, length float64) {
		b, q := list[i], bones[i]
		head, m := at(i), turn(q.World)
		far := 0.0
		for _, k := range kids[i] {
			h := at(k)
			far = max(far, math.Hypot(math.Hypot(h[0]-head[0], h[1]-head[1]), h[2]-head[2]))
		}
		if far > 0.05 {
			length = min(far, 2)
		} else {
			length = max(0.15, length/2)
		}
		end := head
		for k := range 3 {
			end[k] += m[1][k] * length
		}
		back := up.flip()
		in := back.mul(m)
		h := back.dir([3]float64{head[0] - tail[0], head[1] - tail[1], head[2] - tail[2]})
		b.set("name", q.Name)
		if q.Parent >= 0 {
			b.set("parent", list[q.Parent])
		}
		b.set("roll", roll(in))
		b.set("head", h[:])
		b.set("tail", h[0]+in[1][0]*length, h[1]+in[1][1]*length, h[2]+in[1][2]*length)
		b.set("bone_mat", in[0][:], in[1][:], in[2][:])
		b.set("arm_head", head[:])
		b.set("arm_tail", end[:])
		b.set("arm_mat", in4(m[0], 0), in4(m[1], 0), in4(m[2], 0), in4(head, 1))
		b.set("arm_roll", roll(m))
		b.set("length", length)
		b.set("dist", 0.25)
		b.set("weight", 1.0)
		b.set("xwidth", 0.1)
		b.set("zwidth", 0.1)
		b.set("ease1", 1.0)
		b.set("ease2", 1.0)
		b.set("rad_head", 0.1)
		b.set("rad_tail", 0.05)
		for _, s := range []string{"scale_in_x", "scale_in_y", "scale_out_x", "scale_out_y"} {
			b.set(s, 1.0)
		}
		b.set("size", 1.0, 1.0, 1.0)
		b.set("layer", 1)
		b.set("segments", 1)
		var below []*block
		for _, k := range kids[i] {
			below = append(below, list[k])
		}
		b.chain("childbase", below...)
		for _, k := range kids[i] {
			walk(k, end, m, length)
		}
	}
	var top []*block
	for _, i := range kids[-1] {
		top = append(top, list[i])
	}
	a.chain("bonebase", top...)
	for _, i := range kids[-1] {
		walk(i, [3]float64{}, mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, 1)
	}
	return a
}

func in4(v [3]float64, w float64) []float64 { return []float64{v[0], v[1], v[2], w} }

func (f *file) mesh(m Mesh, bones []sm4.Bone, rig, material *block) *block {
	type key struct {
		p [3]int
		n [3]int
		w string
	}
	index := map[key]int{}
	where := make([]int, len(m.Verts))
	var verts []sm4.Vertex
	for i, v := range m.Verts {
		k := key{w: fmt.Sprint(v.Weights)}
		for j := range 3 {
			k.p[j], k.n[j] = int(math.Round(v.P[j]*1e4)), int(math.Round(v.N[j]*50))
		}
		if _, ok := index[k]; !ok {
			index[k] = len(verts)
			verts = append(verts, v)
		}
		where[i] = index[k]
	}
	type edge [2]int
	edges := map[edge]int{}
	var pairs []edge
	var loops [][2]int
	var uvs [][2]float64
	faces := map[[3]int]bool{}
	for _, t := range m.Tris {
		a, b, c := where[t[0]], where[t[1]], where[t[2]]
		if a == b || b == c || a == c {
			continue
		}
		k := [3]int{a, b, c}
		slices.Sort(k[:])
		if faces[k] { // the back of another face, which can't share its corners
			a, b, c = len(verts), len(verts)+1, len(verts)+2
			verts = append(verts, m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]])
		}
		faces[k] = true
		for i, v := range [3]int{a, b, c} {
			o := [3]int{b, c, a}[i]
			e := edge{min(v, o), max(v, o)}
			if _, ok := edges[e]; !ok {
				edges[e] = len(pairs)
				pairs = append(pairs, e)
			}
			loops = append(loops, [2]int{v, edges[e]})
			uvs = append(uvs, m.Verts[t[i]].UV)
		}
	}

	b := f.id("ME", "Mesh", m.Name)
	vs := f.data(b, "MVert", len(verts))
	ds := f.data(b, "MDeformVert", len(verts))
	groups := map[int]int{}
	var used []int
	for i, v := range verts {
		vs.setAt(i, "co", v.P[:])
		vs.setAt(i, "no", int(v.N[0]*32767), int(v.N[1]*32767), int(v.N[2]*32767))
		var list []sm4.Weight
		for _, w := range v.Weights {
			if w.W > 0 {
				list = append(list, w)
			}
		}
		if len(list) == 0 {
			continue
		}
		ws := f.data(b, "MDeformWeight", len(list))
		for j, w := range list {
			if _, ok := groups[w.Bone]; !ok {
				groups[w.Bone] = len(used)
				used = append(used, w.Bone)
			}
			ws.setAt(j, "def_nr", groups[w.Bone])
			ws.setAt(j, "weight", w.W)
		}
		ds.setAt(i, "dw", ws)
		ds.setAt(i, "totweight", len(list))
	}
	es := f.data(b, "MEdge", len(pairs))
	for i, e := range pairs {
		es.setAt(i, "v1", e[0])
		es.setAt(i, "v2", e[1])
		es.setAt(i, "flag", 2|32)
	}
	count := len(loops) / 3
	ps := f.data(b, "MPoly", count)
	for i := range count {
		ps.setAt(i, "loopstart", 3*i)
		ps.setAt(i, "totloop", 3)
		ps.setAt(i, "flag", 1) // smooth
	}
	ls, us := f.data(b, "MLoop", len(loops)), f.data(b, "MLoopUV", len(loops))
	for i, l := range loops {
		ls.setAt(i, "v", l[0])
		ls.setAt(i, "e", l[1])
		us.setAt(i, "uv", uvs[i][0], 1-uvs[i][1])
	}
	layers := func(name string, list ...*block) {
		c := f.data(b, "CustomDataLayer", len(list))
		for i, q := range list {
			kind := map[*block]int{vs: layerVert, ds: layerDeform, es: layerEdge, ps: layerPoly, ls: layerLoop, us: layerUV}[q]
			c.setAt(i, "type", kind)
			c.setAt(i, "data", q)
			if kind == layerUV {
				c.setAt(i, "name", "UVMap")
			}
		}
		b.set(name+".layers", c)
		b.set(name+".totlayer", len(list))
		b.set(name+".maxlayer", len(list))
	}
	layers("vdata", vs, ds)
	layers("edata", es)
	layers("pdata", ps)
	layers("ldata", ls, us)
	b.set("mvert", vs)
	b.set("dvert", ds)
	b.set("medge", es)
	b.set("mpoly", ps)
	b.set("mloop", ls)
	b.set("mloopuv", us)
	b.set("totvert", len(verts))
	b.set("totedge", len(pairs))
	b.set("totpoly", count)
	b.set("totloop", len(loops))
	b.set("size", 1.0, 1.0, 1.0)
	b.set("smoothresh", math.Pi)
	b.set("mat", f.pointers(b, material))
	b.set("totcol", 1)

	o := f.object(m.Name, typeMesh, b)
	o.set("parent", rig)
	o.set("mat", f.raw(o, make([]byte, 8)))
	o.set("matbits", f.raw(o, make([]byte, 1)))
	o.set("totcol", 1)
	o.set("actcol", 1)
	if !m.Shown {
		o.set("restrictflag", hidden)
	}
	var defs []*block
	for _, i := range used {
		d := f.data(o, "bDeformGroup", 1)
		d.set("name", bones[i].Name)
		defs = append(defs, d)
	}
	o.chain("defbase", defs...)
	o.set("actdef", 1)
	mod := f.data(o, "ArmatureModifierData", 1)
	mod.set("modifier.type", modArmature)
	mod.set("modifier.mode", 1|2|4)
	mod.set("modifier.name", "Armature")
	mod.set("deformflag", 1)
	mod.set("object", rig)
	o.chain("modifiers", mod)
	if m.Bone != "" {
		top, p := f.data(o, "IDProperty", 1), f.data(o, "IDProperty", 1)
		text := f.raw(o, append([]byte(m.Bone), 0))
		p.set("name", "visibility_bone")
		p.set("data.pointer", text)
		p.set("len", len(m.Bone)+1)
		p.set("totallen", len(m.Bone)+1)
		top.set("type", 6)
		top.set("len", 1)
		top.chain("data.group", p)
		o.set("id.properties", top)
	}
	return o
}

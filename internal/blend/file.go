// Package blend writes .blend files.
package blend

import (
	"encoding/binary"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var le = binary.LittleEndian

// A .blend describes its own structs, so only the fields that are used are here.
// They are the ones of Blender 2.93, which later versions update when they open it.
// The first struct has to be Link.
const layout = `
Link: Link *next, Link *prev
ListBase: void *first, void *last
ID: void *next, void *prev, ID *newid, Library *lib, AssetMetaData *asset_data, char name[66], short flag, int tag, int us, int icon_id, int recalc, int recalc_up_to_undo_push, int recalc_after_undo_push, int session_uuid, IDProperty *properties, IDOverrideLibrary *override_library, ID *orig_id, void *py_instance
Library: ID id, void *filedata, char name[1024], char filepath[1024], Library *parent, PackedFile *packedfile, int temp_index, short versionfile, short subversionfile
FileGlobal: char subvstr[4], short subversion, short minversion, short minsubversion, bScreen *curscreen, Scene *curscene, ViewLayer *cur_view_layer, int fileflags, int globalf, char filename[1024]
IDPropertyData: void *pointer, ListBase group, int val, int val2
IDProperty: IDProperty *next, IDProperty *prev, char type, char subtype, short flag, char name[64], IDPropertyData data, int len, int totallen
ColorManagedViewSettings: int flag, char look[64], char view_transform[64], float exposure, float gamma, CurveMapping *curve_mapping
ColorManagedDisplaySettings: char display_device[64]
ColorManagedColorspaceSettings: char name[64]
ImageFormatData: char imtype, char depth, char planes, char flag, char quality, char compress, ColorManagedViewSettings view_settings, ColorManagedDisplaySettings display_settings
rctf: float xmin, float xmax, float ymin, float ymax
RenderData: ImageFormatData im_format, int cfra, int sfra, int efra, int images, int framapto, float framelen, short size, int xsch, int ysch, int mode, short threads, short frs_sec, float dither_intensity, rctf border, float xasp, float yasp, float frs_sec_base, float gauss, char pic[1024], char engine[32], short preview_pixel_size
UnitSettings: float scale_length, char system, char system_rotation, short flag
View3DCursor: float location[3], float rotation_quaternion[4], float rotation_euler[3], float rotation_axis[3], float rotation_angle, short rotation_mode
View3DShading: char type, char prev_type, char prev_type_wire, char color_type, short flag, char light, char background_type, char cavity_type, char wire_color_type, char studio_light[256], char lookdev_light[256], char matcap[256], float shadow_intensity, float single_color[3], float studiolight_rot_z, float studiolight_background, float studiolight_intensity, float studiolight_blur, float object_outline_color[3], float xray_alpha, float xray_alpha_wire, float cavity_valley_factor, float cavity_ridge_factor, float background_color[3], float curvature_ridge_factor, float curvature_valley_factor
SceneDisplay: float light_direction[3], float shadow_shift, float shadow_focus, float matcap_ssao_distance, float matcap_ssao_attenuation, int matcap_ssao_samples, char viewport_aa, char render_aa, View3DShading shading
SceneEEVEE: int flag, int gi_diffuse_bounces, int gi_cubemap_resolution, int gi_visibility_resolution, float gi_irradiance_smoothing, float gi_glossy_clamp, float gi_filter_quality, float gi_cubemap_draw_size, float gi_irradiance_draw_size, int taa_samples, int taa_render_samples, int sss_samples, float sss_jitter_threshold, float ssr_quality, float ssr_max_roughness, float ssr_thickness, float ssr_border_fade, float ssr_firefly_fac, float volumetric_start, float volumetric_end, int volumetric_tile_size, int volumetric_samples, float volumetric_sample_distribution, float volumetric_light_clamp, int volumetric_shadow_samples, float gtao_distance, float gtao_factor, float gtao_quality, float bokeh_max_size, float bokeh_threshold, float overscan, float light_threshold, int motion_blur_samples, int motion_blur_max, int motion_blur_steps, float motion_blur_shutter, float motion_blur_depth_scale, int shadow_method, int shadow_cube_size, int shadow_cascade_size
PhysicsSettings: float gravity[3], int flag
AudioData: int mixrate, float main, float speed_of_sound, float doppler_factor, int distance_model, short flag, float volume
UnifiedPaintSettings: int size, float unprojected_radius, float alpha, float weight, float rgb[3], float secondary_rgb[3], int flag
ToolSettings: float vgroup_weight, float uvcalc_margin, UnifiedPaintSettings unified_paint_settings, float doublimit, char selectmode, char uv_selectmode, short proportional_edit, float proportional_size
Scene: ID id, AnimData *adt, Object *camera, World *world, ListBase base, View3DCursor cursor, ToolSettings *toolsettings, RenderData r, AudioData audio, UnitSettings unit, PhysicsSettings physics_settings, ColorManagedViewSettings view_settings, ColorManagedDisplaySettings display_settings, ColorManagedColorspaceSettings sequencer_colorspace_settings, ListBase view_layers, Collection *master_collection, SceneDisplay display, SceneEEVEE eevee
ViewLayer: ViewLayer *next, ViewLayer *prev, char name[64], short flag, ListBase object_bases, Base *basact, ListBase layer_collections, LayerCollection *active_collection, int layflag, int passflag, float pass_alpha_threshold
LayerCollection: LayerCollection *next, LayerCollection *prev, Collection *collection, short flag, short runtime_flag, ListBase layer_collections
Collection: ID id, ListBase gobject, ListBase children, int layer, float dupli_ofs[3], short flag, short color_tag
CollectionObject: CollectionObject *next, CollectionObject *prev, Object *ob
CollectionChild: CollectionChild *next, CollectionChild *prev, Collection *collection
Object: ID id, AnimData *adt, short type, short partype, Object *parent, bPose *pose, void *data, ListBase defbase, ListBase modifiers, Material **mat, char *matbits, int totcol, int actcol, float loc[3], float dloc[3], float size[3], float dsize[3], float dscale[3], float rot[3], float drot[3], float quat[4], float dquat[4], float rotAxis[3], float drotAxis[3], float rotAngle, float drotAngle, float parentinv[4][4], float constinv[4][4], int lay, short flag, short transflag, short trackflag, short upflag, short rotmode, short dtx, char dt, char empty_drawtype, float empty_drawsize, short actdef, float col[4], short restrictflag
bDeformGroup: bDeformGroup *next, bDeformGroup *prev, char name[64], char flag
ModifierData: ModifierData *next, ModifierData *prev, int type, int mode, short flag, short ui_expand_flag, char name[64], char *error
ArmatureModifierData: ModifierData modifier, short deformflag, short multi, Object *object, void *prevCos, char defgrp_name[64]
CustomDataLayer: int type, int offset, int flag, int active, int active_rnd, int active_clone, int active_mask, int uid, char name[64], void *data
CustomData: CustomDataLayer *layers, int typemap[51], int totlayer, int maxlayer, int totsize, BLI_mempool *pool, CustomDataExternal *external
MVert: float co[3], short no[3], char flag, char bweight
MEdge: int v1, int v2, char crease, char bweight, short flag
MPoly: int loopstart, int totloop, short mat_nr, char flag, char _pad
MLoop: int v, int e
MLoopUV: float uv[2], int flag
MDeformWeight: int def_nr, float weight
MDeformVert: MDeformWeight *dw, int totweight, int flag
Mesh: ID id, AnimData *adt, Key *key, Material **mat, MPoly *mpoly, MLoop *mloop, MLoopUV *mloopuv, MVert *mvert, MEdge *medge, MDeformVert *dvert, CustomData vdata, CustomData edata, CustomData fdata, CustomData pdata, CustomData ldata, int totvert, int totedge, int totface, int totpoly, int totloop, int act_face, float loc[3], float size[3], short texflag, short flag, float smoothresh, char cd_flag, char subdiv, char subdivr, char subsurftype, short totcol
bPose: ListBase chanbase, short flag
Bone: Bone *next, Bone *prev, IDProperty *prop, Bone *parent, ListBase childbase, char name[64], float roll, float head[3], float tail[3], float bone_mat[3][3], int flag, char inherit_scale_mode, float arm_head[3], float arm_tail[3], float arm_mat[4][4], float arm_roll, float dist, float weight, float xwidth, float length, float zwidth, float ease1, float ease2, float rad_head, float rad_tail, float roll1, float roll2, float curveInX, float curveInY, float curveOutX, float curveOutY, float scale_in_x, float scale_in_y, float scale_out_x, float scale_out_y, float size[3], int layer, short segments
bArmature: ID id, AnimData *adt, ListBase bonebase, Bone *act_bone, int flag, int drawtype, int layer, int layer_used, int layer_protected
PackedFile: int size, int seek, void *data
ImagePackedFile: ImagePackedFile *next, ImagePackedFile *prev, PackedFile *packedfile, char filepath[1024]
ImageTile: ImageTile *next, ImageTile *prev, int tile_number, char label[64]
Image: ID id, AnimData *adt, char name[1024], int flag, short source, short type, int lastframe, PackedFile *packedfile, ListBase packedfiles, int gen_x, int gen_y, float aspx, float aspy, ColorManagedColorspaceSettings colorspace_settings, char alpha_mode, int active_tile_index, ListBase tiles
ImageUser: Scene *scene, int framenr, int frames, int offset, int sfra, short flag
CBData: float r, float g, float b, float a, float pos, int cur
ColorBand: short tot, short cur, char ipotype, char ipotype_hue, char color_mode, CBData data[32]
TexMapping: float loc[3], float rot[3], float size[3], int flag, char projx, char projy, char projz, char mapping, int type, float mat[4][4], float min[3], float max[3], Object *ob
ColorMapping: ColorBand coba, float bright, float contrast, float saturation, int flag, float blend_color[3], float blend_factor, int blend_type
NodeTexBase: TexMapping tex_mapping, ColorMapping color_mapping
NodeTexImage: NodeTexBase base, ImageUser iuser, int color_space, int projection, float projection_blend, int interpolation, int extension
bNodeSocketValueFloat: int subtype, float value, float min, float max
bNodeSocketValueVector: int subtype, float value[3], float min, float max
bNodeSocketValueRGBA: float value[4]
bNodeStack: float vec[4], float min, float max, void *data, short hasinput, short hasoutput, short datatype, short sockettype
bNodeSocket: bNodeSocket *next, bNodeSocket *prev, IDProperty *prop, char identifier[64], char name[64], void *storage, short type, short flag, short limit, short in_out, char idname[64], void *default_value, bNodeLink *link, bNodeStack ns
bNode: bNode *next, bNode *prev, IDProperty *prop, char name[64], int flag, char idname[64], short type, short custom1, short custom2, float custom3, float custom4, ListBase inputs, ListBase outputs, bNode *parent, ID *id, void *storage, float locx, float locy, float width, float height, float miniwidth, char label[64], float color[3]
bNodeLink: bNodeLink *next, bNodeLink *prev, bNode *fromnode, bNode *tonode, bNodeSocket *fromsock, bNodeSocket *tosock, int flag
bNodeTree: ID id, AnimData *adt, char idname[64], ListBase nodes, ListBase links, int type, int flag, int chunksize
Material: ID id, AnimData *adt, short flag, float r, float g, float b, float a, float specr, float specg, float specb, float spec, float roughness, float metallic, char use_nodes, char pr_type, short pr_texture, short pr_flag, short index, bNodeTree *nodetree, float alpha_threshold, float refract_depth, char blend_method, char blend_shadow, char blend_flag
`

type field struct {
	kind, name string
	at, size   int
	decl       string
}

type shape struct {
	name   string
	index  int
	size   int
	fields []field
}

var (
	shapes = map[string]*shape{}
	order  []*shape
	sizes  = map[string]int{"char": 1, "short": 2, "int": 4, "float": 4, "void": 0}
	dims   = regexp.MustCompile(`\[(\d+)\]`)
)

func init() {
	for _, line := range strings.Split(strings.TrimSpace(layout), "\n") {
		name, list, _ := strings.Cut(line, ": ")
		s := &shape{name: name, index: len(order)}
		pad := func(n int) {
			for ; s.size%n != 0; s.size++ {
				s.fields = append(s.fields, field{"char", "", s.size, 1, fmt.Sprintf("_fill%d", s.size)})
			}
		}
		for _, d := range strings.Split(list, ", ") {
			kind, decl, _ := strings.Cut(d, " ")
			n, step := sizes[kind], 8
			if decl[0] == '*' {
				n = 8
			} else if n < 8 {
				step = max(n, 1)
			}
			for _, m := range dims.FindAllStringSubmatch(decl, -1) {
				k, _ := strconv.Atoi(m[1])
				n *= k
			}
			pad(step)
			s.fields = append(s.fields, field{kind, strings.TrimLeft(dims.ReplaceAllString(decl, ""), "*"), s.size, n, decl})
			s.size += n
		}
		pad(8)
		if name == "MEdge" || name == "MPoly" || name == "MLoopUV" {
			// arrays of these are read as they are
			for s.size > 12 {
				s.size--
				s.fields = s.fields[:len(s.fields)-1]
			}
		}
		shapes[name], sizes[name] = s, s.size
		order = append(order, s)
	}
}

type block struct {
	code  string
	shape *shape // nil: plain bytes
	n     int
	at    uint64
	data  []byte
	under []*block
}

type file struct {
	blocks []*block
	next   uint64
}

func (f *file) make(code, kind string, n int) *block {
	s := shapes[kind]
	b := &block{code: code, shape: s, n: n}
	b.data = make([]byte, n*s.size)
	f.place(b)
	return b
}

func (f *file) place(b *block) {
	if f.next == 0 {
		f.next = 0x10000
	}
	b.at = f.next
	f.next += uint64(len(b.data)+0x1F) &^ 0xF
}

// id starts something with a name of its own. What belongs to it has to follow it in the file.
func (f *file) id(code, kind, name string) *block {
	b := f.make(code, kind, 1)
	b.set("id.name", code+name)
	b.set("id.us", 1)
	f.blocks = append(f.blocks, b)
	return b
}

func (f *file) data(owner *block, kind string, n int) *block {
	b := f.make("DATA", kind, n)
	owner.under = append(owner.under, b)
	return b
}

func (f *file) raw(owner *block, d []byte) *block {
	b := &block{code: "DATA", n: 1, data: append(d, make([]byte, -len(d)&3)...)}
	f.place(b)
	owner.under = append(owner.under, b)
	return b
}

func (f *file) pointers(owner *block, list ...*block) *block {
	var d []byte
	for _, b := range list {
		d = le.AppendUint64(d, b.at)
	}
	return f.raw(owner, d)
}

// set fills a field, and the ones after it when there are more values than it holds.
func (b *block) set(name string, v ...any) { b.setAt(0, name, v...) }

func (b *block) setAt(i int, name string, v ...any) {
	s, at := b.shape, i*b.shape.size
	var g field
	for _, part := range strings.Split(name, ".") {
		found := false
		for _, q := range s.fields {
			if q.name == part {
				g, found = q, true
			}
		}
		if !found {
			panic("no " + name + " in " + b.shape.name)
		}
		at += g.at
		if shapes[g.kind] != nil {
			s = shapes[g.kind]
		}
	}
	d := b.data[at : (i+1)*b.shape.size]
	for _, x := range v {
		switch x := x.(type) {
		case string:
			copy(d[:g.size-1], x)
		case *block:
			if x != nil {
				le.PutUint64(d, x.at)
			}
			d = d[8:]
		case float64:
			le.PutUint32(d, math.Float32bits(float32(x)))
			d = d[4:]
		case int:
			switch sizes[g.kind] {
			case 1:
				d[0] = uint8(x)
				d = d[1:]
			case 2:
				le.PutUint16(d, uint16(x))
				d = d[2:]
			default:
				le.PutUint32(d, uint32(x))
				d = d[4:]
			}
		case []float64:
			for _, y := range x {
				le.PutUint32(d, math.Float32bits(float32(y)))
				d = d[4:]
			}
		}
	}
}

// chain links the blocks to each other and hangs them on a ListBase.
func (b *block) chain(name string, list ...*block) {
	if len(list) == 0 {
		return
	}
	b.set(name, list[0], list[len(list)-1])
	for i, q := range list { // next and prev are always the first two fields
		if i > 0 {
			le.PutUint64(q.data[8:], list[i-1].at)
		}
		if i < len(list)-1 {
			le.PutUint64(q.data, list[i+1].at)
		}
	}
}

func (f *file) bytes() []byte {
	out := []byte("BLENDER-v293")
	put := func(code string, index, n int, at uint64, d []byte) {
		out = append(out, (code + "\x00\x00")[:4]...)
		out = le.AppendUint32(out, uint32(len(d)))
		out = le.AppendUint64(out, at)
		out = le.AppendUint32(out, uint32(index))
		out = le.AppendUint32(out, uint32(n))
		out = append(out, d...)
	}
	write := func(b *block) {
		i := 0
		if b.shape != nil {
			i = b.shape.index
		}
		put(b.code, i, b.n, b.at, b.data)
	}
	for _, b := range f.blocks {
		write(b)
		for _, q := range b.under {
			write(q)
		}
	}
	put("DNA1", 0, 1, 8, dna())
	put("ENDB", 0, 0, 0, nil)
	return out
}

func dna() []byte {
	var names, types []string
	index := map[string]int{}
	at := func(list *[]string, group, s string) int {
		k := group + s
		if _, ok := index[k]; !ok {
			index[k] = len(*list)
			*list = append(*list, s)
		}
		return index[k]
	}
	kind := func(s string) int { return at(&types, "t ", s) }
	for _, t := range []string{"char", "short", "int", "float", "void"} {
		kind(t)
	}
	var body []byte
	for _, s := range order {
		body = le.AppendUint16(body, uint16(kind(s.name)))
		body = le.AppendUint16(body, uint16(len(s.fields)))
		for _, q := range s.fields {
			body = le.AppendUint16(body, uint16(kind(q.kind)))
			body = le.AppendUint16(body, uint16(at(&names, "n ", q.decl)))
		}
	}
	out := []byte("SDNA")
	pad := func() {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	text := func(tag string, list []string) {
		out = append(out, tag...)
		out = le.AppendUint32(out, uint32(len(list)))
		for _, s := range list {
			out = append(append(out, s...), 0)
		}
		pad()
	}
	text("NAME", names)
	text("TYPE", types)
	out = append(out, "TLEN"...)
	for _, t := range types {
		out = le.AppendUint16(out, uint16(sizes[t]))
	}
	pad()
	out = append(out, "STRC"...)
	out = le.AppendUint32(out, uint32(len(order)))
	return append(out, body...)
}

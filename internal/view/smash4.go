package view

import (
	"image"
	"math"
	"strings"

	"smash4-porter/internal/sm4"
)

// Smash4 follows the material formulas in Smash Forge's SmashShader.frag.
type Smash4 struct{ *sm4.Lights }

type Material struct {
	normal, ao, ramp *image.NRGBA

	unlit, cube, eye, soft, bright, diffuseAO, shiny, painted bool

	diffuse, minGain, specular, fresnel, reflect [4]float64
	specParams, fresParams, softParams           [4]float64
}

func NewMaterial(m *sm4.Mesh, textures map[uint32]*image.NRGBA) *Material {
	flag := func(b uint32) bool { return m.Flags&b != 0 }
	get := func(name string, def [4]float64) [4]float64 {
		if v, ok := m.Props["NU_"+name]; ok {
			return v
		}
		return def
	}
	has := func(name string) bool { _, ok := m.Props["NU_"+name]; return ok }
	one, zero := [4]float64{1, 1, 1, 1}, [4]float64{}
	kind := m.Flags >> 16 & 0xFF
	q := &Material{
		unlit:     m.Flags&0x0F000000 < 0x04000000,
		eye:       kind == 0xE1,
		soft:      has("softLightingParams") || has("customSoftLightParams"),
		bright:    kind == 0x81,
		diffuseAO: m.Flags&0xD0090000 == 0xD0090000 || m.Flags&0x90005000 == 0x90005000,
		shiny:     has("specularParams"),
		painted:   strings.Contains("\x94\x9A\x9C\xA2\xA4\xB0", string([]byte{byte(m.Flags >> 24)})),
		diffuse:   get("diffuseColor", one), minGain: get("aoMinGain", zero), specular: get("specularColor", zero),
		fresnel: get("fresnelColor", zero), reflect: get("reflectionColor", zero),
		specParams: get("specularParams", zero), fresParams: get("fresnelParams", zero),
		softParams: get("softLightingParams", get("customSoftLightParams", zero)),
	}
	const diffuse, normal, ramp, stage, sphere, dummy = 1, 2, 4, 8, 16, 32
	b3 := m.Flags >> 8 & 0xFF
	third := b3&0x91 == 0x91 || b3&0x96 == 0x96 || b3&0x99 == 0x99
	at := 0
	next := func(on bool) *image.NRGBA {
		if !on || at >= len(m.Maps) {
			return nil
		}
		at++
		return textures[m.Maps[at-1]]
	}
	next(flag(diffuse))
	next(flag(sphere))
	next(flag(ramp) && !flag(normal) && (flag(dummy) || third))
	next(third)
	q.cube = flag(stage) && flag(dummy)
	next(q.cube)
	next(flag(ramp) && !flag(dummy) && !flag(sphere))
	q.ao = next(flag(stage) && !flag(dummy))
	q.normal = next(flag(normal))
	q.ramp = next(flag(ramp) && flag(dummy))
	if q.soft {
		q.specular[3] = max(1, q.specular[3])
	}
	return q
}

var linear, display [4097]float64

func init() {
	for i := range linear {
		linear[i] = math.Pow(float64(i)/4096, 2.2)
		display[i] = math.Pow(float64(i)/4096, 1/2.2)
	}
}

func table(t *[4097]float64, v float64) float64 {
	return t[int(max(0, min(1, v))*4096)]
}

func luminance(c [3]float64) float64 { return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] }

func (l Smash4) perPixel() bool                 { return true }
func (l Smash4) vertex(_ [3]float64) [3]float64 { return [3]float64{} }

func (l Smash4) pixel(m *Mesh, tex [4]float64, p *point) (out [3]float64) {
	q := m.Smash4
	n := unit(p.n)
	ao := 1.0
	if q.normal != nil {
		s := sample(q.normal, p.uv, m.Wrap)
		x, y, z := s[0]/127.5-1, s[1]/127.5-1, s[2]/127.5-1
		for k := range n {
			n[k] = p.t[k]*x + p.b[k]*y + n[k]*z
		}
		n = unit(n)
		ao = s[3] / 255
	}
	var base [3]float64
	for k := range base {
		base[k] = tex[k] / 255
	}
	if q.ao != nil {
		s := sample(q.ao, p.uv2, [2]uint8{1, 1})
		for k := range base {
			base[k] *= s[k] / 255
		}
	}
	shade := ao
	if q.diffuseAO {
		shade = luminance(base)
	}
	if q.diffuseAO {
		shade = min(1, shade)
	} else {
		shade = min(1, shade+q.minGain[3])
	}
	for k := range base {
		base[k] = table(&linear, base[k])
	}

	var diffuse [3]float64
	lum := luminance(base)
	for k := range diffuse {
		diffuse[k] = base[k] * max(0, min(1, (1-q.minGain[k])*ao+q.minGain[k])) * q.diffuse[k]
	}
	facing := dot(l.Dir, n)
	switch {
	case q.soft:
		t := 1.0
		if q.softParams[2] > 0 {
			t = max(0, min(1, facing/q.softParams[2]))
			t *= t * (3 - 2*t)
		}
		ramp, dim := q.rampAt(t), max(0, 1-0.5*q.softParams[1])
		top := max(diffuse[0], diffuse[1], diffuse[2], 1e-6)
		for k := range diffuse {
			shadow := l.Ambient[k] * dim * (1 + (diffuse[k]/top-1)*max(0, min(0.5, q.softParams[0]-1)))
			diffuse[k] *= shadow + (l.Diffuse[k]*ramp[k]-shadow)*t
		}
	case !q.unlit:
		t := facing/2 + 0.5
		ramp := q.rampAt(t)
		for k := range diffuse {
			diffuse[k] *= l.Ambient[k] + (l.Diffuse[k]*ramp[k]-l.Ambient[k])*t
		}
	}
	if q.bright {
		for k := range diffuse {
			diffuse[k] *= 1.5
		}
	}

	// the camera looks down -Z
	half := unit([3]float64{l.SkyDir[0], l.SkyDir[1], l.SkyDir[2] + 1})
	spec := 0.0
	if q.shiny {
		spec = math.Pow(max(0, dot(half, n)), q.specParams[1])
	}
	rim := math.Pow(max(0, 1-max(0, n[2])), 2.75+q.fresParams[0])
	sky, ground := dot(n, l.SkyDir)/2+0.5, dot(n, l.GroundDir)/2+0.5
	var mirror [3]float64
	if q.cube && l.Cube[0] != nil {
		mirror = l.reflection([3]float64{2 * n[2] * n[0], 2 * n[2] * n[1], 2*n[2]*n[2] - 1})
	}
	top := max(diffuse[0], diffuse[1], diffuse[2], 1e-6)
	diffuseLum := luminance(diffuse)
	for k := range out {
		tint := func(amount float64) float64 { return 1 + (diffuse[k]/top-1)*min(1, amount) }
		v := max(0, diffuse[k])
		s := q.specular[k] * spec
		if q.eye {
			s *= base[k]
		}
		v += max(0, max(0, s-0.5*diffuseLum)*shade*tint(q.specular[3])*l.Specular[k])
		v += max(0, (l.Sky[k]*sky+l.Ground[k]*ground)*q.fresnel[k]*rim*shade*tint(q.fresnel[3]))
		if q.cube {
			r := max(0, mirror[k]*q.reflect[k]*tint(q.reflect[3])-0.5*lum) * shade * l.Reflect[k]
			v += math.Pow(r, 2.2)
		}
		out[k] = table(&display, v) * 255
		if q.painted {
			out[k] *= p.color[k]
		}
	}
	return
}

// The shared ramp every material ends with isn't a separate file, so it counts as white here.
func (q *Material) rampAt(t float64) (c [3]float64) {
	c = [3]float64{1, 1, 1}
	if q.ramp != nil {
		s := sample(q.ramp, [2]float64{1 - max(0.01, min(0.99, t)), 1 - max(0.01, min(0.99, t))}, [2]uint8{3, 3})
		for k := range c {
			c[k] += table(&linear, s[k]/255)
		}
	}
	return
}

func (l Smash4) reflection(r [3]float64) (c [3]float64) {
	x, y, z := math.Abs(r[0]), math.Abs(r[1]), math.Abs(r[2])
	var face int
	var u, v, major float64
	switch {
	case x >= y && x >= z:
		face, u, v, major = 0, -r[2], -r[1], x
		if r[0] < 0 {
			face, u = 1, r[2]
		}
	case y >= z:
		face, u, v, major = 2, r[0], r[2], y
		if r[1] < 0 {
			face, v = 3, -r[2]
		}
	default:
		face, u, v, major = 4, r[0], -r[1], z
		if r[2] < 0 {
			face, u = 5, -r[0]
		}
	}
	s := sample(l.Cube[face], [2]float64{(u/major + 1) / 2, (v/major + 1) / 2}, [2]uint8{3, 3})
	return [3]float64{s[0] / 255, s[1] / 255, s[2] / 255}
}

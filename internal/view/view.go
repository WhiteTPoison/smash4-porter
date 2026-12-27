// Package view is a small software renderer.
package view

import (
	"image"
	"math"
	"runtime"
	"sync"

	"smash4-porter/internal/sm4"
)

type Mesh struct {
	Object   string
	Verts    []sm4.Vertex
	Tris     [][3]int
	Tex      *image.NRGBA
	Wrap     [2]uint8
	Blend    bool
	Cutout   bool
	TwoSided bool
	Smash4   *Material
}

type Model struct {
	Rest   []sm4.Bone
	Meshes []Mesh
	inv    []sm4.Mat
}

type Camera struct {
	Yaw, Pitch, Dist float64
	Target           [3]float64
}

// Look is how one of the games lights a character. Directions are relative to the camera.
type Look interface {
	vertex(n [3]float64) [3]float64
	pixel(m *Mesh, tex [4]float64, p *point) [3]float64
	perPixel() bool
}

var back = [3]uint8{70, 74, 80}

type point struct {
	x, y, z, w float64
	uv, uv2    [2]float64
	light      [3]float64
	n, t, b    [3]float64
	color      [4]float64
}

func (m *Model) Draw(dst *image.RGBA, posed []sm4.Bone, shown func(object string) bool, c Camera, look Look) {
	if m.inv == nil {
		m.inv = make([]sm4.Mat, len(m.Rest))
		for i, b := range m.Rest {
			m.inv[i] = b.World.Inverse()
		}
	}
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = back[0], back[1], back[2], 255
	}
	skin := make([]sm4.Mat, len(m.Rest))
	for i := range skin {
		skin[i] = posed[i].World.Mul(m.inv[i])
	}
	cy, sy, cp, sp := math.Cos(c.Yaw), math.Sin(c.Yaw), math.Cos(c.Pitch), math.Sin(c.Pitch)
	turn := func(v [3]float64) [3]float64 {
		x, z := v[0]*cy-v[2]*sy, v[0]*sy+v[2]*cy
		return [3]float64{x, v[1]*cp - z*sp, v[1]*sp + z*cp}
	}
	focal := float64(h) * 1.6
	pts := make([][]point, len(m.Meshes))
	run := func(n int, f func(i int)) {
		var wg sync.WaitGroup
		next := make(chan int, n)
		for i := 0; i < n; i++ {
			next <- i
		}
		close(next)
		for k := 0; k < min(n, runtime.NumCPU()); k++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range next {
					f(i)
				}
			}()
		}
		wg.Wait()
	}
	run(len(m.Meshes), func(i int) {
		me := &m.Meshes[i]
		if !shown(me.Object) {
			return
		}
		out := make([]point, len(me.Verts))
		for j := range me.Verts {
			v := &me.Verts[j]
			var p, n, t, b [3]float64
			sum := 0.0
			for _, q := range v.Weights {
				add(&p, skin[q.Bone].Point(v.P), q.W)
				add(&n, skin[q.Bone].Dir(v.N), q.W)
				if look.perPixel() {
					add(&t, skin[q.Bone].Dir(v.T), q.W)
					add(&b, skin[q.Bone].Dir(v.B), q.W)
				}
				sum += q.W
			}
			for k := range p {
				p[k] = p[k]/sum - c.Target[k]
			}
			p, n = turn(p), unit(turn(n))
			z := c.Dist - p[2]
			o := point{x: float64(w)/2 + p[0]*focal/z, y: float64(h)/2 - p[1]*focal/z, z: z, w: 1 / z, uv: v.UV}
			if z < 0.1 {
				o.z = -1
			}
			if look.perPixel() {
				o.n, o.t, o.b, o.uv2, o.color = n, unit(turn(t)), unit(turn(b)), v.UV2, v.Color
			} else {
				o.light = look.vertex(n)
			}
			out[j] = o
		}
		pts[i] = out
	})
	depth := make([]float32, w*h)
	bands := min(16, h)
	run(bands, func(b int) {
		y0, y1 := h*b/bands, h*(b+1)/bands
		for pass := 0; pass < 2; pass++ {
			for i := range m.Meshes {
				me := &m.Meshes[i]
				if pts[i] == nil || me.Blend != (pass == 1) {
					continue
				}
				for _, t := range me.Tris {
					fill(dst, depth, w, y0, y1, me, look, &pts[i][t[0]], &pts[i][t[1]], &pts[i][t[2]])
				}
			}
		}
	})
}

func wrap(i, n int, mode uint8) int {
	switch mode {
	case 3:
		return max(0, min(n-1, i))
	case 2:
		i = ((i % (2 * n)) + 2*n) % (2 * n)
		if i >= n {
			i = 2*n - 1 - i
		}
		return i
	}
	return ((i % n) + n) % n
}

func sample(im *image.NRGBA, uv [2]float64, mode [2]uint8) (c [4]float64) {
	if im == nil {
		return [4]float64{190, 190, 190, 255}
	}
	u, v := uv[0], uv[1]
	w, h := im.Rect.Dx(), im.Rect.Dy()
	x, y := u*float64(w)-0.5, v*float64(h)-0.5
	fx, fy := math.Floor(x), math.Floor(y)
	a, b := x-fx, y-fy
	x0, x1 := wrap(int(fx), w, mode[0]), wrap(int(fx)+1, w, mode[0])
	y0, y1 := wrap(int(fy), h, mode[1]), wrap(int(fy)+1, h, mode[1])
	for _, s := range [4]struct {
		x, y int
		f    float64
	}{{x0, y0, (1 - a) * (1 - b)}, {x1, y0, a * (1 - b)}, {x0, y1, (1 - a) * b}, {x1, y1, a * b}} {
		p := im.Pix[s.y*im.Stride+4*s.x:]
		for k := range c {
			c[k] += float64(p[k]) * s.f
		}
	}
	return
}

func fill(dst *image.RGBA, depth []float32, w, y0, y1 int, m *Mesh, look Look, a, b, c *point) {
	if a.z < 0 || b.z < 0 || c.z < 0 {
		return
	}
	area := (b.x-a.x)*(c.y-a.y) - (c.x-a.x)*(b.y-a.y)
	if area == 0 || area > 0 && !m.TwoSided {
		return
	}
	lo, hi := max(y0, int(math.Ceil(min(a.y, b.y, c.y)-0.5))), min(y1-1, int(math.Floor(max(a.y, b.y, c.y)-0.5)))
	l, r := max(0, int(math.Ceil(min(a.x, b.x, c.x)-0.5))), min(w-1, int(math.Floor(max(a.x, b.x, c.x)-0.5)))
	for y := lo; y <= hi; y++ {
		py := float64(y) + 0.5
		for x := l; x <= r; x++ {
			px := float64(x) + 0.5
			f := ((b.x-px)*(c.y-py) - (c.x-px)*(b.y-py)) / area
			g := ((c.x-px)*(a.y-py) - (a.x-px)*(c.y-py)) / area
			e := 1 - f - g
			if f < 0 || g < 0 || e < 0 {
				continue
			}
			q := f*a.w + g*b.w + e*c.w
			at := y*w + x
			if float32(q) < depth[at]*0.99999 {
				continue
			}
			f, g, e = f*a.w/q, g*b.w/q, e*c.w/q
			var p point
			for k := range p.uv {
				p.uv[k] = f*a.uv[k] + g*b.uv[k] + e*c.uv[k]
			}
			t := sample(m.Tex, p.uv, m.Wrap)
			if m.Cutout && t[3] < 128 || m.Blend && t[3] < 4 {
				continue
			}
			for k := range p.light {
				p.light[k] = f*a.light[k] + g*b.light[k] + e*c.light[k]
			}
			if look.perPixel() {
				for k := range p.n {
					p.n[k] = f*a.n[k] + g*b.n[k] + e*c.n[k]
					p.t[k] = f*a.t[k] + g*b.t[k] + e*c.t[k]
					p.b[k] = f*a.b[k] + g*b.b[k] + e*c.b[k]
				}
				for k := range p.color {
					p.color[k] = f*a.color[k] + g*b.color[k] + e*c.color[k]
				}
				for k := range p.uv2 {
					p.uv2[k] = f*a.uv2[k] + g*b.uv2[k] + e*c.uv2[k]
				}
			}
			col := look.pixel(m, t, &p)
			o := dst.Pix[y*dst.Stride+4*x:]
			cover := 1.0
			if m.Blend {
				cover = t[3] / 255
				if look.perPixel() {
					cover *= max(0, min(1, p.color[3]))
				}
			}
			for i := range col {
				o[i] = uint8(min(255, col[i])*cover + float64(o[i])*(1-cover))
			}
			depth[at] = float32(q)
		}
	}
}

func add(a *[3]float64, b [3]float64, k float64) {
	for i := range a {
		a[i] += b[i] * k
	}
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func unit(a [3]float64) [3]float64 {
	l := math.Sqrt(dot(a, a))
	if l == 0 {
		return a
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func Side(yaw float64) (x, z float64) { return math.Cos(yaw), -math.Sin(yaw) }

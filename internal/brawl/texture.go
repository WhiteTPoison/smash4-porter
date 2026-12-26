package brawl

import (
	"image"
	"math"
)

func Texture(name string, im *image.NRGBA, smooth bool) (*Res, *image.NRGBA) {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	x := &buffer{}
	x.b = append(x.b, "TEX0"...)
	x.u32(0, 1, 0, 0x40)
	x.name(0, name)
	x.u32(0)
	x.u16(w, h)
	if smooth {
		x.u32(5)
	} else {
		x.u32(14)
	}
	x.u32(1, 0, 0)
	for len(x.b) < 0x40 {
		x.u32(0)
	}
	out := image.NewNRGBA(im.Rect)
	if smooth {
		for y := 0; y < h; y += 4 {
			for u := 0; u < w; u += 4 {
				for i := 0; i < 16; i++ {
					o := (y+i/4)*im.Stride + 4*(u+i%4)
					v, c := rgb5a3(im.Pix[o : o+4])
					x.u16(int(v))
					copy(out.Pix[o:], c[:])
				}
			}
		}
	} else {
		for y := 0; y < h; y += 8 {
			for u := 0; u < w; u += 8 {
				for i := 0; i < 4; i++ {
					x.block(im, out, u+4*(i&1), y+4*(i>>1))
				}
			}
		}
	}
	x.at(4, len(x.b))
	return &Res{Folder: TexturesF, Name: name, buffer: *x}, out
}

func rgb5a3(p []uint8) (uint16, [4]uint8) {
	q := func(v uint8, bits int) (uint16, uint8) {
		top := float64(int(1)<<bits - 1)
		n := math.Round(float64(v) / 255 * top)
		return uint16(n), uint8(math.Round(n / top * 255))
	}
	if p[3] >= 0xF0 {
		r, a := q(p[0], 5)
		g, b := q(p[1], 5)
		c, d := q(p[2], 5)
		return 0x8000 | r<<10 | g<<5 | c, [4]uint8{a, b, d, 255}
	}
	t, z := q(p[3], 3)
	r, a := q(p[0], 4)
	g, b := q(p[1], 4)
	c, d := q(p[2], 4)
	return t<<12 | r<<8 | g<<4 | c, [4]uint8{a, b, d, z}
}

// CMPR block, endpoints from the principal axis
func (x *buffer) block(im, out *image.NRGBA, u, v int) {
	var px [16][3]float64
	var solid [16]bool
	var mid [3]float64
	n := 0.0
	for i := range px {
		p := im.Pix[(v+i/4)*im.Stride+4*(u+i%4):]
		solid[i] = p[3] >= 128
		for k := range mid {
			px[i][k] = float64(p[k])
		}
		if solid[i] {
			n++
			for k := range mid {
				mid[k] += px[i][k]
			}
		}
	}
	for k := range mid {
		mid[k] /= max(1, n)
	}
	var cov [3][3]float64
	for i, p := range px {
		if solid[i] {
			for a := range cov {
				for b := range cov {
					cov[a][b] += (p[a] - mid[a]) * (p[b] - mid[b])
				}
			}
		}
	}
	dir := [3]float64{1, 1, 1}
	for t := 0; t < 6; t++ {
		var d [3]float64
		l := 0.0
		for a := range cov {
			for b := range cov {
				d[a] += cov[a][b] * dir[b]
			}
			l += d[a] * d[a]
		}
		if l < 1e-9 {
			break
		}
		for a := range d {
			dir[a] = d[a] / math.Sqrt(l)
		}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	l2 := dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2]
	for i, p := range px {
		if solid[i] {
			t := ((p[0]-mid[0])*dir[0] + (p[1]-mid[1])*dir[1] + (p[2]-mid[2])*dir[2]) / l2
			lo, hi = min(lo, t), max(hi, t)
		}
	}
	if n == 0 {
		lo, hi = 0, 0
	}
	in := (hi - lo) / 32
	pack := func(t float64) (uint16, [3]float64) {
		var c [3]float64
		for k := range c {
			c[k] = max(0, min(255, mid[k]+t*dir[k]))
		}
		r, g, b := int(math.Round(c[0]/255*31)), int(math.Round(c[1]/255*63)), int(math.Round(c[2]/255*31))
		return uint16(r<<11 | g<<5 | b), [3]float64{float64(r<<3 | r>>2), float64(g<<2 | g>>4), float64(b<<3 | b>>2)}
	}
	a, ca := pack(hi - in)
	b, cb := pack(lo + in)
	see := n < 16
	if a < b != see {
		a, b, ca, cb = b, a, cb, ca
	}
	pal := [4][3]float64{ca, cb}
	count := 4
	for k := range ca {
		if a > b {
			pal[2][k], pal[3][k] = math.Floor((5*ca[k]+3*cb[k])/8), math.Floor((3*ca[k]+5*cb[k])/8)
		} else {
			pal[2][k] = math.Floor((ca[k] + cb[k]) / 2)
			pal[3][k] = pal[2][k]
			count = 3
		}
	}
	bits := 0
	for i, p := range px {
		best, at := math.Inf(1), 0
		for j, q := range pal[:count] {
			d := 0.0
			for k, w := range [3]float64{0.3, 0.59, 0.11} {
				d += w * (p[k] - q[k]) * (p[k] - q[k])
			}
			if d < best {
				best, at = d, j
			}
		}
		alpha := uint8(255)
		if !solid[i] {
			at, alpha = 3, 0
		}
		bits = bits<<2 | at
		o := out.Pix[(v+i/4)*out.Stride+4*(u+i%4):]
		o[0], o[1], o[2], o[3] = uint8(pal[at][0]), uint8(pal[at][1]), uint8(pal[at][2]), alpha
	}
	x.u16(int(a), int(b))
	x.u32(bits)
}

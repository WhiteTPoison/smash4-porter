package sm4

import (
	"errors"
	"fmt"
	"image"
)

// pixel order inside an 8x8 tile
var tileBits = map[int][6]int{32: {0, 1, 3, 2, 4, 5}, 64: {0, 3, 1, 2, 4, 5}, 128: {3, 0, 1, 2, 4, 5}}

// GX2 tile modes 2 (1D thin) and 4 (2D thin, 2 pipes, 4 banks)
func untile(d []byte, w, h, bpp, pitch int, mode, swizzle uint32, slice int) ([]byte, error) {
	n := bpp / 8
	out := make([]byte, w*h*n)
	order := tileBits[bpp]
	var at [64]int
	for i := range at {
		for k, b := range order {
			at[i] |= (i >> b & 1) << k
		}
		at[i] *= n
	}
	sw := int(swizzle>>8&1) + 2*int(swizzle>>9&3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			t := at[x&7|(y&7)<<3]
			var a int
			switch mode {
			case 0, 1:
				a = (y*pitch + x) * n
			case 2, 3:
				a = t + (x/8+pitch/8*(y/8))*64*n
			case 4:
				pipe := (y>>3 ^ x>>3) & 1
				bank := (y>>5^x>>3)&1 | ((y>>4^x>>4)&1)<<1
				bp := (pipe + 2*bank ^ (sw + 2*slice)) % 8
				t += (x/32 + pitch/32*(y/16)) * (n * 512) >> 3
				a = bp>>1<<9 | (bp&1)<<8 | t&255 | (t&^255)<<3
			default:
				return nil, fmt.Errorf("tile mode %d", mode)
			}
			if a+n > len(d) {
				continue
			}
			copy(out[(y*w+x)*n:], d[a:a+n])
		}
	}
	return out, nil
}

func Textures(d []byte) (out map[uint32]*image.NRGBA, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("texture data doesn't add up: %v", r)
		}
	}()
	if len(d) < 0x40 || string(d[:4]) != "NTWU" {
		return nil, errors.New("not a Wii U .nut")
	}
	out = map[uint32]*image.NRGBA{}
	var bad error
	for i, p := 0, 0x10; i < int(be.Uint16(d[6:])); i++ {
		h := d[p:]
		size := int(be.Uint16(h[12:]))
		hash := uint32(i)
		for k := 0x30; k+12 <= size; k += 4 {
			if string(h[k:k+4]) == "GIDX" {
				hash = be.Uint32(h[k+8:])
			}
		}
		im, e := picture(d, p, 0, 1)
		if e != nil {
			bad = fmt.Errorf("texture %08x: %w", hash, e)
		} else {
			out[hash] = im
		}
		p += size
	}
	if len(out) == 0 && bad != nil {
		return nil, bad
	}
	return out, nil
}

// Cube returns the faces of a cube map in the order +X -X +Y -Y +Z -Z.
func Cube(d []byte) (out [6]*image.NRGBA, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("cube map doesn't add up: %v", r)
		}
	}()
	if len(d) < 0x40 || string(d[:4]) != "NTWU" {
		return out, errors.New("not a Wii U .nut")
	}
	for i := range out {
		if out[i], err = picture(d, 0x10, i, 6); err != nil {
			return
		}
	}
	return
}

func picture(d []byte, p, slice, slices int) (*image.NRGBA, error) {
	h := d[p:]
	fmtc, w, ht := int(be.Uint16(h[0x12:])), int(be.Uint16(h[0x14:])), int(be.Uint16(h[0x16:]))
	data, gtx := int(be.Uint32(h[0x20:])), int(be.Uint32(h[0x28:]))
	g := func(i int) uint32 { return be.Uint32(d[p+gtx+4*i:]) }
	raw := d[p+data:]
	if s := int(g(8)); s < len(raw) {
		raw = raw[:s]
	}
	raw = raw[slice*len(raw)/slices : (slice+1)*len(raw)/slices]
	im := image.NewNRGBA(image.Rect(0, 0, w, ht))
	if fmtc == 14 || fmtc == 17 {
		px, err := untile(raw, w, ht, 32, int(g(15)), g(12), g(13), slice)
		if err != nil {
			return nil, err
		}
		copy(im.Pix, px)
		return im, nil
	}
	bpp, ok := map[int]int{0: 64, 1: 128, 2: 128, 21: 64, 22: 128}[fmtc]
	if !ok {
		return nil, fmt.Errorf("pixel format %d", fmtc)
	}
	bw, bh := (w+3)/4, (ht+3)/4
	px, err := untile(raw, bw, bh, bpp, int(g(15)), g(12), g(13), slice)
	if err != nil {
		return nil, err
	}
	for i := 0; i < bw*bh; i++ {
		b := px[i*bpp/8 : (i+1)*bpp/8]
		var c [16][4]uint8
		switch fmtc {
		case 0:
			c = bcColour(b, true)
		case 1:
			c = bcColour(b[8:], false)
			for k := range c {
				c[k][3] = (b[k/2] >> (4 * (k & 1)) & 15) * 17
			}
		case 2:
			c = bcColour(b[8:], false)
			for k, a := range bcAlpha(b) {
				c[k][3] = a
			}
		case 21:
			for k, a := range bcAlpha(b) {
				c[k] = [4]uint8{a, a, a, 255}
			}
		case 22:
			r, a := bcAlpha(b), bcAlpha(b[8:])
			for k := range c {
				c[k] = [4]uint8{r[k], r[k], r[k], a[k]}
			}
		}
		for k, v := range c {
			x, y := i%bw*4+k%4, i/bw*4+k/4
			if x < w && y < ht {
				copy(im.Pix[y*im.Stride+4*x:], v[:])
			}
		}
	}
	return im, nil
}

func bcColour(b []byte, punch bool) (out [16][4]uint8) {
	a, c := le.Uint16(b), le.Uint16(b[2:])
	var p [4][4]int
	ex := func(v uint16) [4]int {
		r, g, b := int(v>>11), int(v>>5&63), int(v&31)
		return [4]int{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
	}
	p[0], p[1] = ex(a), ex(c)
	for k := 0; k < 3; k++ {
		if a > c || !punch {
			p[2][k], p[3][k] = (2*p[0][k]+p[1][k])/3, (p[0][k]+2*p[1][k])/3
		} else {
			p[2][k] = (p[0][k] + p[1][k]) / 2
		}
	}
	p[2][3], p[3][3] = 255, 255
	if punch && a <= c {
		p[3][3] = 0
	}
	bits := le.Uint32(b[4:])
	for i := range out {
		q := p[bits>>(2*i)&3]
		out[i] = [4]uint8{uint8(q[0]), uint8(q[1]), uint8(q[2]), uint8(q[3])}
	}
	return
}

func bcAlpha(b []byte) (out [16]uint8) {
	a, c := int(b[0]), int(b[1])
	p := [8]int{a, c, 0, 0, 0, 0, 0, 255}
	if a > c {
		for i := 1; i < 7; i++ {
			p[i+1] = ((7-i)*a + i*c) / 7
		}
	} else {
		for i := 1; i < 5; i++ {
			p[i+1] = ((5-i)*a + i*c) / 5
		}
	}
	bits := uint64(b[2]) | uint64(b[3])<<8 | uint64(b[4])<<16 | uint64(b[5])<<24 | uint64(b[6])<<32 | uint64(b[7])<<40
	for i := range out {
		out[i] = uint8(p[bits>>(3*i)&7])
	}
	return
}

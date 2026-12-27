package fighter

import (
	"fmt"
	"image"
	"math"

	"smash4-porter/internal/sm4"
)

const (
	eyeFlag  = 0x9AE11165
	plainEye = 0x92F01101
	eyeSize  = 256
	bakedTag = 0xE0000000
)

func Sample(im *image.NRGBA, u, v float64, wrap [2]uint8) (c [4]float64) {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	at := func(i, n int, mode uint8) int {
		switch mode {
		case 3:
			return max(0, min(n-1, i))
		case 2:
			i = ((i % (2 * n)) + 2*n) % (2 * n)
			return min(i, 2*n-1-i)
		}
		return ((i % n) + n) % n
	}
	x, y := u*float64(w)-0.5, v*float64(h)-0.5
	fx, fy := math.Floor(x), math.Floor(y)
	for j := 0; j < 2; j++ {
		for i := 0; i < 2; i++ {
			p := im.Pix[at(int(fy)+j, h, wrap[1])*im.Stride+4*at(int(fx)+i, w, wrap[0]):]
			f := math.Abs(float64(1-i)-(x-fx)) * math.Abs(float64(1-j)-(y-fy))
			for k := range c {
				c[k] += float64(p[k]) * f
			}
		}
	}
	return
}

func (f *Fighter) bake() {
	next := uint32(bakedTag)
	eyes := map[string]uint32{}
	for i := range f.Meshes {
		m := &f.Meshes[i]
		if len(m.Textures) == 0 {
			continue
		}
		top := f.Textures[m.Textures[0]]
		if top == nil {
			continue
		}
		if gain, ok := m.Props["NU_colorGain"]; ok {
			im := tinted(top, gain, m.Props["NU_colorOffset"])
			f.Textures[next] = im
			m.Textures = []uint32{next}
			next++
			continue
		}
		if added := m.Mix[1] == 2 || m.Mix[1] == 3 || m.Mix[1] == 7; m.Blend && (m.Mix[0] == 5 || added) {
			im := image.NewNRGBA(top.Rect)
			alpha := takeAlpha(m)
			for p := 0; p < len(im.Pix); p += 4 {
				l := max(top.Pix[p], top.Pix[p+1], top.Pix[p+2])
				if l > 0 {
					for k := 0; k < 3; k++ {
						im.Pix[p+k] = uint8(int(top.Pix[p+k]) * 255 / int(l))
					}
				}
				im.Pix[p+3] = l
				if m.Mix[0] != 5 {
					im.Pix[p+3] = uint8(float64(l) * float64(top.Pix[p+3]) / 255 * alpha)
				}
			}
			f.Textures[next] = im
			m.Textures = []uint32{next}
			next++
			continue
		}
		alpha := 1.0
		if m.Blend {
			alpha = takeAlpha(m)
		}
		if alpha < 1 {
			im := image.NewNRGBA(top.Rect)
			copy(im.Pix, top.Pix)
			for p := 3; p < len(im.Pix); p += 4 {
				im.Pix[p] = uint8(float64(im.Pix[p]) * alpha)
			}
			f.Textures[next] = im
			m.Textures = []uint32{next}
			next++
			continue
		}
		if m.Flags != eyeFlag && m.Flags != plainEye || len(m.Textures) < 2 || len(m.Verts) < 3 {
			continue
		}
		base := f.Textures[m.Textures[1]]
		a, ok := fit(m)
		if base == nil || !ok {
			continue
		}
		lo, hi := m.Verts[0].UV2, m.Verts[0].UV2
		for _, v := range m.Verts {
			for k := range lo {
				lo[k], hi[k] = min(lo[k], v.UV2[k]), max(hi[k], v.UV2[k])
			}
		}
		if hi[0]-lo[0] < 1e-6 || hi[1]-lo[1] < 1e-6 {
			continue
		}
		key := fmt.Sprintf("%X %.3f %.3f %.3f", m.Textures[:2], a, lo, hi)
		if eyes[key] == 0 {
			im := image.NewNRGBA(image.Rect(0, 0, eyeSize, eyeSize))
			for y := 0; y < eyeSize; y++ {
				for x := 0; x < eyeSize; x++ {
					u := lo[0] + (hi[0]-lo[0])*(float64(x)+0.5)/eyeSize
					v := lo[1] + (hi[1]-lo[1])*(float64(y)+0.5)/eyeSize
					b := Sample(base, u, v, m.Wrap2)
					t := Sample(top, a[0][0]*u+a[0][1]*v+a[0][2], a[1][0]*u+a[1][1]*v+a[1][2], m.Wrap)
					o := im.Pix[y*im.Stride+4*x:]
					for k := 0; k < 3; k++ {
						c := b[k]*b[3]/255 + 255 - b[3]
						o[k] = uint8(max(0, min(255, c+(t[k]-c)*t[3]/255)))
					}
					o[3] = 255
				}
			}
			f.Textures[next] = im
			eyes[key] = next
			next++
		}
		for j := range m.Verts {
			for k := range lo {
				m.Verts[j].UV[k] = (m.Verts[j].UV2[k] - lo[k]) / (hi[k] - lo[k])
			}
		}
		m.Textures = []uint32{eyes[key]}
		m.Wrap = [2]uint8{3, 3}
	}
}

// takeAlpha moves the vertex alpha of a mesh into its picture, if it's the same everywhere.
func takeAlpha(m *sm4.Mesh) float64 {
	if len(m.Verts) == 0 {
		return 1
	}
	a := m.Verts[0].Color[3]
	for _, v := range m.Verts {
		if math.Abs(v.Color[3]-a) > 0.02 {
			return 1
		}
	}
	for i := range m.Verts {
		m.Verts[i].Color[3] = 1
	}
	return min(1, a)
}

// Some hair is a grey picture coloured by the material.
func tinted(im *image.NRGBA, gain, offset [4]float64) *image.NRGBA {
	out := image.NewNRGBA(im.Rect)
	copy(out.Pix, im.Pix)
	var table [3][256]uint8
	for v := range table[0] {
		l := math.Pow(float64(v)/255, 2.2)
		for k := range table {
			table[k][v] = uint8(255*math.Pow(max(0, min(1, l*gain[k]+offset[k])), 1/2.2) + 0.5)
		}
	}
	for i := 0; i < len(out.Pix); i += 4 {
		grey := (54*int(im.Pix[i]) + 183*int(im.Pix[i+1]) + 19*int(im.Pix[i+2])) >> 8
		for k := range table {
			out.Pix[i+k] = table[k][grey]
		}
	}
	return out
}

func fit(m *sm4.Mesh) (a [2][3]float64, ok bool) {
	var n [3][3]float64
	var r [2][3]float64
	for _, v := range m.Verts {
		q := [3]float64{v.UV2[0], v.UV2[1], 1}
		for i := range q {
			for j := range q {
				n[i][j] += q[i] * q[j]
			}
			r[0][i] += q[i] * v.UV[0]
			r[1][i] += q[i] * v.UV[1]
		}
	}
	det := func(m [3][3]float64) float64 {
		return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	}
	d := det(n)
	if math.Abs(d) < 1e-12 {
		return a, false
	}
	for k := range a {
		for c := 0; c < 3; c++ {
			t := n
			for i := 0; i < 3; i++ {
				t[i][c] = r[k][i]
			}
			a[k][c] = det(t) / d
		}
	}
	return a, true
}

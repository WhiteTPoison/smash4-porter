// Package sm4 reads Smash 4 (Wii U) fighter files.
package sm4

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

var be = binary.BigEndian
var le = binary.LittleEndian

func f32(b []byte) float64 { return float64(math.Float32frombits(be.Uint32(b))) }

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

type Mat [4][4]float64

var Identity = Mat{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}

func (a Mat) Mul(b Mat) (m Mat) {
	for i := range m {
		for j := range m[i] {
			for k := 0; k < 4; k++ {
				m[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return
}

func (a Mat) Point(v [3]float64) (o [3]float64) {
	for i := range o {
		o[i] = a[i][0]*v[0] + a[i][1]*v[1] + a[i][2]*v[2] + a[i][3]
	}
	return
}
func (a Mat) Dir(v [3]float64) (o [3]float64) {
	for i := range o {
		o[i] = a[i][0]*v[0] + a[i][1]*v[1] + a[i][2]*v[2]
	}
	return
}

func (a Mat) Inverse() (m Mat) {
	c := func(i, j, k, l int) float64 { return a[i][j]*a[k][l] - a[i][l]*a[k][j] }
	det := a[0][0]*c(1, 1, 2, 2) - a[0][1]*c(1, 0, 2, 2) + a[0][2]*c(1, 0, 2, 1)
	if det == 0 {
		return Identity
	}
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			p, q, r, s := (j+1)%3, (j+2)%3, (i+1)%3, (i+2)%3
			m[i][j] = (a[p][r]*a[q][s] - a[p][s]*a[q][r]) / det
		}
	}
	for i := 0; i < 3; i++ {
		m[i][3] = -(m[i][0]*a[0][3] + m[i][1]*a[1][3] + m[i][2]*a[2][3])
	}
	m[3][3] = 1
	return
}

func TRS(t, r, s [3]float64) Mat {
	ca, sa := math.Cos(r[0]), math.Sin(r[0])
	cb, sb := math.Cos(r[1]), math.Sin(r[1])
	cc, sc := math.Cos(r[2]), math.Sin(r[2])
	return Mat{
		{cc * cb * s[0], (cc*sb*sa - sc*ca) * s[1], (cc*sb*ca + sc*sa) * s[2], t[0]},
		{sc * cb * s[0], (sc*sb*sa + cc*ca) * s[1], (sc*sb*ca - cc*sa) * s[2], t[1]},
		{-sb * s[0], cb * sa * s[1], cb * ca * s[2], t[2]},
		{0, 0, 0, 1},
	}
}

// Split undoes TRS.
func Split(m Mat) (t, r, s [3]float64) {
	for k := range t {
		t[k] = m[k][3]
		s[k] = math.Sqrt(m[0][k]*m[0][k] + m[1][k]*m[1][k] + m[2][k]*m[2][k])
		if s[k] == 0 {
			s[k] = 1
		}
	}
	y := math.Asin(max(-1, min(1, -m[2][0]/s[0])))
	if math.Abs(math.Cos(y)) > 1e-6 {
		r = [3]float64{math.Atan2(m[2][1]/s[1], m[2][2]/s[2]), y, math.Atan2(m[1][0], m[0][0])}
	} else {
		r = [3]float64{math.Atan2(-m[1][2]/s[2], m[1][1]/s[1]), y, 0}
	}
	return
}

type Bone struct {
	Name    string
	Parent  int
	Hash    uint32
	T, R, S [3]float64
	World   Mat
}

func Skeleton(d []byte) ([]Bone, error) {
	if len(d) < 28 || (string(d[:4]) != " NBV" && string(d[:4]) != "VBN ") {
		return nil, errors.New("not a .vbn")
	}
	var o binary.ByteOrder = le
	if string(d[:4]) == "VBN " {
		o = be
	}
	n := int(o.Uint32(d[8:]))
	if len(d) < 28+n*112 {
		return nil, errors.New(".vbn cut short")
	}
	fl := func(at int) float64 { return float64(math.Float32frombits(o.Uint32(d[at:]))) }
	out := make([]Bone, n)
	for i := range out {
		h, p := 28+76*i, 28+76*n+36*i
		b := Bone{Name: cstr(d[h : h+64]), Parent: int(int32(o.Uint32(d[h+68:]))), Hash: o.Uint32(d[h+72:])}
		if b.Parent < 0 || b.Parent >= n || b.Parent == 0x0FFFFFFF {
			b.Parent = -1
		}
		for k := 0; k < 3; k++ {
			b.T[k], b.R[k], b.S[k] = fl(p+4*k), fl(p+12+4*k), fl(p+24+4*k)
		}
		out[i] = b
	}
	Pose(out)
	return out, nil
}

func Pose(b []Bone) {
	done := make([]bool, len(b))
	var do func(i int)
	do = func(i int) {
		if done[i] {
			return
		}
		done[i] = true
		m := TRS(b[i].T, b[i].R, b[i].S)
		if p := b[i].Parent; p >= 0 {
			do(p)
			m = b[p].World.Mul(m)
		}
		b[i].World = m
	}
	for i := range b {
		do(i)
	}
}

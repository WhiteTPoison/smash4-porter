package sm4

import (
	"errors"
	"image"
	"math"
)

// Lights is the part of a stage's lighting that falls on characters, as linear colours.
type Lights struct {
	Ambient, Diffuse, Specular, Reflect [3]float64
	Sky, Ground                         [3]float64

	Dir, SkyDir, GroundDir [3]float64
	Cube                   [6]*image.NRGBA
}

func DefaultLights() *Lights {
	return &Lights{
		Ambient: hsv(0, 0, 0.65), Diffuse: hsv(0, 0, 0.85), Specular: hsv(0, 0, 0.65), Reflect: hsv(0, 0, 1), Sky: hsv(0, 0, 1),
		Dir: aim(-50, 0), SkyDir: aim(0, 0), GroundDir: aim(0, 0),
	}
}

// ReadLights reads light_set_param.bin: a flat list of typed values, split into groups by type 0x20.
func ReadLights(d []byte) (*Lights, error) {
	var first, second []float64
	group := 0
	for p := 8; p < len(d) && group < 2 && len(second) < 8; {
		t := d[p]
		p++
		size := map[byte]int{1: 1, 2: 1, 3: 2, 4: 2, 5: 4, 6: 4, 7: 4, 0x20: 4}[t]
		if size == 0 || p+size > len(d) {
			break
		}
		if t == 0x20 {
			group++
		}
		v := 0.0
		switch t {
		case 1, 2:
			v = float64(d[p])
		case 3, 4:
			v = float64(be.Uint16(d[p:]))
		case 5, 6:
			v = float64(int32(be.Uint32(d[p:])))
		case 7:
			v = f32(d[p:])
		}
		p += size
		if t == 0x20 {
			continue
		}
		if group == 0 {
			first = append(first, v)
		} else {
			second = append(second, v)
		}
	}
	if len(first) < 48 || len(second) < 8 {
		return nil, errors.New("not a light set")
	}
	at := func(i int) [3]float64 { return hsv(first[i], first[i+1], first[i+2]) }
	return &Lights{
		Sky: at(8), Ground: at(11), SkyDir: aim(first[14], 0), GroundDir: aim(first[15], 0),
		Diffuse: at(29), Ambient: at(33), Reflect: at(41), Specular: at(45),
		Dir: aim(second[5], second[6]),
	}, nil
}

func hsv(h, s, v float64) (c [3]float64) {
	for i, n := range [3]float64{5, 3, 1} {
		k := math.Mod(n+h/60, 6)
		c[i] = v - v*s*max(0, min(k, 4-k, 1))
	}
	return
}

func aim(x, y float64) [3]float64 {
	x, y = x*math.Pi/180, y*math.Pi/180
	return [3]float64{math.Cos(x) * math.Sin(y), -math.Sin(x), math.Cos(x) * math.Cos(y)}
}

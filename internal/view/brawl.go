package view

type Light struct {
	Dir, Color [3]float64
}

// Brawl lights each vertex, clamps the sum, and doubles the result in the last TEV stage.
type Brawl struct {
	Ambient [3]float64
	Lights  []Light
}

// Battlefield's lights in the daytime.
func Battlefield() *Brawl {
	return &Brawl{Ambient: [3]float64{0.41, 0.41, 0.42}, Lights: []Light{
		{unit([3]float64{0, -1, 0.1}), [3]float64{0, 0.2, 0.3}},
		{unit([3]float64{0, 1, 0.8}), [3]float64{0.46, 0.46, 0.46}},
		{unit([3]float64{-0.6, 0, -1}), [3]float64{0.44, 0.37, 0.38}},
	}}
}

func (l *Brawl) perPixel() bool { return false }

func (l *Brawl) vertex(n [3]float64) [3]float64 {
	c := l.Ambient
	for _, s := range l.Lights {
		add(&c, s.Color, max(0, dot(n, s.Dir)))
	}
	for k := range c {
		c[k] = min(1, c[k])
	}
	return c
}

func (l *Brawl) pixel(_ *Mesh, tex [4]float64, p *point) (c [3]float64) {
	for k := range c {
		c[k] = tex[k] * p.light[k] * 2
	}
	return
}

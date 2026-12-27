package fighter

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"

	"smash4-porter/internal/game"
	"smash4-porter/internal/sm4"
)

// Path is how a projectile flies. The game keeps this in code, so these are estimates.
type Path struct {
	Weapon string
	At     int // launch frame of the special's last animation
	Speed  float64
	Drop   float64
	Bounce bool
	Return bool
	Up     float64
	Ball   bool // its model is only the shell of an effect
}

// Keyed by special (N, S, Hi, Lw), or by the animation of any other attack.
var paths = map[string]map[string]Path{
	"dedede":       {"S": {Weapon: "gordo", At: 29, Speed: 1.2, Drop: 0.08, Up: 0.8, Bounce: true}},
	"diddy":        {"N": {Weapon: "peanuts", At: 5, Speed: 2.5, Drop: 0.05}},
	"duckhunt":     {"N": {Weapon: "can", At: 16, Speed: 1, Drop: 0.08, Up: 0.8, Bounce: true}, "S": {Weapon: "clay", At: 14, Speed: 2.2, Drop: 0.02}},
	"falco":        {"N": {Weapon: "blaster_bullet", At: 1, Speed: 4}},
	"fox":          {"N": {Weapon: "blaster_bullet", At: 1, Speed: 5}},
	"gekkouga":     {"N": {Weapon: "shuriken", At: 1, Speed: 2.5}},
	"koopajr":      {"N": {Weapon: "cannonball", At: 4, Speed: 1.6, Drop: 0.01}},
	"link":         {"N": {Weapon: "bowarrow", At: 1, Speed: 3, Drop: 0.05}, "S": {Weapon: "boomerang", At: 28, Speed: 2.4, Return: true}},
	"lucario":      {"N": {Weapon: "auraball", At: 6, Speed: 1.5}},
	"luigi":        {"N": {Weapon: "fireball", At: 13, Speed: 1.2, Ball: true}},
	"mario":        {"N": {Weapon: "fireball", At: 13, Speed: 1.5, Drop: 0.08, Up: 0.3, Bounce: true, Ball: true}},
	"mariod":       {"N": {Weapon: "drcapsule", At: 13, Speed: 1.4, Drop: 0.08, Up: 0.3, Bounce: true}},
	"miigunner":    {"N": {Weapon: "gunnercharge", At: 6, Speed: 2}},
	"miiswordsman": {"N": {Weapon: "tornadoshot", At: 12, Speed: 1.4}, "S": {Weapon: "chakram", At: 12, Speed: 2.5}},
	"murabito": {"S": {Weapon: "clayrocket", At: 17, Speed: 1.3}, "AttackS4S": {Weapon: "bowlingball", At: 18, Speed: 0.7, Drop: 0.12},
		"AttackAirF": {Weapon: "bullet", At: 9, Speed: 2.4}, "AttackAirB": {Weapon: "bullet", At: 13, Speed: -2.4}},
	"ness":     {"S": {Weapon: "pkfire", At: 20, Speed: 2.5}},
	"pacman":   {"Lw": {Weapon: "firehydrant", At: 14, Speed: 0.2, Drop: 0.1, Bounce: true}},
	"palutena": {"N": {Weapon: "autoaimbullet", At: 18, Speed: 2}},
	"pikachu":  {"N": {Weapon: "dengeki", At: 19, Speed: 1.4, Drop: 0.08, Up: 0.3, Bounce: true, Ball: true}},
	"pit":      {"N": {Weapon: "bowarrow", At: 2, Speed: 4, Ball: true}},
	"pitb":     {"N": {Weapon: "bowarrow", At: 2, Speed: 4, Ball: true}},
	"reflet":   {"N": {Weapon: "thunder", At: 11, Speed: 3}, "S": {Weapon: "gigafire", At: 16, Speed: 2, Drop: 0.03}},
	"robot":    {"N": {Weapon: "beam", At: 25, Speed: 5}},
	"rockman": {"S": {Weapon: "crashbomb", At: 19, Speed: 2.5}, "AttackS4S": {Weapon: "chargeshot", At: 19, Speed: 2.5},
		"AttackAirHi": {Weapon: "airshooter", At: 11, Up: 1.2}, "AttackAirLw": {Weapon: "hardknuckle", At: 20, Drop: 0.15}},
	"rosetta":   {"S": {Weapon: "starpiece", At: 12, Speed: 2}},
	"samus":     {"N": {Weapon: "cshot", At: 2, Speed: 1.6}, "S": {Weapon: "missile", At: 23, Speed: 1.8}},
	"sheik":     {"N": {Weapon: "needle", At: 4, Speed: 4}},
	"szerosuit": {"N": {Weapon: "paralyzer_bullet", At: 2, Speed: 2.5}},
	"toonlink":  {"N": {Weapon: "bowarrow", At: 1, Speed: 2.6, Drop: 0.05}, "S": {Weapon: "boomerang", At: 24, Speed: 2.2, Return: true}},
	"wiifit":    {"N": {Weapon: "sunbullet", At: 4, Speed: 2}},
	"yoshi":     {"Hi": {Weapon: "tamago", At: 18, Speed: 1.2, Drop: 0.08, Up: 2}},
}

// Shot is a projectile carried as an extra bone of the fighter.
type Shot struct {
	Path
	Kind   string
	Bone   int
	Script []uint32

	object string
	anims  map[string]bool
}

const mostTris = 2500

func (f *Fighter) findShots(g *game.Game) {
	var kinds []string
	for k := range paths[f.Name] {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		p := paths[f.Name][kind]
		script := "fighter/" + f.Name + "/script/animcmd/weapon/" + p.Weapon + "/game.bin"
		d, err := g.Read(script)
		if err != nil {
			continue
		}
		all, err := sm4.ReadScripts(d)
		if err != nil {
			f.Notes = append(f.Notes, script+": "+err.Error())
			continue
		}
		s := &Shot{Path: p, Kind: kind, Bone: len(f.First), object: "shot_" + kind, anims: map[string]bool{}}
		s.Script = flying(all)
		if firstHit(s.Script) == nil {
			continue
		}
		f.First = append(f.First, sm4.Bone{Name: "Shot" + kind, Parent: -1, S: [3]float64{1, 1, 1}, World: sm4.Identity})
		f.Objects = append(f.Objects, s.object)
		f.Shots = append(f.Shots, s)
	}
}

func (f *Fighter) dressShots(g *game.Game) {
	for _, s := range f.Shots {
		var list []sm4.Mesh
		if !s.Ball {
			list = f.weapon(g, s.Weapon)
		}
		if list == nil {
			list = []sm4.Mesh{f.ball(s)}
		}
		for i, m := range list {
			m.Object, m.Part = s.object, i
			for k := range m.Verts {
				m.Verts[k].Weights = []sm4.Weight{{Bone: s.Bone, W: 1}}
			}
			f.Meshes = append(f.Meshes, m)
		}
	}
}

func (f *Fighter) weapon(g *game.Game, name string) []sm4.Mesh {
	for _, c := range []int{f.Costume, 0} {
		dir := fmt.Sprintf("fighter/%s/model/%s/c%02d/", f.Name, name, c)
		if !g.Has(dir + "model.nud") {
			continue
		}
		d, err := g.Read(dir + "model.nud")
		if err != nil {
			continue
		}
		list, err := sm4.Model(d)
		n := 0
		for _, m := range list {
			n += len(m.Tris)
		}
		if err != nil || n == 0 || n > mostTris {
			continue
		}
		if d, err = g.Read(dir + "model.nut"); err == nil {
			if t, err := sm4.Textures(d); err == nil {
				for h, im := range t {
					if f.Textures[h] == nil {
						f.Textures[h] = im
					}
				}
			}
		}
		return list
	}
	return nil
}

// The script a projectile runs in flight.
func flying(all sm4.Scripts) []uint32 {
	for _, n := range []string{"regular", "shoot", "fly", "move", "shot", "straight"} {
		if w := all.Of(n); firstHit(w) != nil {
			return w
		}
	}
	var best []uint32
	top := -1.0
	for _, w := range all {
		if h := firstHit(w); h != nil && sm4.F(h[3]) > top {
			best, top = w, sm4.F(h[3])
		}
	}
	return best
}

// Strikes reports whether an animation has hitboxes.
func (f *Fighter) Strikes(anim string) bool { return firstHit(f.Hits.Of(anim)) != nil }

func firstHit(w []uint32) []uint32 {
	for i := range w {
		if n := sm4.Hitboxes[w[i]]; n > 0 && i+n < len(w) {
			return w[i+1 : i+1+n]
		}
	}
	return nil
}

var glow = map[uint32]color.NRGBA{
	3: {255, 236, 120, 255}, 5: {255, 140, 40, 255}, 0x12: {130, 200, 255, 255}, 0x13: {90, 160, 255, 255},
}

// Projectiles that are only an effect in Smash 4 get a plain ball the size of their hitbox.
func (f *Fighter) ball(s *Shot) sm4.Mesh {
	hit := firstHit(s.Script)
	c, ok := glow[hit[12]&0x1F]
	if !ok {
		c = color.NRGBA{170, 220, 255, 255}
	}
	const rings, sides = 6, 10
	key := uint32(0xF0000000 + s.Bone)
	im := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < 64; i++ {
		im.SetNRGBA(i%8, i/8, c)
	}
	f.Textures[key] = im
	m := sm4.Mesh{Textures: []uint32{key}, Maps: []uint32{key}, Wrap: [2]uint8{1, 1}}
	r := max(1, min(5, sm4.F(hit[8])*0.8))
	for i := 0; i <= rings; i++ {
		for j := 0; j < sides; j++ {
			a, b := math.Pi*float64(i)/rings, 2*math.Pi*float64(j)/sides
			n := [3]float64{math.Sin(a) * math.Cos(b), math.Cos(a), math.Sin(a) * math.Sin(b)}
			m.Verts = append(m.Verts, sm4.Vertex{P: [3]float64{n[0] * r, n[1] * r, n[2] * r}, N: n, Color: [4]float64{1, 1, 1, 1}, UV: [2]float64{0.5, 0.5}})
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < sides; j++ {
			p, q := i*sides+j, i*sides+(j+1)%sides
			if i > 0 {
				m.Tris = append(m.Tris, [3]int{p, q, p + sides})
			}
			if i < rings-1 {
				m.Tris = append(m.Tris, [3]int{q, q + sides, p + sides})
			}
		}
	}
	return m
}

// Fire says which animations send out a special's projectile.
func (f *Fighter) Fire(kind string, anims ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.Shots {
		if s.Kind != kind {
			continue
		}
		for _, a := range anims {
			if !s.anims[a] {
				s.anims[a] = true
				delete(f.cache, a)
			}
		}
	}
}

// Shot is the projectile an animation sends out, or nil.
func (f *Fighter) Shot(anim string) *Shot {
	for _, s := range f.Shots {
		if s.anims[anim] {
			return s
		}
	}
	return nil
}

func (f *Fighter) shotObject(object string) *Shot {
	if strings.HasPrefix(object, "shot_") {
		for _, s := range f.Shots {
			if s.object == object {
				return s
			}
		}
	}
	return nil
}

func (s *Shot) Launch(frames int) int { return min(s.At, max(0, frames-2)) }

func (s *Shot) track(f *Fighter, a *sm4.Anim) *sm4.Track {
	start := s.Launch(a.Frames)
	bones := make([]sm4.Bone, len(f.Bones))
	a.Pose(f.Bones, bones, start)
	p := [3]float64{0, 8, 4}
	reach := -1e9
	for _, n := range []string{"HandL", "HandR", "HaveL", "HaveR"} {
		if i := f.Bone(n); i >= 0 && bones[i].World[2][3] > reach {
			reach = bones[i].World[2][3]
			p = [3]float64{0, max(3, bones[i].World[1][3]), reach + 2}
		}
	}
	const floor = 2.5
	first, ground := p, !strings.HasPrefix(a.Name, "SpecialAir")
	up := s.Up
	t := &sm4.Track{}
	for i := 0; i < a.Frames; i++ {
		if i > start {
			step := s.Speed
			if s.Return {
				step *= 1 - 2*float64(i-start)/float64(max(1, a.Frames-start))
			}
			up -= s.Drop
			p[1] += up
			p[2] += step
			if ground && s.Bounce && p[1] < floor {
				p[1], up = floor, min(1.2, -up*0.8)
			}
		}
		at := p
		if i < start {
			at = first
		}
		t.T = append(t.T, at)
	}
	return t
}

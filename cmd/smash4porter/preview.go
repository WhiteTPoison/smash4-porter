package main

import (
	"image"
	"math"
	"sync"
	"time"

	"smash4-porter/internal/convert"
	"smash4-porter/internal/fighter"
	"smash4-porter/internal/sm4"
	"smash4-porter/internal/view"
)

var brawlLight = view.Battlefield()

type scene struct {
	f    *fighter.Fighter
	old  *view.Model
	m    *convert.Model
	made *view.Model
	root int
	cam  view.Camera
}

func newScene(f *fighter.Fighter, m *convert.Model) *scene {
	s := &scene{f: f, m: m, made: m.View(), root: f.Bone("TransN")}
	s.old = &view.Model{Rest: f.Bones}
	for _, q := range f.Meshes {
		v := view.Mesh{Object: q.Object, Verts: q.Verts, Tris: q.Tris, Wrap: q.Wrap, Blend: q.Blend, Cutout: q.Cutout, TwoSided: q.TwoSided}
		if len(q.Textures) > 0 {
			v.Tex = f.Textures[q.Textures[0]]
		}
		v.Smash4 = view.NewMaterial(&q, f.Textures)
		s.old.Meshes = append(s.old.Meshes, v)
	}
	low, high := 1e9, -1e9
	wide := 0.0
	shown := f.Vis("Wait1")
	for _, q := range f.Meshes {
		if !shown.Shown(q.Object, 0) {
			continue
		}
		for _, v := range q.Verts {
			low, high = min(low, v.P[1]), max(high, v.P[1])
			wide = max(wide, math.Abs(v.P[0]), math.Abs(v.P[2]))
		}
	}
	if high < low {
		low, high = 0, 10
	}
	s.cam = view.Camera{Yaw: -0.6, Pitch: 0.1, Dist: max(high-low, wide) * 2.6, Target: [3]float64{0, (low + high) / 2, 0}}
	return s
}

type clip struct {
	name   string
	anim   *sm4.Anim
	vis    *fighter.Vis
	made   *convert.Clip
	frames int
}

// clip has an animation from both games. With q the one for Brawl comes from a Brawl character.
func (s *scene) clip(name string, q *convert.Swap) (*clip, error) {
	a, err := s.f.Anim(name)
	if err != nil {
		return nil, err
	}
	var c *convert.Clip
	if q != nil {
		c, err = s.m.Swapped(name, *q, convert.Fine)
	} else {
		c, err = s.m.Clip(name, []convert.Piece{{Anim: name}}, convert.Fine)
	}
	if err != nil {
		return nil, err
	}
	return &clip{name, a, s.f.Vis(name), c, max(a.Frames, c.Frames)}, nil
}

type player struct {
	mu      sync.Mutex
	scene   *scene
	clip    *clip
	cam     view.Camera
	frame   int
	playing bool
	size    [2][2]int
	pic     [2]*image.RGBA
	stamp   int

	fresh         bool
	shown, frames int
}

func (p *player) edit(f func()) {
	p.mu.Lock()
	f()
	p.stamp++
	p.mu.Unlock()
}

func (p *player) run() {
	seen := -1
	last := time.Now()
	left := 0.0
	for range time.Tick(time.Second / 60) {
		now := time.Now()
		left += now.Sub(last).Seconds() * 60
		last = now
		step := int(left)
		left -= float64(step)
		p.mu.Lock()
		if p.playing && p.clip != nil && step > 0 {
			p.frame = (p.frame + step) % max(1, p.clip.frames)
			p.stamp++
		}
		s, c, cam, frame, size, stamp := p.scene, p.clip, p.cam, p.frame, p.size, p.stamp
		p.mu.Unlock()
		if stamp == seen || s == nil || c == nil {
			continue
		}
		seen = stamp
		var out [2]*image.RGBA
		bones := make([]sm4.Bone, len(s.f.Bones))
		still := min(frame, c.anim.Frames-1)
		c.anim.Pose(s.f.Bones, bones, still)
		if s.root >= 0 {
			for k := range cam.Target {
				cam.Target[k] += bones[s.root].World[k][3]
			}
		}
		if w, h := size[0][0], size[0][1]; w > 0 && h > 0 {
			im := image.NewRGBA(image.Rect(0, 0, w, h))
			s.old.Draw(im, bones, func(o string) bool { return c.vis.Shown(o, still) }, cam, view.Smash4{Lights: s.f.Lights})
			out[0] = im
		}
		if w, h := size[1][0], size[1][1]; w > 0 && h > 0 {
			im := image.NewRGBA(image.Rect(0, 0, w, h))
			made := make([]sm4.Bone, len(s.m.Bones))
			at := min(frame, c.made.Frames-1)
			s.m.Pose(c.made, made, at)
			s.made.Draw(im, made, s.m.ShownAt(c.made, at), cam, brawlLight)
			out[1] = im
		}
		p.mu.Lock()
		p.pic, p.fresh, p.shown, p.frames = out, true, frame, c.frames
		p.mu.Unlock()
	}
}

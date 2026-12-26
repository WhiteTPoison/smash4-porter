package fighter

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"smash4-porter/internal/sm4"
)

// expression.bin switches body meshes by group number (0x96114CFC group value).
// Which meshes a value shows is hardcoded in the game, so known.go has defaults
// and the user can override them.

type Group struct {
	ID      int
	Choices map[int][]string
	Start   int
}

type Parts struct {
	Groups []Group
	Hidden map[string]bool
	Only   map[string]string
}

var spare = regexp.MustCompile(`(?i)(half|open|close|ouch|talk|capture|cliff|result|final|down|blink|voice|ottotto|laugh|camerahit)`)

func starts(list, anim string) bool {
	in := false
	for _, s := range strings.Split(strings.TrimPrefix(list, "!"), ",") {
		in = in || s != "" && strings.HasPrefix(anim, strings.TrimSpace(s))
	}
	return in != strings.HasPrefix(list, "!")
}

// Loose lists the meshes of this costume that can come and go.
func (f *Fighter) Loose() []string {
	var list []string
	for _, m := range f.Meshes {
		list = append(list, m.Object)
	}
	return f.loose(list)
}

func (f *Fighter) loose(objects []string) (out []string) {
	seen := map[string]bool{}
	for _, o := range objects {
		n := Short(o)
		if _, face := f.faceOn[o]; !face && !seen[n] && strings.Contains(o, "_VIS_") {
			seen[n] = true
			out = append(out, n)
		}
	}
	return
}

func (f *Fighter) used() map[int]map[int]int {
	out := map[int]map[int]int{}
	for _, w := range f.Express {
		for _, c := range sm4.Choices(w) {
			if out[c.Group] == nil {
				out[c.Group] = map[int]int{}
			}
			out[c.Group][c.Value]++
		}
	}
	return out
}

func (f *Fighter) Guess() Parts {
	p := Parts{Hidden: map[string]bool{}, Only: map[string]string{}}
	have := map[string]bool{}
	all := f.loose(f.Objects)
	for _, n := range all {
		have[n] = true
	}
	k := known[f.Name]
	for n, list := range k.only {
		if have[n] {
			p.Only[n] = list
		}
	}
	for _, n := range all {
		if len(f.faceOn) > 0 && spare.MatchString(n) {
			p.Hidden[n] = true
		}
		for _, h := range k.hide {
			if ok, _ := path.Match(h, n); ok {
				p.Hidden[n] = true
			}
		}
	}
	for id, vals := range f.used() {
		g := Group{ID: id, Choices: map[int][]string{}}
		for v := range vals {
			g.Choices[v] = nil
		}
		g.Choices[0] = nil
		if kg, ok := k.groups[id]; ok {
			for v, list := range kg {
				for _, n := range list {
					if have[n] {
						g.Choices[v] = append(g.Choices[v], n)
					}
				}
			}
			g.Start = k.start[id]
		}
		p.Groups = append(p.Groups, g)
	}
	sort.Slice(p.Groups, func(i, j int) bool { return p.Groups[i].ID < p.Groups[j].ID })
	return p
}

type Vis struct {
	f       *Fighter
	anim    string
	faces   map[string]*sm4.Switch
	choices []sm4.Choice
	frames  int
}

func (f *Fighter) Vis(anim string) *Vis {
	v := &Vis{f: f, anim: anim, faces: map[string]*sm4.Switch{}, choices: sm4.Choices(f.Express.Of(anim))}
	if s := f.Shot(anim); s != nil {
		if a, err := f.Anim(anim); err == nil {
			v.frames = a.Frames
		}
	}
	sw := f.faces[anim]
	for i := range sw {
		v.faces[sw[i].Object] = &sw[i]
	}
	return v
}

func (v *Vis) Shown(object string, frame int) bool {
	if s := v.f.shotObject(object); s != nil {
		return s.anims[v.anim] && frame >= s.Launch(v.frames)
	}
	if on, face := v.f.faceOn[object]; face {
		if s := v.faces[object]; s != nil {
			return s.At(frame)
		}
		return on
	}
	n := Short(object)
	if v.f.Parts.Hidden[n] {
		return false
	}
	if list := v.f.Parts.Only[n]; list != "" && !starts(list, v.anim) {
		return false
	}
	grouped := false
	for _, g := range v.f.Parts.Groups {
		at := g.Start
		for _, c := range v.choices {
			if c.Group == g.ID && c.Frame <= frame {
				at = c.Value
			}
		}
		for val, list := range g.Choices {
			for _, m := range list {
				if m == n {
					grouped = true
					if val == at {
						return true
					}
				}
			}
		}
	}
	return !grouped
}

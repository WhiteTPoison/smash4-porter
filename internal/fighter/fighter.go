// Package fighter loads a Smash 4 fighter.
package fighter

import (
	"fmt"
	"image"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"smash4-porter/internal/game"
	"smash4-porter/internal/sm4"
)

type Fighter struct {
	Name     string
	Costume  int
	Costumes []int
	Bones    []sm4.Bone // the bones of all costumes together
	First    []sm4.Bone // Bones as the first costume has them
	Objects  []string   // the meshes of all costumes together
	Sizes    []map[string]int
	Meshes   []sm4.Mesh
	Textures map[uint32]*image.NRGBA
	Anims    []string
	Hits     sm4.Scripts
	Sounds   sm4.Scripts
	Express  sm4.Scripts
	Swing    []int
	Parts    Parts
	Lights   *sm4.Lights
	Shots    []*Shot
	Stats    []float64
	Hurt     [][]float64
	Ledge    [][]float64
	Notes    []string

	skins  map[int][]sm4.Bone
	motion map[string][][]byte
	faces  map[string][]sm4.Switch
	faceOn map[string]bool
	mu     *sync.Mutex
	cache  map[string]*sm4.Anim
}

func List(g *game.Game) map[string][]int {
	out := map[string][]int{}
	for _, p := range g.List("fighter/") {
		s := strings.Split(p, "/")
		var c int
		if len(s) == 6 && s[2] == "model" && s[3] == "body" && s[5] == "model.nud" {
			if _, err := fmt.Sscanf(s[4], "c%02d", &c); err == nil {
				out[s[1]] = append(out[s[1]], c)
			}
		}
	}
	for n := range out {
		sort.Ints(out[n])
	}
	return out
}

func Load(g *game.Game, name string, costume int) (*Fighter, error) {
	f := &Fighter{Name: name, motion: map[string][][]byte{}, faces: map[string][]sm4.Switch{}, faceOn: map[string]bool{},
		cache: map[string]*sm4.Anim{}, mu: &sync.Mutex{}}
	if err := f.readCostumes(g, List(g)[name]); err != nil {
		return nil, err
	}
	f.findShots(g)
	f.Stats = stats(g, name)
	f.Hurt, f.Ledge = body(g, name)
	f.Lights = lights(g)
	f.readMotion(g)
	script := func(n string) sm4.Scripts {
		p := "fighter/" + name + "/script/animcmd/body/" + n
		if !g.Has(p) {
			return nil
		}
		d, err := g.Read(p)
		if err != nil {
			f.Notes = append(f.Notes, err.Error())
			return nil
		}
		s, err := sm4.ReadScripts(d)
		if err != nil {
			f.Notes = append(f.Notes, p+": "+err.Error())
		}
		return s
	}
	f.Hits, f.Sounds, f.Express = script("game.bin"), script("sound.bin"), script("expression.bin")
	f.Parts = f.Guess()
	return f.Wear(g, costume)
}

// The previews use Battlefield's lighting.
func lights(g *game.Game) *sm4.Lights {
	const dir = "stage/melee/BattleField_f/render/"
	l := sm4.DefaultLights()
	if d, err := g.Read(dir + "light_set_param.bin"); err == nil {
		if r, err := sm4.ReadLights(d); err == nil {
			l = r
		}
	}
	if d, err := g.Read(dir + "refection_cubemap.nut"); err == nil {
		if c, err := sm4.Cube(d); err == nil {
			l.Cube = c
		}
	}
	return l
}

func (f *Fighter) readMotion(g *game.Game) {
	for _, dir := range []string{"body", "bodyentry", "bodyresult"} {
		packs := g.List("fighter/" + f.Name + "/motion/" + dir + "/")
		sort.SliceStable(packs, func(i, j int) bool { return path.Base(packs[i]) == "main.pac" && path.Base(packs[j]) != "main.pac" })
		for _, p := range packs {
			if !strings.HasSuffix(p, ".pac") {
				continue
			}
			d, err := g.Read(p)
			if err != nil {
				f.Notes = append(f.Notes, err.Error())
				continue
			}
			files, err := sm4.Pack(d)
			if err != nil {
				continue
			}
			for n, b := range files {
				if a, ok := sm4.AnimName(n); ok && len(b) > 4 && string(b[:3]) == "OMO" {
					f.motion[a] = append(f.motion[a], b)
				}
			}
		}
	}
	for n := range f.motion {
		f.Anims = append(f.Anims, n)
	}
	sort.Strings(f.Anims)
}

func (f *Fighter) Has(anim string) bool { return f.motion[anim] != nil }

// With is the same fighter with other mesh rules.
func (f *Fighter) With(p Parts) *Fighter {
	g := *f
	g.Parts = p
	return &g
}

func (f *Fighter) Anim(name string) (*sm4.Anim, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a := f.cache[name]; a != nil {
		return a, nil
	}
	parts := f.motion[name]
	if parts == nil {
		return nil, fmt.Errorf("%s has no animation %s", f.Name, name)
	}
	bones := map[uint32]int{}
	for i, b := range f.Bones {
		bones[b.Hash] = i
	}
	a := &sm4.Anim{Name: name}
	for _, b := range parts {
		if err := a.Motion(b, bones); err != nil {
			return nil, err
		}
	}
	if s := f.Shot(name); s != nil {
		a.Tracks[s.Bone] = s.track(f, a)
	}
	f.cache[name] = a
	return a, nil
}

var tail = regexp.MustCompile(`(_VIS)?_O_(OBJ|AS|HIR|NOSORT|SORT).*$`)

func Short(object string) string { return tail.ReplaceAllString(object, "") }

func (f *Fighter) Bone(name string) int {
	for i, b := range f.Bones {
		if b.Name == name {
			return i
		}
	}
	return -1
}

func (f *Fighter) IsFace(object string) bool { _, ok := f.faceOn[object]; return ok }

func (f *Fighter) IsShot(object string) bool { return f.shotObject(object) != nil }

// Uneven lists the bones that costumes have in different places.
func (f *Fighter) Uneven() (out []int) {
	for i, b := range f.First {
		for _, own := range f.skins {
			k := slices.IndexFunc(own, func(o sm4.Bone) bool { return o.Name == b.Name })
			if k < 0 || b.Parent < 0 || own[k].Parent < 0 || own[own[k].Parent].Name != f.First[b.Parent].Name {
				continue
			}
			t := own[k].T
			if math.Abs(t[0]-b.T[0])+math.Abs(t[1]-b.T[1])+math.Abs(t[2]-b.T[2]) > 0.01 {
				out = append(out, i)
				break
			}
		}
	}
	return
}

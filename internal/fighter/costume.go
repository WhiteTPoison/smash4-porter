package fighter

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"smash4-porter/internal/game"
	"smash4-porter/internal/sm4"
)

func (f *Fighter) dir(costume int) string {
	return fmt.Sprintf("fighter/%s/model/body/c%02d/", f.Name, costume)
}

// All costumes share their animations, so they also have to share one list of
// bones. It has the first costume's bones, then the ones only others have.
func (f *Fighter) readCostumes(g *game.Game, costumes []int) error {
	f.skins = map[int][]sm4.Bone{}
	at := map[string]int{}
	known := map[string]bool{}
	var failed error
	for _, c := range costumes {
		dir := f.dir(c)
		var bones []sm4.Bone
		var meshes []sm4.Mesh
		d, err := g.Read(dir + "model.vbn")
		if err == nil {
			bones, err = sm4.Skeleton(d)
		}
		if err == nil {
			d, err = g.Read(dir + "model.nud")
		}
		if err == nil {
			meshes, err = sm4.Model(d)
		}
		if err != nil {
			failed = fmt.Errorf("%s costume %d: %w", f.Name, c+1, err)
			f.Notes = append(f.Notes, failed.Error())
			continue
		}
		f.Costumes = append(f.Costumes, c)
		f.skins[c] = bones
		for _, b := range bones {
			if _, ok := at[b.Name]; ok {
				continue
			}
			at[b.Name] = len(f.First)
			b.T, b.R, b.S = f.local(b, bones, at)
			if b.Parent >= 0 {
				b.Parent = at[bones[b.Parent].Name]
			}
			f.First = append(f.First, b)
		}
		size, fresh := map[string]int{}, false
		for _, m := range meshes {
			size[m.Object] += len(m.Tris)
			if !known[m.Object] {
				known[m.Object], fresh = true, true
				f.Objects = append(f.Objects, m.Object)
			}
		}
		f.Sizes = append(f.Sizes, size)
		if fresh {
			f.readFaces(g, dir)
		}
	}
	if len(f.Costumes) == 0 {
		if failed == nil {
			failed = fmt.Errorf("%s has no model", f.Name)
		}
		return failed
	}
	return nil
}

// local is a costume's bone relative to the parent it has in the shared list.
func (f *Fighter) local(b sm4.Bone, own []sm4.Bone, at map[string]int) (t, r, s [3]float64) {
	i, ok := at[b.Name]
	if !ok || i >= len(f.First) || b.Parent < 0 {
		return b.T, b.R, b.S
	}
	p := f.First[i].Parent
	if p < 0 || f.First[p].Name == own[b.Parent].Name {
		return b.T, b.R, b.S
	}
	for _, o := range own {
		if o.Name == f.First[p].Name {
			return sm4.Split(o.World.Inverse().Mul(b.World))
		}
	}
	return b.T, b.R, b.S
}

// Wear is the same fighter in another costume.
func (f *Fighter) Wear(g *game.Game, costume int) (*Fighter, error) {
	own := f.skins[costume]
	if own == nil {
		return nil, fmt.Errorf("%s has no costume %d", f.Name, costume+1)
	}
	q := *f
	q.Costume, q.Notes = costume, nil
	q.Bones = append([]sm4.Bone{}, f.First...)
	at := map[string]int{}
	for i, b := range f.First {
		at[b.Name] = i
	}
	for _, b := range own {
		o := &q.Bones[at[b.Name]]
		o.T, o.R, o.S = f.local(b, own, at)
	}
	sm4.Pose(q.Bones)

	dir := f.dir(costume)
	d, err := g.Read(dir + "model.nud")
	if err == nil {
		q.Meshes, err = sm4.Model(d)
	}
	if err != nil {
		return nil, fmt.Errorf("%s model: %w", f.Name, err)
	}
	for _, m := range q.Meshes {
		for _, v := range m.Verts {
			for i, w := range v.Weights {
				if w.Bone < len(own) {
					v.Weights[i].Bone = at[own[w.Bone].Name]
				}
			}
		}
	}
	if d, err = g.Read(dir + "model.nut"); err == nil {
		q.Textures, err = sm4.Textures(d)
	}
	if err != nil {
		return nil, fmt.Errorf("%s textures: %w", f.Name, err)
	}
	q.Swing = nil
	if d, err = g.Read(dir + "model.jtb"); err == nil {
		for i := 4; i+2 <= len(d); i += 2 {
			n := int(d[i])<<8 | int(d[i+1])
			if n < len(own) {
				n = at[own[n].Name]
			}
			q.Swing = append(q.Swing, n)
		}
	}
	q.dressShots(g)
	q.bake()
	return &q, nil
}

// Several costumes use the same mesh names. The first one's faces count for all.
func (f *Fighter) readFaces(g *game.Game, dir string) {
	for _, part := range []string{"eye", "eyelid", "face"} {
		p := dir + "material_anime_" + part + ".pac"
		if !g.Has(p) {
			p = path.Dir(path.Dir(p)) + "/c00/material_anime_" + part + ".pac"
		}
		if !g.Has(p) {
			continue
		}
		d, err := g.Read(p)
		if err != nil {
			f.Notes = append(f.Notes, err.Error())
			continue
		}
		files, err := sm4.Pack(d)
		if err != nil {
			f.Notes = append(f.Notes, p+": "+err.Error())
			continue
		}
		f.addFaces(files)
	}
}

func (f *Fighter) addFaces(files map[string][]byte) {
	seen := map[string]bool{}
	looks := map[string]int{} // how many animations start with these meshes
	faces := map[string][]sm4.Switch{}
	for n, b := range files {
		anim, ok := sm4.AnimName(n)
		if !ok || string(b[:4]) != "MTA4" {
			continue
		}
		sw, _, err := sm4.Switches(b)
		if err != nil {
			f.Notes = append(f.Notes, n+": "+err.Error())
			continue
		}
		var on []string
		for _, s := range sw {
			if _, old := f.faceOn[s.Object]; old {
				continue
			}
			seen[s.Object] = true
			if s.At(0) {
				on = append(on, s.Object)
			}
			faces[anim] = append(faces[anim], s)
		}
		if len(on) > 0 {
			slices.Sort(on)
			looks[strings.Join(on, " ")]++
		}
	}
	usual := ""
	for l, n := range looks {
		if n > looks[usual] || n == looks[usual] && l < usual {
			usual = l
		}
	}
	waits := 0
	idle := []string{"WaitItem", "Wait3", "Wait2", "Wait1"}
	for _, a := range idle {
		waits += len(faces[a])
	}
	for o := range seen {
		f.faceOn[o] = waits == 0 && slices.Contains(strings.Fields(usual), o)
	}
	for _, a := range idle {
		for _, s := range faces[a] {
			f.faceOn[s.Object] = s.At(0)
		}
	}
	for a, list := range faces {
		f.faces[a] = append(f.faces[a], list...)
	}
}

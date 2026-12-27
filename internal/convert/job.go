package convert

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"smash4-porter/internal/brawl"
	"smash4-porter/internal/fighter"
	"smash4-porter/internal/game"
	"smash4-porter/internal/sm4"
)

type Base struct {
	Dir, Name string
	Moveset   string
	Motion    string
	Costumes  []string
	Slots     []Slot
	Bones     []brawl.Bone

	motion *brawl.Pac
	extra  int // size of what is in a costume besides the model and textures
	path   []*brawl.Entry
	kept   []*brawl.Res
	clips  []*brawl.Res
	twin   *Base // the other motion file, when a mod brings one under another name
}

var baseFile = regexp.MustCompile(`(?i)^Fit([A-Za-z]+?)(MotionEtc|Motion)\.pac$`)
var costumeFile = regexp.MustCompile(`(?i)^(\d\d|\d\d_en|Dark|Spy|Spy\d\d|Alt[A-Z])\.pac$`)

func OpenBase(dir string) (*Base, error) {
	b := &Base{Dir: dir}
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		if m := baseFile.FindStringSubmatch(e.Name()); m != nil {
			if b.Motion != "" {
				b.twin = &Base{Motion: b.Motion}
			}
			b.Name, b.Motion = m[1], e.Name()
		}
	}
	if b.Motion == "" {
		return nil, errors.New("That folder has no FitXxxMotionEtc.pac. Pick a character's folder from an extracted Brawl disc, such as fighter\\mario.")
	}
	for _, e := range list {
		n := e.Name()
		if len(n) < 3+len(b.Name) || !strings.EqualFold(n[:3+len(b.Name)], "Fit"+b.Name) {
			continue
		}
		rest := n[3+len(b.Name):]
		if strings.EqualFold(rest, ".pac") {
			b.Moveset = n
		} else if costumeFile.MatchString(rest) {
			b.Costumes = append(b.Costumes, n)
		}
	}
	sort.Strings(b.Costumes)
	if b.Moveset == "" || len(b.Costumes) == 0 {
		return nil, fmt.Errorf("That folder is missing Fit%s.pac or its costumes (Fit%s00.pac).", b.Name, b.Name)
	}
	if !strings.HasSuffix(b.Costumes[0], "00.pac") {
		return nil, fmt.Errorf("That folder has no Fit%s00.pac, so it looks like part of a mod. Copy the character's folder from the disc, put the mod's files over it, and open that.", b.Name)
	}
	raw, err := os.ReadFile(filepath.Join(dir, b.Costumes[0]))
	if err != nil {
		return nil, err
	}
	p, err := brawl.OpenPac(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", b.Costumes[0], err)
	}
	e := p.Find(brawl.TypeModel, 0, 0)
	if e == nil {
		return nil, fmt.Errorf("%s has no model", b.Costumes[0])
	}
	for _, q := range p.Entries {
		if q != e && (q.Type != brawl.TypeTexture || q.Index != 0 || q.Group != 0) {
			d, err := brawl.BlankEntry(q, func(s string) string { return s })
			if err != nil {
				return nil, fmt.Errorf("%s: %w", b.Costumes[0], err)
			}
			b.extra += len(d) + 0x20
		}
	}
	if _, b.Bones, err = brawl.ReadModel(e.Data); err != nil {
		return nil, fmt.Errorf("%s: %w", b.Costumes[0], err)
	}
	if err = b.readMotion(dir); err != nil {
		return nil, err
	}
	if b.twin != nil && b.twin.readMotion(dir) != nil {
		b.twin = nil
	}
	return b, nil
}

func (b *Base) readMotion(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, b.Motion))
	if err != nil {
		return err
	}
	if b.motion, err = brawl.OpenPac(raw); err != nil {
		return fmt.Errorf("%s: %w", b.Motion, err)
	}
	if err = b.animations(b.motion, nil); err != nil {
		return fmt.Errorf("%s: %w", b.Motion, err)
	}
	if len(b.Slots) == 0 {
		return fmt.Errorf("%s has no animations in it", b.Motion)
	}
	return nil
}

func (b *Base) animations(p *brawl.Pac, path []*brawl.Entry) error {
	for _, e := range p.Entries {
		here := append(append([]*brawl.Entry{}, path...), e)
		if len(e.Data) > 4 && string(e.Data[:4]) == "ARC\x00" {
			q, err := brawl.OpenPac(e.Data)
			if err != nil {
				return err
			}
			if err = b.animations(q, here); err != nil || len(b.Slots) > 0 {
				return err
			}
			continue
		}
		if e.Type != brawl.TypeAnim || len(e.Data) < 4 || string(e.Data[:4]) != "bres" {
			continue
		}
		list, err := brawl.ReadRes(e.Data)
		if err != nil {
			return err
		}
		mine := false
		for _, r := range list {
			mine = mine || r.Folder == brawl.AnimsF && r.Name == "Wait1"
		}
		if !mine {
			continue
		}
		for _, r := range list {
			switch {
			case r.Folder == brawl.AnimClr:
				b.kept = append(b.kept, r)
			case r.Folder != brawl.AnimsF:
			default:
				b.clips = append(b.clips, r)
				b.Slots = append(b.Slots, Slot{Name: r.Name, Frames: r.Frames(), Loop: r.Loops()})
			}
		}
		b.path = here
		return nil
	}
	return nil
}

// put makes the motion file: the animations go in place of the old ones, and
// everything next to them is emptied.
func (b *Base) put(list []byte, rename func(string) string) ([]byte, error) {
	var fill func(p *brawl.Pac, deep int) ([]byte, error)
	fill = func(p *brawl.Pac, deep int) ([]byte, error) {
		q := *p
		q.Entries = nil
		for _, e := range p.Entries {
			n := *e
			var err error
			t := b.path[min(deep, len(b.path)-1)]
			switch {
			case deep >= len(b.path) || e.Type != t.Type || e.Index != t.Index || e.Group != t.Group:
				n.Data, err = brawl.BlankEntry(e, rename)
			case deep == len(b.path)-1:
				n.Data = list
			default:
				var in *brawl.Pac
				if in, err = brawl.OpenPac(e.Data); err == nil {
					n.Data, err = fill(in, deep+1)
				}
			}
			if err != nil {
				return nil, err
			}
			q.Entries = append(q.Entries, &n)
		}
		q.SetTitle(rename(q.Title()))
		return q.Bytes(), nil
	}
	return fill(b.motion, 0)
}

const (
	motionRoom  = 4400 << 10
	costumeRoom = 940 << 10
	minTextures = 220 << 10
)

type Job struct {
	Game     *game.Game
	F        *fighter.Fighter
	Base     *Base
	Out      string
	Progress func(step string, done float64)
	Notes    []string
	Edits    Edits
	Swaps    Swaps
	AllKeys  bool // leave the animations for the user to trim

	Over   int // how far the motion file is over the limit, in bytes
	shadow []int
	sizes  []size
}

type size struct {
	name  string
	bytes int
}

func (j *Job) note(f string, a ...any) { j.Notes = append(j.Notes, fmt.Sprintf(f, a...)) }

func UsedAnims(slots []Slot) (out []string) {
	seen := map[string]bool{}
	for _, s := range slots {
		for _, p := range s.Pieces {
			if !seen[p.Anim] {
				seen[p.Anim] = true
				out = append(out, p.Anim)
			}
		}
	}
	return
}

func (j *Job) Run() error {
	if j.Progress == nil {
		j.Progress = func(string, float64) {}
	}
	inside, _ := filepath.Rel(j.Base.Dir, j.Out)
	if inside == "." {
		return errors.New("Pick another output folder. That one holds the original files.")
	}
	files := filepath.Join(j.Out, "fighter", strings.ToLower(j.Base.Name))
	if err := os.MkdirAll(files, 0o755); err != nil {
		return err
	}
	j.Progress("Reading animations", 0)
	if first := j.F.Costumes[0]; j.F.Costume != first {
		f, err := j.F.Wear(j.Game, first)
		if err != nil {
			return err
		}
		j.F = f
	}
	slots := Plan(j.F, j.Base.Slots)
	useSwaps(slots, j.Swaps)
	anims := UsedAnims(slots)
	opt := Defaults
	m := Build(j.F, anims, opt)
	for opt.Triangles > 8000 {
		model, _, err := m.Files("x")
		if err != nil {
			return err
		}
		big := len(model) * m.heaviest() / max(1, m.Tris)
		if j.Base.extra+big+minTextures <= costumeRoom {
			break
		}
		opt.Triangles -= 2000
		m = Build(j.F, anims, opt)
	}
	if len(m.Dropped) > 0 {
		j.note("Left out, to keep the model small enough: %s.", strings.Join(m.Dropped, ", "))
	}

	tol := Fine
	if j.AllKeys {
		tol = Every
	}
	var motion, clips []byte
	var err error
	lengths := map[string]int{}
	limit := max(motionRoom, len(j.Base.motion.Bytes()))
	for try := 0; ; try++ {
		var list []*brawl.Res
		j.sizes = nil
		for i, s := range slots {
			if s.Same != "" {
				continue
			}
			var c *Clip
			if s.Swap != nil {
				c, err = m.Swapped(s.Name, *s.Swap, tol)
			} else {
				c, err = m.Clip(s.Name, s.Pieces, tol)
			}
			if err != nil {
				return err
			}
			c.Loop = s.Loop
			lengths[s.Name] = c.Frames
			a, vis := m.Resources(c)
			list = append(list, a)
			j.sizes = append(j.sizes, size{s.Name, a.Size()})
			if vis != nil && !strings.HasPrefix(s.Name, "ItemHand") {
				list = append(list, vis)
			}
			if i%10 == 0 {
				j.Progress("Converting animations", 0.05+0.4*float64(i)/float64(len(slots)))
			}
		}
		for _, r := range j.Base.kept {
			if t := brawl.Tint(r, m.materials()); t != nil {
				list = append(list, t)
			}
		}
		clips = brawl.WriteRes(list)
		if motion, err = j.Base.put(clips, j.rename()); err != nil {
			return err
		}
		if len(motion) <= limit || try == 5 || j.AllKeys {
			break
		}
		for k := range tol {
			tol[k] *= 1.5
		}
	}
	j.Over = max(0, len(motion)-limit)
	switch {
	case j.AllKeys && j.Over > 0:
		j.note("%s has every keyframe and is %d KB. The game has room for %d KB, so %d KB has to go before it loads. The sizes are at the end of this file.",
			j.Base.Motion, len(motion)>>10, limit>>10, (j.Over+1023)>>10)
	case j.AllKeys:
		j.note("%s has every keyframe and is %d KB, which fits in the game's %d KB.", j.Base.Motion, len(motion)>>10, limit>>10)
	case j.Over > 0:
		j.note("The animation file is %d KB, over the %d KB limit.", len(motion)>>10, limit>>10)
	}
	if err := os.WriteFile(filepath.Join(files, j.Base.Motion), motion, 0o644); err != nil {
		return err
	}
	if t := j.Base.twin; t != nil {
		if motion, err = t.put(clips, j.rename()); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(files, t.Motion), motion, 0o644); err != nil {
			return err
		}
	}
	var guesses, swaps []string
	for _, s := range slots {
		if s.Swap != nil {
			swaps = append(swaps, fmt.Sprintf("%s (%s from %s)", s.Name, s.Swap.Name, filepath.Base(s.Swap.Folder)))
		}
		if s.Guess {
			guesses = append(guesses, s.Name)
		}
	}
	if len(swaps) > 0 {
		j.note("These animations are from Brawl: %s. Hitboxes still come out on the frames they have in Smash 4.", strings.Join(swaps, ", "))
	}
	if len(guesses) > 0 {
		j.note("Smash 4 has nothing for these animations, so they hold a plain pose: %s.", strings.Join(guesses, ", "))
	}

	j.Progress("Converting the moveset", 0.5)
	set, err := j.Base.moveset()
	if err != nil {
		return err
	}
	v := &Moves{F: j.F, M: m, Set: set, Slots: slots, Clips: lengths, Base: j.Base.Bones, Edits: j.Edits}
	if err = v.Convert(); err != nil {
		return err
	}
	j.Notes = append(j.Notes, v.Log...)
	j.shadow = m.ShadowBones()
	set.SetShadowBones(j.shadow)
	raw, err := brawl.Blank(set.Save(), j.rename())
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(files, j.Base.Moveset), raw, 0o644); err != nil {
		return err
	}
	if err = j.others(files); err != nil {
		return err
	}

	j.Progress("Converting costumes", 0.55)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var bad error
	gate := make(chan bool, 3)
	done := 0
	list := j.wardrobe()
	for _, s := range []string{spares, blends} {
		if err = os.MkdirAll(filepath.Join(j.Out, s), 0o755); err != nil {
			return err
		}
	}
	for _, o := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- true
			defer func() { <-gate }()
			note, err := j.costume(m, o)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && bad == nil {
				bad = fmt.Errorf("%s: %w", o.file, err)
			}
			if note != "" {
				j.Notes = append(j.Notes, note)
			}
			done++
			j.Progress("Converting costumes", 0.55+0.35*float64(done)/float64(len(list)))
		}()
	}
	wg.Wait()
	if bad != nil {
		return bad
	}
	os.Remove(filepath.Join(j.Out, spares)) // only goes when empty
	j.wardrobeNotes(list)
	j.Progress("Saving sounds and menu pictures", 0.92)
	j.sounds()
	j.pictures()
	j.Progress("Done", 1)
	return j.report(files)
}

// outfit is one costume file to write. Its other contents come from the file in from.
type outfit struct {
	costume    int
	file, from string
	spare      bool
	blend      bool // save it for Blender too
}

const (
	spares = "more costumes"
	blends = "blender"
)

var numbered = regexp.MustCompile(`\d\d(_en)?\.pac$`)

// Every numbered Brawl costume gets a Smash 4 one. Those that are left over are
// saved beside them, for mods that have room for more.
func (j *Job) wardrobe() (list []outfit) {
	n := 0
	taken := map[string]bool{}
	saved := map[int]bool{}
	for _, file := range j.Base.Costumes {
		o := outfit{costume: j.F.Costumes[0], file: file, from: file}
		if numbered.MatchString(file) {
			o.costume = j.F.Costumes[n%len(j.F.Costumes)]
			n++
			o.blend = !saved[o.costume]
			saved[o.costume] = true
		}
		taken[strings.ToLower(file)] = true
		list = append(list, o)
	}
	for k := 0; n < len(j.F.Costumes) && k < 100; k++ {
		file := fmt.Sprintf("Fit%s%02d.pac", j.Base.Name, k)
		if !taken[strings.ToLower(file)] {
			list = append(list, outfit{j.F.Costumes[n], file, j.Base.Costumes[0], true, true})
			n++
		}
	}
	return
}

func (j *Job) wardrobeNotes(list []outfit) {
	var in, out []string
	for _, o := range list {
		s := fmt.Sprintf("%s is costume %d", o.file, o.costume+1)
		if o.spare {
			out = append(out, s)
		} else {
			in = append(in, s)
		}
	}
	j.note("%s.", strings.Join(in, ", "))
	if len(out) > 0 {
		j.note("%s has no slots for the rest, which are in \"%s\": %s.", j.Base.Name, spares, strings.Join(out, ", "))
	}
}

func (j *Job) costume(m *Model, o outfit) (note string, err error) {
	q, file := m, o.file
	if o.costume != j.F.Costume {
		f, err := j.F.Wear(j.Game, o.costume)
		if err != nil {
			return "", err
		}
		q = m.WithCostume(f)
	}
	dir := filepath.Join(j.Out, "fighter", strings.ToLower(j.Base.Name))
	if o.spare {
		dir = filepath.Join(j.Out, spares)
	}
	raw, err := os.ReadFile(filepath.Join(j.Base.Dir, o.from))
	if err != nil {
		return
	}
	p, err := brawl.OpenPac(raw)
	if err != nil {
		return
	}
	model, textures, shadow := p.Find(brawl.TypeModel, 0, 0), p.Find(brawl.TypeTexture, 0, 0), p.Find(brawl.TypeModel, 10, 0)
	if model == nil {
		return "", errors.New("no model in it")
	}
	rename := j.rename()
	for _, e := range p.Entries {
		if e != model && e != textures {
			if e.Data, err = brawl.BlankEntry(e, rename); err != nil {
				return
			}
		}
	}
	p.SetTitle(rename(p.Title()))
	if shadow != nil {
		if b, err := q.Shadow("Fit"+Title(j.F.Name)+"Shd", j.shadow); err != nil {
			return "", err
		} else if b != nil {
			shadow.Data = b
		}
	}
	name := "Fit" + Title(j.F.Name) + "00"
	limit := max(costumeRoom, len(raw))
	model.Data = nil
	if textures != nil {
		textures.Data = nil
	}
	rest := len(p.Bytes())
	for try := 0; ; try++ {
		body, skin, err := q.Files(name)
		if err != nil {
			return "", err
		}
		model.Data = body
		if textures != nil {
			textures.Data = skin
		} else if model.Data, err = q.File(name); err != nil { // Mr. Game & Watch
			return "", err
		}
		over := rest + len(body) + len(skin) - limit
		if over <= 0 || try == 4 {
			if over > 0 {
				note = fmt.Sprintf("%s is %d KB over the size limit.", file, over>>10)
			}
			break
		}
		opt := q.Opt
		opt.Room = min(opt.Room, len(skin)) - over - 2<<10
		if opt.Room < 96<<10 {
			opt.Room = 96 << 10
		}
		q = q.WithOptions(opt)
	}
	if o.blend {
		title := fmt.Sprintf("%s%02d", Title(j.F.Name), o.costume+1)
		b, err := q.Blend(title)
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(j.Out, blends, title+".blend"), b, 0o644); err != nil {
			return "", err
		}
	}
	out := p.Bytes()
	if err = os.WriteFile(filepath.Join(dir, file), out, 0o644); err != nil {
		return
	}
	pcs := func(s string) string { return strings.TrimSuffix(s, filepath.Ext(s)) + ".pcs" }
	if _, e := os.Stat(filepath.Join(j.Base.Dir, pcs(o.from))); e == nil {
		err = os.WriteFile(filepath.Join(dir, pcs(file)), brawl.Compress(out), 0o644)
	}
	return
}

func (j *Job) sounds() {
	n := 0
	for _, p := range j.Game.List("fighter/" + j.F.Name + "/sound/") {
		if !strings.HasSuffix(p, ".nus3bank") {
			continue
		}
		d, err := j.Game.Read(p)
		if err != nil {
			continue
		}
		list, err := sm4.Sounds(d)
		if err != nil {
			continue
		}
		dir := filepath.Join(j.Out, "sounds", strings.TrimSuffix(filepath.Base(p), ".nus3bank"))
		if os.MkdirAll(dir, 0o755) != nil {
			return
		}
		for _, s := range list {
			if os.WriteFile(filepath.Join(dir, clean(s.Name)+".wav"), wav(s), 0o644) == nil {
				n++
			}
		}
	}
	j.note("%d sounds saved as .wav. The game doesn't play them until you put them in a sound bank.", n)
}

func wav(s sm4.Sound) []byte {
	le := binary.LittleEndian
	n := 2 * len(s.PCM)
	b := append([]byte("RIFF"), 0, 0, 0, 0)
	le.PutUint32(b[4:], uint32(36+n))
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint32(b, uint32(s.Rate))
	b = le.AppendUint32(b, uint32(2*s.Rate))
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(n))
	for _, v := range s.PCM {
		b = le.AppendUint16(b, uint16(v))
	}
	return b
}

var artFile = regexp.MustCompile(`(?i)^(chr|stock)_\d+_(\w+?)_\d\d\.nut$`)

func (j *Job) pictures() {
	n := 0
	for _, p := range j.Game.List("ui/") {
		m := artFile.FindStringSubmatch(filepath.Base(p))
		if m == nil || !strings.EqualFold(m[2], j.F.Name) {
			continue
		}
		d, err := j.Game.Read(p)
		if err != nil {
			continue
		}
		t, err := sm4.Textures(d)
		if err != nil {
			continue
		}
		dir := filepath.Join(j.Out, "pictures")
		if os.MkdirAll(dir, 0o755) != nil {
			return
		}
		for _, im := range t {
			f, err := os.Create(filepath.Join(dir, strings.TrimSuffix(filepath.Base(p), ".nut")+".png"))
			if err != nil {
				return
			}
			if png.Encode(f, im) == nil {
				n++
			}
			f.Close()
			break
		}
	}
	j.note("%d menu pictures saved as .png.", n)
}

func (j *Job) report(files string) error {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\r\n", a...) }
	p("%s from Smash 4, on Brawl's %s", j.F.Name, j.Base.Name)
	p("")
	p("The files in %s go over the ones of the same name in fighter\\%s.", files, strings.ToLower(j.Base.Name))
	p("")
	p("What to know about this conversion:")
	for _, n := range j.Notes {
		p("- %s", n)
	}
	p("- The .blend files in \"%s\" have the converted model, one for each costume. Meshes that start out invisible are hidden.", blends)
	p("- %s's props, effects and voice are gone. The converted moves use sounds that all characters share.", j.Base.Name)
	p("- File names and a few value names inside %s still say %s, because the game looks for them.", j.Base.Moveset, j.Base.Name)
	p("- Kirby's copy of %s is not changed.", j.Base.Name)
	if j.AllKeys {
		p("")
		p("BrawlCrate uses up to three times the room for each key in an animation you edit, so go by the size of the saved file.")
		p("")
		p("Animations in %s, largest first:", j.Base.Motion)
		sort.SliceStable(j.sizes, func(a, b int) bool { return j.sizes[a].bytes > j.sizes[b].bytes })
		for _, s := range j.sizes {
			p("%7.1f KB  %s", float64(s.bytes)/1024, s.name)
		}
	}
	return os.WriteFile(filepath.Join(j.Out, "notes.txt"), []byte(b.String()), 0o644)
}

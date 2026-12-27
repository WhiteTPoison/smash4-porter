// Smash 4 Porter
package main

import (
	_ "embed"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	. "modernc.org/tk9.0"

	"smash4-porter/internal/convert"
	"smash4-porter/internal/fighter"
	"smash4-porter/internal/game"
	"smash4-porter/internal/view"
)

const title = "Smash 4 Porter"

var (
	//go:embed icons/256.png
	icon256 []byte
	//go:embed icons/32.png
	icon32 []byte
	//go:embed icons/16.png
	icon16 []byte
)

type app struct {
	set   settings
	game  *game.Game
	base  *convert.Base
	names []string
	cur   *fighter.Fighter
	anims []string
	play  player

	fighters, list     *ListboxWidget
	photos             [2]*Img
	slider             *TScaleWidget
	button             *TButtonWidget
	count              *TLabelWidget
	meshes, convertBtn *TButtonWidget
	moves              *TButtonWidget
	source             source
	keys               *TCheckbuttonWidget
	costume            *TComboboxWidget
	status             *TLabelWidget
	onto               *TComboboxWidget
	file               *MenuWidget
	places             []string // the folders in onto
	load               atomic.Int32
	clipTurn           atomic.Int32
	busy, building     bool
	tasks              []*task
	belt               belt
}

// Cocoa only allows windows on the main thread.
func init() { runtime.LockOSThread() }

func main() {
	if len(os.Args) > 1 {
		os.Exit(command(os.Args[1:]))
	}
	startTk()
	a := &app{set: loadSettings()}
	a.run()
}

func onUI(f func()) { PostEvent(f, false) }

func words(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func scrolledList(parent *Window, width int) (*ListboxWidget, *TFrameWidget) {
	f := parent.TFrame()
	bar := f.TScrollbar()
	list := f.Listbox(Width(width), Exportselection(false), Activestyle("none"), Borderwidth(1), Relief("solid"), Highlightthickness(0),
		Yscrollcommand(func(e *Event) { e.ScrollSet(bar) }))
	bar.Configure(Command(func(e *Event) { e.Yview(list) }))
	Pack(bar, Side("right"), Fill("y"))
	Pack(list, Side("left"), Fill("both"), Expand(true))
	return list, f
}

func (a *app) run() {
	if runtime.GOOS == "linux" {
		StyleThemeUse("clam")
		App.Configure(Background(StyleLookup("TFrame", "background")))
	}
	App.WmTitle(title)
	App.IconPhoto(DefaultIcon(), NewPhoto(Data(icon256)), NewPhoto(Data(icon32)), NewPhoto(Data(icon16)))
	WmMinSize(App, 960, 460)
	WmGeometry(App, "1080x640")
	a.menu()

	body := App.TFrame(Padding(8))
	Pack(body, Fill("both"), Expand(true))
	var frame *TFrameWidget
	Grid(body.TLabel(Txt("Character")), Row(0), Column(0), Sticky("w"))
	a.fighters, frame = scrolledList(body.Window, 20)
	Grid(frame, Row(1), Column(0), Sticky("news"), Padx("0 6"))
	Grid(body.TLabel(Txt("Animation")), Row(0), Column(1), Sticky("w"))
	a.list, frame = scrolledList(body.Window, 20)
	a.list.Configure(Selectmode("extended"))
	Grid(frame, Row(1), Column(1), Sticky("news"), Padx("0 6"))
	Bind(a.fighters, "<<ListboxSelect>>", Command(a.pick))
	Bind(a.list, "<<ListboxSelect>>", Command(a.pickAnim))
	for i := range 2 {
		head := body.TFrame()
		Grid(head, Row(0), Column(2+i), Sticky("ew"), Padx(fmt.Sprintf("0 %d", 6-6*i)), Pady("0 3"))
		if i == 0 {
			Pack(head.TLabel(Txt("Smash 4")), Side("left"))
		} else {
			a.buildSource(head)
		}
		c := body.Canvas(Width(260), Height(260), Background("#464a50"), Highlightthickness(0))
		a.photos[i] = NewPhoto()
		c.CreateImage(0, 0, Image(a.photos[i]), Anchor("nw"))
		Grid(c, Row(1), Column(2+i), Sticky("news"), Padx(fmt.Sprintf("0 %d", 6-6*i)))
		GridColumnConfigure(body, 2+i, Weight(1), Uniform("preview"))
		a.mouse(i, c)
	}
	GridRowConfigure(body, 1, Weight(1))
	a.belt.init(body)

	row := body.TFrame()
	Grid(row, Row(2), Column(0), Columnspan(4), Sticky("ew"), Pady("8 0"))
	a.button = row.TButton(Txt("Play"), Command(a.toggle))
	a.slider = row.TScale(From(0), To(1), Command(func() {
		v, _ := strconv.ParseFloat(a.slider.Get(), 64)
		a.stop()
		a.play.edit(func() { a.play.frame = int(v + 0.5) })
	}))
	a.count = row.TLabel(Width(10), Anchor("center"))
	a.meshes = row.TButton(Txt("Meshes..."), State("disabled"), Command(a.edit))
	a.moves = row.TButton(Txt("Moves..."), State("disabled"), Command(a.editMoves))
	a.convertBtn = row.TButton(Txt("Convert..."), State("disabled"), Command(a.convert))
	ticked := 0 // a bool shows as off
	if a.set.Keys {
		ticked = 1
	}
	a.keys = row.TCheckbutton(Txt("Keep all keyframes"), Variable(ticked), Command(func() {
		a.set.Keys = a.keys.Variable() == "1"
		a.set.save()
	}))
	Pack(a.button, Side("left"))
	Pack(a.convertBtn, Side("right"))
	Pack(a.keys, Side("right"), Padx("0 8"))
	Pack(a.moves, Side("right"), Padx("0 10"))
	Pack(a.meshes, Side("right"), Padx("0 6"))
	a.costume = row.TCombobox(State("disabled"), Width(3), Textvariable(""))
	Bind(a.costume, "<<ComboboxSelected>>", Command(a.pickCostume))
	Pack(a.costume, Side("right"), Padx("6 12"))
	Pack(row.TLabel(Txt("Costume")), Side("right"))
	Pack(a.count, Side("right"), Padx(6))
	Pack(a.slider, Side("left"), Fill("x"), Expand(true), Padx("8 0"))

	foot := body.TFrame()
	Grid(foot, Row(3), Column(0), Columnspan(4), Sticky("ew"), Pady("8 0"))
	a.onto = foot.TCombobox(State("disabled"), Width(18), Height(20), Textvariable(""))
	Bind(a.onto, "<<ComboboxSelected>>", Command(a.pickBase))
	a.status = foot.TLabel(Txt("Open your Smash 4 dump from the File menu."))
	Pack(a.onto, Side("right"), Padx("6 0"))
	Pack(foot.TLabel(Txt("Replaces")), Side("right"), Padx("12 0"))
	Pack(a.status, Side("left"), Fill("x"), Expand(true))

	go a.play.run()
	a.listPlaces()
	if a.set.Base != "" {
		a.useBase(a.set.Base, true)
	}
	if a.set.Game != "" {
		a.useGame(a.set.Game, true)
	}
	a.refresh()
	App.Center()
	App.Wait()
}

func (a *app) menu() {
	key, mod := "Ctrl", "Control"
	if runtime.GOOS == "darwin" {
		key, mod = "Command", "Command"
	}
	bar := Menu()
	file := bar.Menu(Tearoff(false))
	file.AddCommand(Lbl("Open Smash 4 dump..."), Underline(13), Accelerator(key+"+O"), Command(a.openDump))
	file.AddCommand(Lbl("Open Smash 4 content folder..."), Underline(21), Command(a.openFolder))
	file.AddSeparator()
	file.AddCommand(Lbl("Open Brawl fighter folder..."), Underline(5), Accelerator(key+"+B"), Command(a.openBrawl))
	file.AddCommand(Lbl("Open mod's fighter folder..."), Underline(5), Accelerator(key+"+M"), Command(a.openMod))
	file.AddCommand(Lbl("Close mod"), Underline(0), Command(a.closeMod))
	a.file = file
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddCommand(Lbl("Exit"), Underline(1), Command(func() { Destroy(App) }))
	}
	look := bar.Menu(Tearoff(false))
	look.AddCommand(Lbl("Front"), Underline(0), Command(func() { a.look(0) }))
	look.AddCommand(Lbl("Side"), Underline(0), Command(func() { a.look(-1.5708) }))
	look.AddCommand(Lbl("Back"), Underline(0), Command(func() { a.look(3.1416) }))
	look.AddSeparator()
	look.AddCommand(Lbl("Reset camera"), Underline(0), Command(func() {
		a.play.edit(func() {
			if a.play.scene != nil {
				a.play.cam = a.play.scene.cam
			}
		})
	}))
	bar.AddCascade(Lbl("File"), Underline(0), Mnu(file))
	bar.AddCascade(Lbl("View"), Underline(0), Mnu(look))
	App.Configure(Mnu(bar))
	Bind(App, "<"+mod+"-o>", Command(a.openDump))
	Bind(App, "<"+mod+"-b>", Command(a.openBrawl))
	Bind(App, "<"+mod+"-m>", Command(a.openMod))
}

func (a *app) refresh() {
	a.play.mu.Lock()
	pic, fresh, frame, frames := a.play.pic, a.play.fresh, a.play.shown, a.play.frames
	a.play.fresh = false
	a.play.mu.Unlock()
	if fresh {
		for i, p := range pic {
			if p != nil {
				a.photos[i].Put(p)
			}
		}
		a.slider.Configure(To(max(1, frames-1)), Value(frame))
		a.count.Configure(Txt(fmt.Sprintf("%d / %d", frame+1, frames)))
	}
	a.showWork()
	TclAfter(10*time.Millisecond, a.refresh)
}

func (a *app) say(f string, v ...any) { a.status.Configure(Txt(fmt.Sprintf(f, v...))) }

func (a *app) showError(err error) {
	a.say("%s", err.Error())
	MessageBox(Parent(App), Title(title), Icon("warning"), Msg(err.Error()))
}

// left drag rotates, right drag pans, wheel zooms
func (a *app) mouse(i int, c *CanvasWidget) {
	var x, y int
	Bind(c, "<Configure>", Command(func(e *Event) {
		w, _ := strconv.Atoi(e.Width)
		h, _ := strconv.Atoi(e.Height)
		a.play.edit(func() { a.play.size[i] = [2]int{w, h} })
	}))
	drag := func(f func(cam *view.Camera, dx, dy float64)) any {
		return Command(func(e *Event) {
			dx, dy := float64(e.X-x), float64(e.Y-y)
			x, y = e.X, e.Y
			a.play.edit(func() { f(&a.play.cam, dx, dy) })
		})
	}
	Bind(c, "<Button>", Command(func(e *Event) { x, y = e.X, e.Y }))
	Bind(c, "<B1-Motion>", drag(func(cam *view.Camera, dx, dy float64) {
		cam.Yaw += dx * 0.01
		cam.Pitch = max(-1.5, min(1.5, cam.Pitch+dy*0.01))
	}))
	pan := drag(func(cam *view.Camera, dx, dy float64) {
		cam.Target[1] += dy * cam.Dist * 0.0013
		s, k := view.Side(cam.Yaw)
		cam.Target[0] -= dx * cam.Dist * 0.0013 * s
		cam.Target[2] -= dx * cam.Dist * 0.0013 * k
	})
	// the right button is 2 on a Mac
	Bind(c, "<B2-Motion>", pan)
	Bind(c, "<B3-Motion>", pan)
	zoom := func(by float64) { a.play.edit(func() { a.play.cam.Dist *= by }) }
	Bind(c, "<MouseWheel>", Command(func(e *Event) {
		if e.Delta > 0 {
			zoom(0.9)
		} else {
			zoom(1 / 0.9)
		}
	}))
	// the low half of the delta is the vertical part
	Bind(c, "<TouchpadScroll>", Command(func(e *Event) {
		zoom(math.Exp(-float64(int16(e.Delta)) * 0.01))
	}))
}

func (a *app) look(yaw float64) {
	a.play.edit(func() { a.play.cam.Yaw, a.play.cam.Pitch = yaw, 0 })
}

func (a *app) toggle() {
	on := false
	a.play.edit(func() { a.play.playing = !a.play.playing; on = a.play.playing })
	if on {
		a.button.Configure(Txt("Stop"))
	} else {
		a.button.Configure(Txt("Play"))
	}
}

func (a *app) stop() {
	a.play.edit(func() { a.play.playing = false })
	a.button.Configure(Txt("Play"))
}

func (a *app) openDump() {
	if a.busy {
		return
	}
	f := GetOpenFile(Parent(App), Title("Open a Smash 4 dump"), Filetypes([]FileType{{TypeName: "Smash 4 dump", Extensions: []string{".wua"}}}))
	if len(f) > 0 && f[0] != "" {
		a.useGame(filepath.FromSlash(f[0]), false)
	}
}

func pickFolder(what, start string) string {
	o := []Opt{Parent(App), Title(what), Mustexist(true)}
	if start != "" {
		o = append(o, Initialdir(filepath.ToSlash(start)))
	}
	return filepath.FromSlash(ChooseDirectory(o...))
}

func (a *app) openFolder() {
	if a.busy {
		return
	}
	if d := pickFolder("Pick the game's content folder", ""); d != "" {
		a.useGame(d, false)
	}
}

func (a *app) useGame(path string, quiet bool) {
	a.say("Opening %s...", path)
	var g *game.Game
	var err error
	var names []string
	a.work("Opening the Smash 4 dump", func(func(string, float64)) {
		g, err = game.Open(path)
		if err == nil {
			for n := range fighter.List(g) {
				names = append(names, n)
			}
			sort.Slice(names, func(i, k int) bool { return fighter.FullName(names[i]) < fighter.FullName(names[k]) })
			if len(names) == 0 {
				err = fmt.Errorf("There are no characters in that dump.")
			}
		}
	}, func() {
		if err != nil {
			if quiet {
				a.say("Open your Smash 4 dump from the File menu.")
			} else {
				a.showError(err)
			}
			return
		}
		a.game, a.names = g, names
		a.set.Game = path
		a.set.save()
		var full []string
		for _, n := range names {
			full = append(full, fighter.FullName(n))
		}
		fill(a.fighters, full)
		a.say("%d characters.", len(names))
	})
}

func (a *app) useBase(path string, quiet bool) {
	var b *convert.Base
	var err error
	a.work("Opening the Brawl character", func(func(string, float64)) { b, err = convert.OpenBase(path) }, func() {
		if err != nil {
			a.showPlace()
			if !quiet {
				a.showError(err)
			}
			return
		}
		a.base = b
		a.set.Base = path
		a.set.save()
		a.showPlace()
		a.listFolders()
		a.fillAnims()
		a.enable()
		if a.cur != nil {
			a.say("%s replaces %s.", fighter.FullName(a.cur.Name), placeName(path))
		} else if a.game != nil {
			a.say("Pick a character from the list on the left.")
		}
	})
}

func (a *app) enable() {
	free := a.cur != nil && !a.busy && !a.building
	a.meshes.Configure(State(state(free)))
	a.moves.Configure(State(state(free && a.base != nil)))
	a.convertBtn.Configure(State(state(free && a.base != nil)))
	a.keys.Configure(State(state(!a.busy)))
	if len(a.places) > 0 && !a.busy {
		a.onto.Configure(State("readonly"))
	} else {
		a.onto.Configure(State("disabled"))
	}
	a.fighters.Configure(State(state(!a.busy)))
	if free {
		a.costume.Configure(State("readonly"))
	} else {
		a.costume.Configure(State("disabled"))
	}
	a.list.Configure(State(state(!a.busy)))
	a.showSource()
}

func state(on bool) string {
	if on {
		return "normal"
	}
	return "disabled"
}

func fill(l *ListboxWidget, items []string) {
	l.Delete(0, "end")
	l.Insert("end", words(items)...)
}

func (a *app) fillAnims() {
	at := selected(a.list)
	var rows []string
	for _, n := range a.anims {
		rows = append(rows, a.label(n))
	}
	fill(a.list, rows)
	if at >= 0 && at < len(rows) {
		a.list.SelectionSet(at)
	}
}

func selected(l *ListboxWidget) int {
	if s := l.Curselection(); len(s) > 0 {
		return s[0]
	}
	return -1
}

// build runs beside the window, so it only gets what it needs.
func build(f *fighter.Fighter, base *convert.Base) *scene {
	anims := f.Anims
	if base != nil {
		anims = convert.UsedAnims(convert.Plan(f, base.Slots))
	}
	return newScene(f, convert.Build(f, anims, convert.Defaults))
}

func (a *app) pick() {
	i := selected(a.fighters)
	if i < 0 || a.game == nil || a.busy {
		return
	}
	name, turn := a.names[i], a.load.Add(1)
	parts, edited := a.set.Parts[name]
	g, base := a.game, a.base
	who := fighter.FullName(name)
	a.say("Loading %s...", who)
	a.building = true
	a.enable()
	var f *fighter.Fighter
	var s *scene
	var err error
	a.work("Loading "+who, func(step func(string, float64)) {
		step("Reading the model and animations", -1)
		if f, err = fighter.Load(g, name, 0); err != nil || a.load.Load() != turn {
			return
		}
		if edited {
			f.Parts = parts
		}
		step("Making the Brawl version", -1)
		s = build(f, base)
	}, func() {
		if a.load.Load() != turn {
			return
		}
		a.building = false
		if err != nil {
			a.enable()
			a.showError(err)
			return
		}
		want := "Wait1"
		if k := selected(a.list); k >= 0 {
			want = a.anims[k]
		}
		a.cur, a.anims = f, f.Anims
		var costumes []string
		for i := range f.Costumes {
			costumes = append(costumes, strconv.Itoa(i+1))
		}
		a.costume.Configure(Values(costumes), Textvariable("1"))
		a.play.edit(func() { a.play.scene, a.play.clip, a.play.cam = s, nil, s.cam })
		a.listFolders()
		a.fillAnims()
		at := sort.SearchStrings(a.anims, want)
		if at == len(a.anims) || a.anims[at] != want {
			at = max(0, sort.SearchStrings(a.anims, "Wait1"))
		}
		at = min(at, len(a.anims)-1)
		a.list.SelectionClear(0, "end")
		a.list.SelectionSet(at)
		a.list.See(at)
		a.pickAnim()
		a.enable()
		t := fmt.Sprintf("%s: %d triangles in Brawl.", who, s.m.Tris)
		if len(s.m.Dropped) > 0 {
			t += " Left out to save room: " + strings.Join(s.m.Dropped, ", ")
		}
		a.say("%s", t)
	})
}

func (a *app) pickCostume() {
	i, _ := strconv.Atoi(a.costume.Textvariable())
	f, old, g := a.cur, a.play.scene, a.game
	if i < 1 || f == nil || old == nil || a.busy || a.building {
		return
	}
	turn := a.load.Add(1)
	a.building = true
	a.enable()
	var q *fighter.Fighter
	var s *scene
	var err error
	a.work(fmt.Sprintf("Loading costume %d", i), func(func(string, float64)) {
		if q, err = f.Wear(g, f.Costumes[i-1]); err == nil {
			s = newScene(q, old.m.WithCostume(q))
		}
	}, func() {
		if a.load.Load() != turn {
			return
		}
		a.building = false
		if err == nil {
			a.cur = q
			frame := 0
			a.play.edit(func() { a.play.scene, a.play.clip, frame = s, nil, a.play.frame })
			a.playAnim(frame)
		}
		a.enable()
		if err != nil {
			a.showError(err)
		}
	})
}

func (a *app) pickAnim() { a.playAnim(0) }

func (a *app) playAnim(frame int) {
	i := selected(a.list)
	s := a.play.scene
	if i < 0 || s == nil || i >= len(a.anims) {
		return
	}
	name := a.anims[i]
	q := a.swapOf(name)
	a.showSource()
	turn := a.clipTurn.Add(1)
	var c *clip
	var err error
	a.work("Loading "+name, func(func(string, float64)) { c, err = s.clip(name, q) }, func() {
		if a.clipTurn.Load() != turn || a.play.scene != s {
			return
		}
		if err != nil {
			a.say("%s", err.Error())
			return
		}
		a.play.edit(func() { a.play.clip, a.play.frame = c, min(frame, c.frames-1) })
	})
}

func (a *app) edit() {
	f := a.cur
	base := a.base
	show := func(p fighter.Parts) {
		turn := a.load.Add(1)
		a.building = true
		a.enable()
		g := f.With(p)
		var s *scene
		a.work("Changing the meshes", func(func(string, float64)) { s = build(g, base) }, func() {
			if a.load.Load() != turn {
				return
			}
			a.building = false
			a.cur = g
			frame := 0
			a.play.edit(func() { a.play.scene, a.play.clip, frame = s, nil, a.play.frame })
			a.playAnim(frame)
			a.enable()
		})
	}
	p, ok := editMeshes(f, show)
	if !ok {
		show(f.Parts)
		return
	}
	show(p)
	a.set.Parts[f.Name] = p
	a.set.save()
}

func (a *app) editMoves() {
	f, m, base := a.cur, a.play.scene.m, a.base
	var list []convert.Move
	var err error
	a.busy = true
	a.enable()
	a.work("Reading the moves", func(func(string, float64)) { list, err = convert.ListMoves(f, m, base) }, func() {
		a.busy = false
		a.enable()
		if err == nil && len(list) == 0 {
			err = fmt.Errorf("None of the moves of %s hit.", fighter.FullName(f.Name))
		}
		if err != nil {
			a.showError(err)
			return
		}
		a.showWork()
		if e, ok := editMoves(fighter.FullName(f.Name), list, a.set.Moves[f.Name]); ok {
			a.set.Moves[f.Name] = e
			a.set.save()
		}
	})
}

func (a *app) convert() {
	out := pickFolder("Where should the converted files go?", a.set.Out)
	if out == "" {
		return
	}
	a.set.Out = out
	a.set.save()
	who, over := fighter.FullName(a.cur.Name), fighter.FullName(a.base.Name)
	// Windows drops a dot at the end
	out = filepath.Join(out, strings.TrimRight(who+" on "+over, "."))
	a.stop()
	a.busy = true
	a.enable()
	a.say("Converting %s...", who)
	j := &convert.Job{Game: a.game, F: a.cur, Base: a.base, Out: out, AllKeys: a.set.Keys, Edits: a.set.Moves[a.cur.Name], Swaps: a.set.Swaps[a.cur.Name]}
	var err error
	a.work("Converting "+who, func(step func(string, float64)) {
		j.Progress = step
		err = j.Run()
	}, func() {
		a.busy = false
		a.enable()
		if err != nil {
			a.showError(err)
			return
		}
		a.say("Saved in %s", out)
		a.showWork()
		msg := "Saved in " + out + ".\n\nnotes.txt in that folder says what still has to be done by hand."
		if j.AllKeys && j.Over > 0 {
			msg += "\n\nThe animations have every keyframe and are too big for the game until you trim them. The sizes are in notes.txt."
		}
		MessageBox(Parent(App), Title(title), Icon("info"), Msg(msg))
	})
}

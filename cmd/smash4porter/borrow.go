package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	. "modernc.org/tk9.0"

	"smash4-porter/internal/convert"
	"smash4-porter/internal/fighter"
)

const (
	fromGame  = "Smash 4"
	elsewhere = "Other folder..."
)

// source is the pair of boxes above the Brawl view that say where the animation is from.
type source struct {
	who, name *TComboboxWidget
	folders   []string
	extra     []string // picked by hand
	names     []string // animations of the character in who

	f     *fighter.Fighter
	base  *convert.Base
	slots map[string][]convert.Slot // by Smash 4 animation
}

func (a *app) buildSource(head *TFrameWidget) {
	q := &a.source
	Grid(head.TLabel(Txt("Brawl, animation from")), Row(0), Column(0), Sticky("w"))
	q.who = head.TCombobox(State("disabled"), Width(11), Height(20), Textvariable(fromGame))
	q.name = head.TCombobox(State("readonly"), Width(16), Height(20), Textvariable(""))
	Grid(q.who, Row(0), Column(1), Padx("6 0"))
	GridColumnConfigure(head, 2, Weight(1))
	Bind(q.who, "<<ComboboxSelected>>", Command(a.pickSource))
	Bind(q.name, "<<ComboboxSelected>>", Command(func() {
		if i := a.sourceFolder(); i >= 0 {
			a.swap(q.folders[i], q.name.Textvariable())
		}
	}))
}

// slotsOf returns the Brawl animations a Smash 4 one becomes, without the ones it only fills in for.
func (a *app) slotsOf(anim string) (out []convert.Slot) {
	q := &a.source
	if a.cur == nil || a.base == nil {
		return nil
	}
	if q.f != a.cur || q.base != a.base {
		q.f, q.base, q.slots = a.cur, a.base, map[string][]convert.Slot{}
		for _, s := range convert.Plan(a.cur, a.base.Slots) {
			k := s.Pieces[0].Anim
			q.slots[k] = append(q.slots[k], s)
		}
	}
	all := q.slots[anim]
	for _, s := range all {
		if s.Name == anim || !s.Guess {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return all
	}
	slices.SortStableFunc(out, func(x, y convert.Slot) int {
		return strings.Compare(fmt.Sprint(x.Name != anim), fmt.Sprint(y.Name != anim))
	})
	return
}

func (a *app) swapOf(anim string) *convert.Swap {
	if a.cur == nil {
		return nil
	}
	for _, s := range a.slotsOf(anim) {
		if w, ok := a.set.Swaps[a.cur.Name][s.Name]; ok {
			return &w
		}
	}
	return nil
}

func (a *app) label(anim string) string {
	if a.swapOf(anim) != nil {
		return anim + " *"
	}
	return anim
}

// listFolders finds the characters next to the opened one.
func (a *app) listFolders() {
	q := &a.source
	q.folders = nil
	if a.base == nil {
		return
	}
	add := func(dir string) {
		if !slices.ContainsFunc(q.folders, func(s string) bool { return strings.EqualFold(s, dir) }) {
			q.folders = append(q.folders, dir)
		}
	}
	add(a.base.Dir)
	parent := filepath.Dir(a.base.Dir)
	list, _ := os.ReadDir(parent)
	for _, e := range list {
		if m, _ := filepath.Glob(filepath.Join(parent, e.Name(), "Fit*Motion*.pac")); len(m) > 0 {
			add(filepath.Join(parent, e.Name()))
		}
	}
	for _, d := range q.extra {
		add(d)
	}
	if a.cur != nil {
		for _, w := range a.set.Swaps[a.cur.Name] {
			add(w.Folder)
		}
	}
	values := []string{fromGame}
	for i := range q.folders {
		values = append(values, q.title(i))
	}
	q.who.Configure(Values(append(values, elsewhere)))
}

func (q *source) title(i int) string {
	name := filepath.Base(q.folders[i])
	for k, d := range q.folders[:i] {
		if k != i && strings.EqualFold(filepath.Base(d), name) {
			return q.folders[i]
		}
	}
	return name
}

func (a *app) sourceFolder() int {
	q := &a.source
	for i := range q.folders {
		if q.title(i) == q.who.Textvariable() {
			return i
		}
	}
	return -1
}

// showSource sets the boxes for the selected animation.
func (a *app) showSource() {
	q := &a.source
	i := selected(a.list)
	on := i >= 0 && i < len(a.anims) && !a.busy && !a.building && len(a.slotsOf(a.anims[i])) > 0
	if on {
		q.who.Configure(State("readonly"))
	} else {
		q.who.Configure(State("disabled"))
	}
	var w *convert.Swap
	if on {
		w = a.swapOf(a.anims[i])
	}
	if w == nil {
		q.who.Configure(Textvariable(fromGame))
		GridRemove(q.name.Window)
		return
	}
	k := slices.IndexFunc(q.folders, func(s string) bool { return strings.EqualFold(s, w.Folder) })
	if k < 0 {
		a.listFolders()
		k = slices.IndexFunc(q.folders, func(s string) bool { return strings.EqualFold(s, w.Folder) })
	}
	q.who.Configure(Textvariable(q.title(k)))
	a.showNames(w.Folder, w.Name)
}

func (a *app) showNames(folder, name string) bool {
	q := &a.source
	b, err := convert.OpenOnce(folder)
	if err != nil {
		a.say("%s", err.Error())
		GridRemove(q.name.Window)
		return false
	}
	q.names = nil
	for _, s := range b.Slots {
		q.names = append(q.names, s.Name)
	}
	slices.Sort(q.names)
	q.name.Configure(Values(q.names), Textvariable(name))
	Grid(q.name, Row(0), Column(2), Sticky("ew"), Padx("6 0"))
	return true
}

func (a *app) pickSource() {
	q := &a.source
	switch q.who.Textvariable() {
	case fromGame:
		a.swap("", "")
		return
	case elsewhere:
		d := pickFolder("Pick a character's folder from an extracted Brawl disc (fighter/mario)", filepath.Dir(a.base.Dir))
		if d == "" {
			a.showSource()
			return
		}
		if _, err := convert.OpenOnce(d); err != nil {
			a.showSource()
			a.showError(err)
			return
		}
		q.extra = append(q.extra, d)
		a.listFolders()
		a.swap(d, "")
		return
	}
	if i := a.sourceFolder(); i >= 0 {
		a.swap(q.folders[i], "")
	}
}

// swap changes where the selected animations are from. Without a name they use the ones with
// their own name, and without a folder the ones from Smash 4.
func (a *app) swap(folder, name string) {
	if a.cur == nil {
		return
	}
	var b *convert.Base
	if folder != "" {
		var err error
		if b, err = convert.OpenOnce(folder); err != nil {
			a.showSource()
			a.showError(err)
			return
		}
	}
	swaps := a.set.Swaps[a.cur.Name]
	if swaps == nil {
		swaps = convert.Swaps{}
		a.set.Swaps[a.cur.Name] = swaps
	}
	picked := a.list.Curselection()
	var missing []string
	for _, i := range picked {
		slots := a.slotsOf(a.anims[i])
		found := false
		for _, s := range slots {
			from := name
			if from == "" {
				from = s.Name
			}
			switch {
			case b == nil:
				delete(swaps, s.Name)
			case slices.ContainsFunc(b.Slots, func(x convert.Slot) bool { return x.Name == from }):
				swaps[s.Name] = convert.Swap{Folder: folder, Name: from}
				found = true
			}
		}
		if b != nil && !found && len(slots) > 0 {
			missing = append(missing, a.anims[i])
		}
	}
	a.set.save()
	for _, i := range picked {
		a.list.Delete(i)
		a.list.Insert(i, a.label(a.anims[i]))
	}
	for _, i := range picked {
		a.list.SelectionSet(i)
	}
	a.playAnim(0)
	who := filepath.Base(folder)
	switch {
	case len(missing) == 0:
		a.say("")
	case len(picked) == 1:
		a.source.who.Configure(Textvariable(who))
		a.showNames(folder, "")
		a.say("%s has no %s. Pick another of its animations above the Brawl view.", who, missing[0])
	default:
		a.say("%s doesn't have %s.", who, strings.Join(missing, ", "))
	}
}

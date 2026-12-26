package main

import (
	"fmt"
	"sort"
	"strings"

	. "modernc.org/tk9.0"

	"smash4-porter/internal/fighter"
)

const (
	always = "Always"
	never  = "Never"
	only   = "Only in these animations"
	except = "In all but these animations"
)

func copyParts(p fighter.Parts) fighter.Parts {
	q := fighter.Parts{Hidden: map[string]bool{}, Only: map[string]string{}}
	for k, v := range p.Hidden {
		q.Hidden[k] = v
	}
	for k, v := range p.Only {
		q.Only[k] = v
	}
	for _, g := range p.Groups {
		c := map[int][]string{}
		for k, v := range g.Choices {
			c[k] = append([]string{}, v...)
		}
		q.Groups = append(q.Groups, fighter.Group{ID: g.ID, Choices: c, Start: g.Start})
	}
	return q
}

func switchName(g, c int) string { return fmt.Sprintf("When switch %d is at %d", g, c) }

func rule(p fighter.Parts, mesh string) (kind, list string) {
	if p.Hidden[mesh] {
		return never, ""
	}
	if s := p.Only[mesh]; s != "" {
		if strings.HasPrefix(s, "!") {
			return except, s[1:]
		}
		return only, s
	}
	for _, g := range p.Groups {
		for c, l := range g.Choices {
			for _, n := range l {
				if n == mesh {
					return switchName(g.ID, c), ""
				}
			}
		}
	}
	return always, ""
}

func setRule(p *fighter.Parts, mesh, kind, list string) {
	delete(p.Hidden, mesh)
	delete(p.Only, mesh)
	for _, g := range p.Groups {
		for c, l := range g.Choices {
			var keep []string
			for _, n := range l {
				if n != mesh {
					keep = append(keep, n)
				}
			}
			g.Choices[c] = keep
			if kind == switchName(g.ID, c) {
				g.Choices[c] = append(g.Choices[c], mesh)
			}
		}
	}
	switch {
	case kind == never:
		p.Hidden[mesh] = true
	case kind == only && list != "":
		p.Only[mesh] = list
	case kind == except && list != "":
		p.Only[mesh] = "!" + list
	}
}

func editMeshes(f *fighter.Fighter, apply func(fighter.Parts)) (fighter.Parts, bool) {
	p := copyParts(f.Parts)
	meshes := f.Loose()
	sort.Strings(meshes)
	kinds := []string{always, never}
	for _, g := range p.Groups {
		var cs []int
		for c := range g.Choices {
			cs = append(cs, c)
		}
		sort.Ints(cs)
		for _, c := range cs {
			kinds = append(kinds, switchName(g.ID, c))
		}
	}
	kinds = append(kinds, only, except)

	win := App.Toplevel()
	win.WmTitle("Meshes")
	WmTransient(win.Window, App)
	WmMinSize(win.Window, 460, 340)
	body := win.TFrame(Padding(10))
	Pack(body, Fill("both"), Expand(true))

	list, listFrame := scrolledList(body.Window, 26)
	list.Insert("end", words(meshes)...)
	when := body.TCombobox(State("disabled"), Values(kinds), Textvariable(""), Width(34))
	names := body.TEntry(State("disabled"), Textvariable(""), Width(34))

	current := -1
	editable := func(kind string) {
		if kind == only || kind == except {
			names.Configure(State("normal"))
		} else {
			names.Configure(State("disabled"))
		}
	}
	show := func() {
		if current < 0 {
			return
		}
		kind, anims := rule(p, meshes[current])
		when.Configure(State("readonly"), Textvariable(kind))
		names.Configure(Textvariable(anims))
		editable(kind)
	}
	change := func() {
		if current < 0 {
			return
		}
		kind, anims := when.Textvariable(), strings.TrimSpace(names.Textvariable())
		editable(kind)
		if k, l := rule(p, meshes[current]); k == kind && l == anims {
			return
		}
		setRule(&p, meshes[current], kind, anims)
		apply(copyParts(p))
	}
	Bind(list, "<<ListboxSelect>>", Command(func() {
		change()
		if s := list.Curselection(); len(s) > 0 {
			current = s[0]
			show()
		}
	}))
	Bind(when, "<<ComboboxSelected>>", Command(change))
	Bind(names, "<Return>", Command(change))
	Bind(names, "<FocusOut>", Command(change))

	Grid(listFrame, Row(0), Column(0), Rowspan(5), Sticky("news"), Padx("0 10"))
	Grid(body.TLabel(Txt("Shows:")), Row(0), Column(1), Sticky("w"))
	Grid(when, Row(1), Column(1), Sticky("ew"), Pady("2 10"))
	Grid(body.TLabel(Txt("Animations (names or how they start, with commas):")), Row(2), Column(1), Sticky("w"))
	Grid(names, Row(3), Column(1), Sticky("ew"), Pady("2 0"))
	GridRowConfigure(body, 4, Weight(1))
	GridColumnConfigure(body, 1, Weight(1))

	saved := false
	buttons := body.TFrame()
	Grid(buttons, Row(5), Column(0), Columnspan(2), Sticky("ew"), Pady("10 0"))
	Pack(buttons.TButton(Txt("Reset"), Command(func() {
		p = copyParts(f.Guess())
		show()
		apply(copyParts(p))
	})), Side("left"))
	Pack(buttons.TButton(Txt("Cancel"), Command(func() { Destroy(win) })), Side("right"))
	Pack(buttons.TButton(Txt("OK"), Command(func() {
		change()
		saved = true
		Destroy(win)
	})), Side("right"), Padx("0 6"))
	Bind(win, "<Escape>", Command(func() { Destroy(win) }))

	win.WaitVisibility()
	win.Center()
	GrabSet(win)
	win.Wait()
	return p, saved
}

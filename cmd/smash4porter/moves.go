package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	. "modernc.org/tk9.0"

	"smash4-porter/internal/convert"
)

var moveNames = map[string]string{
	"Attack11": "Jab 1", "Attack12": "Jab 2", "Attack13": "Jab 3",
	"Attack100Start": "Rapid jab start", "Attack100": "Rapid jab", "Attack100End": "Rapid jab end", "AttackEnd": "Rapid jab end",
	"AttackDash": "Dash attack",
	"AttackS3S":  "Forward tilt", "AttackS3Hi": "Forward tilt, up", "AttackS3Lw": "Forward tilt, down",
	"AttackHi3": "Up tilt", "AttackLw3": "Down tilt",
	"AttackS4S": "Forward smash", "AttackS4Hi": "Forward smash, up", "AttackS4Lw": "Forward smash, down",
	"AttackHi4": "Up smash", "AttackLw4": "Down smash",
	"AttackAirN": "Neutral air", "AttackAirF": "Forward air", "AttackAirB": "Back air", "AttackAirHi": "Up air", "AttackAirLw": "Down air",
	"CatchAttack": "Pummel", "ThrowF": "Forward throw", "ThrowB": "Back throw", "ThrowHi": "Up throw", "ThrowLw": "Down throw",
	"DownAttackU": "Get-up attack, face up", "DownAttackD": "Get-up attack, face down", "SlipAttack": "Trip attack",
	"CliffAttackQuick": "Ledge attack", "CliffAttackSlow": "Ledge attack, over 100%",
}

var (
	specialMove  = regexp.MustCompile(`^Special(Air)?(N|S|Hi|Lw)`)
	specialNames = map[string]string{"N": "Neutral special", "S": "Side special", "Hi": "Up special", "Lw": "Down special"}
)

func moveName(sub string) string {
	if n := moveNames[sub]; n != "" {
		return n
	}
	if m := specialMove.FindStringSubmatch(sub); m != nil {
		if m[1] != "" {
			return specialNames[m[2]] + ", air"
		}
		return specialNames[m[2]]
	}
	if strings.HasPrefix(sub, "FinalAir") {
		return "Final Smash, air"
	}
	if strings.HasPrefix(sub, "Final") {
		return "Final Smash"
	}
	return sub
}

var effects = []struct {
	id   int
	name string
}{{0, "Normal"}, {2, "Slash"}, {3, "Electric"}, {4, "Freezing"}, {5, "Flame"}, {6, "Coin"}, {7, "Reverse"}, {8, "Trip"}, {9, "Sleep"},
	{0xB, "Bury"}, {0xC, "Stun"}, {0xE, "Flower"}, {0x11, "Grass"}, {0x12, "Water"}, {0x13, "Darkness"}, {0x14, "Paralyze"}, {0x15, "Aura"}}

func effectName(id int) string {
	for _, e := range effects {
		if e.id == id {
			return e.name
		}
	}
	return fmt.Sprintf("Type %d", id)
}

func number(low, high int, at func(h *convert.Hit) *int) (func(convert.Hit) string, func(*convert.Move, int, string) error) {
	return func(h convert.Hit) string { return strconv.Itoa(*at(&h)) },
		func(m *convert.Move, i int, s string) error {
			n, err := strconv.Atoi(s)
			if err != nil || n < low || n > high {
				return fmt.Errorf("That has to be a whole number from %d to %d.", low, high)
			}
			*at(&m.Hits[i]) = n
			return nil
		}
}

type field struct {
	title string
	width int
	get   func(convert.Hit) string
	set   func(m *convert.Move, i int, s string) error
}

func hitboxOnly(get func(convert.Hit) string) func(convert.Hit) string {
	return func(h convert.Hit) string {
		if h.Throw {
			return ""
		}
		return get(h)
	}
}

func fields() []field {
	frame := func(set func(*convert.Move, int, int) error) func(*convert.Move, int, string) error {
		return func(m *convert.Move, i int, s string) error {
			n, err := strconv.Atoi(s)
			if err != nil {
				return fmt.Errorf("Frames are whole numbers.")
			}
			return set(m, i, n)
		}
	}
	whole := func(title string, width, low, high int, at func(h *convert.Hit) *int) field {
		get, set := number(low, high, at)
		return field{title, width, get, set}
	}
	return []field{
		{"First frame", 80, hitboxOnly(func(h convert.Hit) string { return strconv.Itoa(h.Start) }), frame((*convert.Move).SetStart)},
		{"Last frame", 80, hitboxOnly(func(h convert.Hit) string { return strconv.Itoa(h.End) }), frame((*convert.Move).SetEnd)},
		whole("Damage", 65, 0, 999, func(h *convert.Hit) *int { return &h.Damage }),
		whole("Angle", 55, 0, 368, func(h *convert.Hit) *int { return &h.Angle }),
		whole("Base knockback", 105, 0, 999, func(h *convert.Hit) *int { return &h.Base }),
		whole("Growth", 60, 0, 999, func(h *convert.Hit) *int { return &h.Growth }),
		whole("Set knockback", 95, 0, 999, func(h *convert.Hit) *int { return &h.Set }),
		{"Size", 55, hitboxOnly(func(h convert.Hit) string { return strconv.FormatFloat(h.Size, 'f', -1, 64) }), func(m *convert.Move, i int, s string) error {
			v, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
			if err != nil || !(v >= 0 && v <= 200) {
				return fmt.Errorf("The size has to be a number from 0 to 200.")
			}
			m.Hits[i].Size = math.Round(v*1000) / 1000
			return nil
		}},
		{"Effect", 75, func(h convert.Hit) string { return effectName(h.Effect) }, func(m *convert.Move, i int, s string) error {
			for _, e := range effects {
				if e.name == s {
					m.Hits[i].Effect = e.id
				}
			}
			return nil
		}},
	}
}

const (
	firstFrame, lastFrame = 0, 1
	sizeField             = 7
	effectField           = 8
)

func orderMoves(list []convert.Move) {
	order := []string{"Attack1", "AttackEnd", "AttackDash", "AttackS3", "AttackHi3", "AttackLw3", "AttackS4", "AttackHi4", "AttackLw4", "AttackAir",
		"CatchAttack", "Throw", "Special", "Final"}
	at := func(m convert.Move) int {
		for i, p := range order {
			if strings.HasPrefix(m.Name, p) {
				return i
			}
		}
		return len(order)
	}
	sort.SliceStable(list, func(i, j int) bool { return at(list[i]) < at(list[j]) })
}

// editMoves shows the converted hitboxes. It gives back what was changed.
func editMoves(who string, moves []convert.Move, old convert.Edits) (convert.Edits, bool) {
	orderMoves(moves)
	now := make([]convert.Move, len(moves))
	for i, m := range moves {
		now[i] = m.Copy()
		if e, ok := old[m.Name]; ok && slices.Equal(e.Was, m.Hits) && len(e.Now) == len(m.Hits) {
			now[i].Hits = slices.Clone(e.Now)
		}
	}
	cols := fields()

	win := App.Toplevel()
	win.WmTitle("Moves of " + who)
	WmTransient(win.Window, App)
	WmMinSize(win.Window, 760, 420)
	body := win.TFrame(Padding(10))
	Pack(body, Fill("both"), Expand(true))

	list, listFrame := scrolledList(body.Window, 26)
	label := func(i int) string {
		s := moveName(moves[i].Name)
		if !slices.Equal(moves[i].Hits, now[i].Hits) {
			s += " *"
		}
		return s
	}
	var names []string
	for i := range moves {
		names = append(names, label(i))
	}
	list.Insert("end", words(names)...)

	right := body.TFrame()
	head := right.TLabel(Txt(""))
	tableFrame := right.TFrame()
	bar := tableFrame.TScrollbar()
	var ids []string
	for i := range cols {
		ids = append(ids, fmt.Sprintf("c%d", i))
	}
	table := tableFrame.TTreeview(Columns(strings.Join(ids, " ")), Show("headings"), Selectmode("extended"), Height(10),
		Yscrollcommand(func(e *Event) { e.ScrollSet(bar) }))
	bar.Configure(Command(func(e *Event) { e.Yview(table) }))
	for i, c := range cols {
		table.Heading(ids[i], Txt(c.title), Anchor("w"))
		table.Column(ids[i], Width(c.width), Anchor("w"))
	}
	Pack(bar, Side("right"), Fill("y"))
	Pack(table, Side("left"), Fill("both"), Expand(true))

	form := right.TFrame()
	entries := make([]*TEntryWidget, len(cols))
	var effect *TComboboxWidget
	for i, c := range cols {
		row, col := i/3, i%3*2
		Grid(form.TLabel(Txt(c.title)), Row(row), Column(col), Sticky("w"), Pady("0 4"))
		var w Widget
		if i == effectField {
			var kinds []string
			for _, e := range effects {
				kinds = append(kinds, e.name)
			}
			effect = form.TCombobox(State("disabled"), Values(kinds), Textvariable(""), Width(10))
			w = effect
		} else {
			entries[i] = form.TEntry(State("disabled"), Textvariable(""), Width(8))
			w = entries[i]
		}
		Grid(w, Row(row), Column(col+1), Sticky("w"), Padx("6 18"), Pady("0 4"))
	}
	note := right.TLabel(Txt(""))

	current := -1
	var picked []int
	cells := func(i int) (out []string) {
		for _, c := range cols {
			out = append(out, c.get(now[current].Hits[i]))
		}
		return
	}
	// what the fields were filled with, "" when the selected hitboxes differ
	shown := make([]string, len(cols))
	fill := func() {
		for c := range cols {
			s, open := "", len(picked) > 0
			for k, i := range picked {
				v := cols[c].get(now[current].Hits[i])
				if k == 0 {
					s = v
				} else if v != s {
					s = ""
				}
				switch c {
				case firstFrame:
					open = open && now[current].Timed
				case lastFrame:
					open = open && now[current].Ends(i)
				case sizeField:
					open = open && !now[current].Hits[i].Throw
				}
			}
			shown[c] = s
			if c == effectField {
				if open {
					effect.Configure(State("readonly"), Textvariable(s))
				} else {
					effect.Configure(State("disabled"), Textvariable(s))
				}
				continue
			}
			entries[c].Configure(State(state(open)), Textvariable(s))
		}
	}
	redraw := func() {
		for i := range now[current].Hits {
			table.Item(fmt.Sprintf("r%d", i), Values(cells(i)))
		}
		list.Delete(current)
		list.Insert(current, label(current))
		list.SelectionSet(current)
	}
	// take reads the fields. It reports false when one of them can't be used.
	take := func() bool {
		if current < 0 || len(picked) == 0 {
			return true
		}
		m, changed := now[current].Copy(), false
		for c := range cols {
			s := ""
			if c == effectField {
				s = effect.Textvariable()
			} else {
				s = strings.TrimSpace(entries[c].Textvariable())
			}
			if s == shown[c] || s == "" {
				continue
			}
			for _, i := range picked {
				if err := cols[c].set(&m, i, s); err != nil {
					note.Configure(Txt(cols[c].title + ": " + err.Error()))
					return false
				}
			}
			changed = true
		}
		note.Configure(Txt(""))
		if changed {
			now[current] = m
			redraw()
			fill()
		}
		return true
	}
	show := func(i int) {
		var rows []any
		if current >= 0 {
			for k := range now[current].Hits {
				rows = append(rows, fmt.Sprintf("r%d", k))
			}
			table.Delete(rows...)
		}
		current, picked = i, nil
		note.Configure(Txt(""))
		m := &now[i]
		text := fmt.Sprintf("%s (%s), %d frames", moveName(m.Name), m.Name, m.Frames)
		if !m.Timed {
			text += ". Its frames can't be changed here."
		}
		head.Configure(Txt(text))
		for k := range m.Hits {
			table.Insert("", "end", Id(fmt.Sprintf("r%d", k)), Values(cells(k)))
		}
		if len(m.Hits) > 0 {
			picked = []int{0}
			table.Selection("set", "r0")
		}
		fill()
	}
	pickRows := func() {
		var rows []int
		for _, s := range table.Selection("") {
			if i, err := strconv.Atoi(strings.TrimPrefix(s, "r")); err == nil && i < len(now[current].Hits) {
				rows = append(rows, i)
			}
		}
		slices.Sort(rows)
		if slices.Equal(rows, picked) {
			return
		}
		take()
		picked = rows
		fill()
	}
	Bind(list, "<<ListboxSelect>>", Command(func() {
		if s := list.Curselection(); len(s) > 0 && s[0] != current {
			i := s[0]
			take()
			list.SelectionClear(0, "end")
			list.SelectionSet(i)
			show(i)
		}
	}))
	Bind(table, "<<TreeviewSelect>>", Command(pickRows))
	for _, e := range entries {
		if e != nil {
			Bind(e, "<Return>", Command(func() { take() }))
			Bind(e, "<FocusOut>", Command(func() { take() }))
		}
	}
	Bind(effect, "<<ComboboxSelected>>", Command(func() { take() }))

	Grid(listFrame, Row(0), Column(0), Sticky("news"), Padx("0 10"))
	Grid(right, Row(0), Column(1), Sticky("news"))
	GridRowConfigure(body, 0, Weight(1))
	GridColumnConfigure(body, 1, Weight(1))
	Grid(head, Row(0), Column(0), Sticky("w"), Pady("0 4"))
	Grid(tableFrame, Row(1), Column(0), Sticky("news"))
	Grid(form, Row(2), Column(0), Sticky("w"), Pady("10 0"))
	Grid(note, Row(3), Column(0), Sticky("w"), Pady("4 0"))
	GridRowConfigure(right, 1, Weight(1))
	GridColumnConfigure(right, 0, Weight(1))

	saved := false
	buttons := body.TFrame()
	Grid(buttons, Row(1), Column(0), Columnspan(2), Sticky("ew"), Pady("10 0"))
	reset := func(i int) {
		now[i] = moves[i].Copy()
		list.Delete(i)
		list.Insert(i, label(i))
	}
	Pack(buttons.TButton(Txt("Reset move"), Command(func() {
		if current >= 0 {
			note.Configure(Txt(""))
			reset(current)
			redraw()
			fill()
		}
	})), Side("left"))
	Pack(buttons.TButton(Txt("Reset all"), Command(func() {
		note.Configure(Txt(""))
		for i := range now {
			reset(i)
		}
		if current >= 0 {
			redraw()
			fill()
		}
	})), Side("left"), Padx("6 0"))
	Pack(buttons.TButton(Txt("Cancel"), Command(func() { Destroy(win) })), Side("right"))
	Pack(buttons.TButton(Txt("OK"), Command(func() {
		if take() {
			saved = true
			Destroy(win)
		}
	})), Side("right"), Padx("0 6"))
	Bind(win, "<Escape>", Command(func() { Destroy(win) }))

	list.SelectionSet(0)
	show(0)
	win.WaitVisibility()
	win.Center()
	GrabSet(win)
	win.Wait()

	out := convert.Edits{}
	for name, e := range old {
		out[name] = e
	}
	for i, m := range moves {
		delete(out, m.Name)
		if !slices.Equal(m.Hits, now[i].Hits) {
			out[m.Name] = convert.Edit{Was: m.Hits, Now: now[i].Hits}
		}
	}
	return out, saved
}

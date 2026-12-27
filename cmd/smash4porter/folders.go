package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	. "modernc.org/tk9.0"

	"smash4-porter/internal/convert"
	"smash4-porter/internal/fighter"
)

func (a *app) openBrawl() {
	if a.busy {
		return
	}
	d := pickFolder("Pick the fighter folder of an extracted Brawl disc", a.set.Disc)
	if d == "" {
		return
	}
	all, one, err := convert.Fighters(d)
	if err != nil {
		a.showError(err)
		return
	}
	if _, whole := convert.Characters(all); !whole {
		a.showError(errors.New("Those characters are missing files, so it looks like a mod. Open the fighter folder of the Brawl disc here, and the mod with Open mod's fighter folder."))
		return
	}
	a.set.Disc = all
	a.changePlaces(one)
}

func (a *app) openMod() {
	if a.busy {
		return
	}
	d := pickFolder("Pick the fighter folder of the mod (pf/fighter)", a.set.Mod)
	if d == "" {
		return
	}
	all, one, err := convert.Fighters(d)
	if err != nil {
		a.showError(err)
		return
	}
	a.set.Mod = all
	a.changePlaces(one)
	if a.set.Disc == "" {
		a.showError(errors.New("Open the fighter folder of the Brawl disc too. Mods only have the files they change, and the rest comes from there."))
	}
}

func (a *app) closeMod() {
	if a.busy {
		return
	}
	a.set.Mod = ""
	a.changePlaces("")
}

// changePlaces lists the characters again and keeps the one that was open. one is a folder to
// open instead.
func (a *app) changePlaces(one string) {
	a.set.save()
	a.listPlaces()
	if one == "" && a.base != nil {
		one = filepath.Base(a.base.Dir)
	}
	i := slices.IndexFunc(a.places, func(s string) bool { return strings.EqualFold(filepath.Base(s), one) })
	if i < 0 {
		a.base, a.set.Base = nil, ""
		a.set.save()
		a.showPlace()
		a.enable()
		a.say("Pick the character to replace in the box at the bottom right.")
		return
	}
	a.useBase(a.places[i], false)
}

// listPlaces fills the box with the characters that can be replaced. The mod's come first.
func (a *app) listPlaces() {
	convert.Disc = a.set.Disc
	a.places = nil
	for _, dir := range []string{a.set.Mod, a.set.Disc} {
		if dir == "" {
			continue
		}
		names, _ := convert.Characters(dir)
		for _, n := range names {
			if !slices.ContainsFunc(a.places, func(s string) bool { return strings.EqualFold(filepath.Base(s), n) }) {
				a.places = append(a.places, filepath.Join(dir, n))
			}
		}
	}
	slices.SortFunc(a.places, func(x, y string) int { return strings.Compare(placeName(x), placeName(y)) })
	var names []string
	for _, p := range a.places {
		names = append(names, placeName(p))
	}
	a.onto.Configure(Values(names))
	a.file.EntryConfigure("Close mod", State(state(a.set.Mod != "")))
	a.showPlace()
	a.enable()
}

func placeName(dir string) string { return fighter.FullName(filepath.Base(dir)) }

func (a *app) showPlace() {
	s := ""
	if a.base != nil {
		s = placeName(a.base.Dir)
	}
	a.onto.Configure(Textvariable(s))
}

func (a *app) pickBase() {
	i := slices.IndexFunc(a.places, func(s string) bool { return placeName(s) == a.onto.Textvariable() })
	if i >= 0 && !a.busy {
		a.useBase(a.places[i], false)
	}
}

package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"smash4-porter/internal/convert"
	"smash4-porter/internal/fighter"
	"smash4-porter/internal/game"
)

const usage = `smash4porter <smash 4 dump> list
smash4porter <smash 4 dump> convert [-allkeys] <character> <brawl fighter folder> <output folder>`

func command(args []string) int {
	attachConsole()
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	g, err := game.Open(args[0])
	if err != nil {
		return fail(err)
	}
	defer g.Close()
	all := len(args) > 2 && args[2] == "-allkeys"
	if all {
		args = append(args[:2:2], args[3:]...)
	}
	switch {
	case args[1] == "list":
		var names []string
		for n := range fighter.List(g) {
			names = append(names, n)
		}
		sort.Strings(names)
		fmt.Println(strings.Join(names, "\n"))
	case args[1] == "convert" && len(args) == 5:
		b, err := convert.OpenBase(args[3])
		if err != nil {
			return fail(err)
		}
		f, err := fighter.Load(g, args[2], 0)
		if err != nil {
			return fail(err)
		}
		set := loadSettings()
		if p, ok := set.Parts[f.Name]; ok {
			f.Parts = p
		}
		last := ""
		j := &convert.Job{Game: g, F: f, Base: b, Out: args[4], AllKeys: all, Edits: set.Moves[f.Name], Swaps: set.Swaps[f.Name], Progress: func(s string, _ float64) {
			if s != last {
				last = s
				fmt.Println(s)
			}
		}}
		if err = j.Run(); err != nil {
			return fail(err)
		}
		fmt.Println(strings.Join(j.Notes, "\n"))
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	return 0
}

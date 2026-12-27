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

const usage = `smash4porter <dump> list
smash4porter <dump> convert [-allkeys] [-disc <fighter folder>] <character> <brawl character folder> <output folder>

-allkeys  doesn't trim the animations
-disc     the disc's fighter folder, for the files a mod leaves out`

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
	set := loadSettings()
	convert.Disc = set.Disc
	all := false
	for len(args) > 3 && strings.HasPrefix(args[2], "-") {
		switch args[2] {
		case "-allkeys":
			all = true
			args = append(args[:2:2], args[3:]...)
		case "-disc":
			convert.Disc = args[3]
			args = append(args[:2:2], args[4:]...)
		default:
			fmt.Fprintln(os.Stderr, usage)
			return 2
		}
	}
	switch {
	case args[1] == "list":
		var names []string
		for n := range fighter.List(g) {
			names = append(names, fmt.Sprintf("%-14s%s", n, fighter.FullName(n)))
		}
		sort.Strings(names)
		fmt.Println(strings.Join(names, "\n"))
	case args[1] == "convert" && len(args) == 5:
		b, err := convert.OpenBase(args[3])
		if err != nil {
			return fail(err)
		}
		who := ""
		for n := range fighter.List(g) {
			if strings.EqualFold(n, args[2]) || strings.EqualFold(fighter.FullName(n), args[2]) {
				who = n
			}
		}
		if who == "" {
			return fail(fmt.Errorf("The dump has no character called %s. Use list to see the names.", args[2]))
		}
		f, err := fighter.Load(g, who, 0)
		if err != nil {
			return fail(err)
		}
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
		if len(j.Todo) > 0 {
			fmt.Println("\nLeft to do by hand:")
			fmt.Println("- " + strings.Join(j.Todo, "\n- "))
		}
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	return 0
}

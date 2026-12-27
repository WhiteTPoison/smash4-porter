package convert

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"smash4-porter/internal/fighter"
)

// Disc is the folder with every character of the Brawl disc. OpenBase takes what a mod leaves
// out from there.
var Disc string

// Characters lists the folders in dir that have a character to replace. whole is false when
// none of them has all of its files, like in a mod.
func Characters(dir string) (names []string, whole bool) {
	list, _ := os.ReadDir(dir)
	for _, e := range list {
		n := strings.ToLower(e.Name())
		// the trainer never fights, and Wario-Man uses Wario's animations
		if !e.IsDir() || n == "poketrainer" || n == "warioman" || strings.HasPrefix(n, "zako") {
			continue
		}
		if m, _ := filepath.Glob(filepath.Join(dir, e.Name(), "Fit*.pac")); len(m) == 0 {
			continue
		}
		names = append(names, e.Name())
		if m, _ := filepath.Glob(filepath.Join(dir, e.Name(), "Fit*00.pac")); len(m) > 0 {
			if m, _ = filepath.Glob(filepath.Join(dir, e.Name(), "Fit*Motion*.pac")); len(m) > 0 {
				whole = true
			}
		}
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(fighter.FullName(a), fighter.FullName(b)) })
	return
}

// Fighters finds the folder with the characters in what was picked, which can be the disc, the
// SD card, or one character. That one is returned too.
func Fighters(dir string) (all, one string, err error) {
	if m, _ := filepath.Glob(filepath.Join(dir, "Fit*.pac")); len(m) > 0 {
		return filepath.Dir(dir), filepath.Base(dir), nil
	}
	for _, s := range []string{".", "fighter", "files/fighter", "DATA/files/fighter", "pf/fighter", "Project+/pf/fighter"} {
		d := filepath.Join(dir, filepath.FromSlash(s))
		if l, _ := Characters(d); len(l) > 0 {
			return d, "", nil
		}
	}
	return "", "", errors.New("There are no characters in that folder. Pick the fighter folder, the one that has mario, marth, and the others in it.")
}

// gather lists the files of a character, by name.
func gather(dir string) (map[string]string, error) {
	files := map[string]string{}
	add := func(d string) error {
		list, err := os.ReadDir(d)
		for _, e := range list {
			for n := range files {
				if strings.EqualFold(n, e.Name()) {
					delete(files, n)
				}
			}
			files[e.Name()] = filepath.Join(d, e.Name())
		}
		return err
	}
	if Disc != "" {
		if d := filepath.Join(Disc, filepath.Base(dir)); !strings.EqualFold(filepath.Clean(d), filepath.Clean(dir)) {
			add(d) // characters a mod adds aren't there
		}
	}
	return files, add(dir)
}

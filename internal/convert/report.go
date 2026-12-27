package convert

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"smash4-porter/internal/fighter"
)

func (j *Job) report(files string) error {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\r\n", a...) }
	list := func(title string, l []string) {
		p("")
		p("%s", title)
		for _, n := range l {
			p("- %s", n)
		}
	}
	who, on := fighter.FullName(j.F.Name), fighter.FullName(j.Base.Name)
	folder := strings.ToLower(filepath.Base(j.Base.Dir))
	j.left("Change the name, the announcer, and the results screen. Those still say %s.", on)
	if folder != "kirby" {
		j.left("Kirby still gets %s's hat and neutral special. Those are in Kirby's folder and module.", on)
	}

	p("%s from Smash 4, on Brawl's %s", who, on)
	p("")
	p("Copy the files in %s over the ones in pf\\fighter\\%s of your build. For Project+ that is Project+\\pf\\fighter\\%s on the SD card.", files, folder, folder)
	list("Left to do by hand:", j.Todo)
	list("About this conversion:", append(j.Notes,
		"The moves use hit and swing sounds that all characters share. "+on+"'s props, effects, and voice are gone.",
		"File names and a few value names inside "+j.Base.Moveset+" still say "+j.Base.Name+", because the game looks for them.",
		"\""+blends+"\" has the converted model as a .blend for each costume. Meshes that start out invisible are hidden in it."))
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

package convert

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/image/draw"

	"smash4-porter/internal/fighter"
	"smash4-porter/internal/sm4"
)

var artFile = regexp.MustCompile(`(?i)^((?:chr|stock)_\d+)_(\w+?)_(\d\d)\.nut$`)

// Brawl's menus have a picture of each of these sizes. The first kind that a character has is used.
var brawlArt = []struct {
	folder string
	size   image.Point
	kinds  []string
}{
	{"portraits 128x160", image.Pt(128, 160), []string{"chr_13", "chr_11"}},
	{"battle portraits 48x56", image.Pt(48, 56), []string{"chr_00"}},
	{"stock icons 32x32", image.Pt(32, 32), []string{"stock_90"}},
}

func (j *Job) pictures() {
	art := map[string]map[string]image.Image{}
	save := func(folder, name string, im image.Image) bool {
		dir := filepath.Join(j.Out, "pictures", folder)
		if os.MkdirAll(dir, 0o755) != nil {
			return false
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			return false
		}
		defer f.Close()
		return png.Encode(f, im) == nil
	}
	any := false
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
		for _, im := range t {
			any = save("Smash 4", strings.TrimSuffix(filepath.Base(p), ".nut"), im) || any
			kind := strings.ToLower(m[1])
			if art[kind] == nil {
				art[kind] = map[string]image.Image{}
			}
			art[kind][m[3]] = im
			break
		}
	}
	if !any {
		return
	}
	for _, b := range brawlArt {
		for _, k := range b.kinds {
			if art[k] == nil {
				continue
			}
			for n, im := range art[k] {
				save(b.folder, fighter.FullName(j.F.Name)+" "+n, fitArt(im, b.size))
			}
			break
		}
	}
	j.left("Put the portraits and stock icons in. The folders in \"pictures\" have them in Brawl's sizes, numbered by Smash 4 costume, and \"Smash 4\" has the originals.")
}

// fitArt cuts im to the shape of size, around the most of the character, and scales it.
func fitArt(im image.Image, size image.Point) image.Image {
	r := im.Bounds()
	w, h := r.Dx(), r.Dy()
	if w*size.Y > h*size.X {
		w = h * size.X / size.Y
	} else {
		h = w * size.Y / size.X
	}
	sum := make([]int, r.Dx()+1)
	for x := range r.Dx() {
		sum[x+1] = sum[x]
		for y := range r.Dy() {
			_, _, _, a := im.At(r.Min.X+x, r.Min.Y+y).RGBA()
			sum[x+1] += int(a >> 8)
		}
	}
	middle := (r.Dx() - w) / 2
	x := middle
	for d := 1; d <= middle; d++ {
		for _, q := range []int{middle - d, middle + d} {
			if q+w < len(sum) && sum[q+w]-sum[q] > sum[x+w]-sum[x] {
				x = q
			}
		}
	}
	cut := image.Rect(x, 0, x+w, h).Add(r.Min)
	out := image.NewNRGBA(image.Rectangle{Max: size})
	draw.CatmullRom.Scale(out, out.Bounds(), im, cut, draw.Src, nil)
	return out
}

package brawl

import (
	"bytes"
	"fmt"
	"image"
	"strings"

	"smash4-porter/internal/sm4"
)

const TypeEffects = 8

// Title is the name in the header of an archive.
func (p *Pac) Title() string { return text(p.head[:], 0x10) }

func (p *Pac) SetTitle(s string) {
	clear(p.head[0x10:])
	copy(p.head[0x10:0x3F], s)
}

func plainBone(name string, parent int) sm4.Bone {
	return sm4.Bone{Name: name, Parent: parent, S: [3]float64{1, 1, 1}, World: sm4.Identity}
}

// Blank empties a pac: models without meshes, animations that hold still, one clear
// texture and no effects. The entries stay, because the game asks for them by number.
func Blank(data []byte, rename func(string) string) ([]byte, error) {
	p, err := OpenPac(data)
	if err != nil {
		return nil, err
	}
	for _, e := range p.Entries {
		if e.Data, err = BlankEntry(e, rename); err != nil {
			return nil, err
		}
	}
	p.SetTitle(rename(p.Title()))
	return p.Bytes(), nil
}

func BlankEntry(e *Entry, rename func(string) string) ([]byte, error) {
	if len(e.Data) < 4 {
		return e.Data, nil
	}
	switch magic := string(e.Data[:4]); {
	case e.Type == TypeEffects && magic == "ARC\x00":
		return noEffects(rename(text(e.Data, 0x10))), nil
	case magic == "ARC\x00":
		return Blank(e.Data, rename)
	case magic == "bres":
		return blankRes(e.Data)
	case magic == "\x57\xE0\xE0\x57": // Havok
		return forget(e.Data), nil
	case bytes.Contains(e.Data, []byte("Wpn")): // collision of a vehicle
		return nil, nil
	}
	return e.Data, nil
}

// forget clears the paths of the Maya scenes that physics files were made from.
func forget(d []byte) []byte {
	d = append([]byte{}, d...)
	for i := 0; ; {
		k := bytes.Index(d[i:], []byte(".ma\x00"))
		if k < 0 {
			return d
		}
		i += k + 3
		for a := i - 1; a >= 0 && d[a] >= ' ' && d[a] < 0x7F; a-- {
			d[a] = 0
		}
	}
}

// noEffects is what characters without effects have.
func noEffects(title string) []byte {
	b := make([]byte, 0x20)
	copy(b, "EFLS")
	b[5], b[16], b[17] = 1, 0xFF, 0xFF
	p := &Pac{Entries: []*Entry{{Type: TypeMisc, Data: b}}}
	copy(p.head[:], "ARC\x00\x01\x01")
	p.SetTitle(title)
	return p.Bytes()
}

func blankRes(b []byte) ([]byte, error) {
	list, err := ReadRes(b)
	if err != nil {
		return nil, err
	}
	models, err := readModels(b)
	if err != nil {
		return nil, err
	}
	var out []*Res
	count := map[string]int{}
	name := func(folder string) string {
		count[folder]++
		if n := count[folder]; n > 1 {
			return fmt.Sprintf("Blank%d", n)
		}
		return "Blank"
	}
	for _, r := range list {
		switch r.Folder {
		case Models:
			var bones []sm4.Bone
			for i, q := range models[count[Models]] {
				n := "TopN"
				if i > 0 {
					n = fmt.Sprintf("Bone%d", i)
				}
				bones = append(bones, plainBone(n, q.Parent))
			}
			m, err := Model(name(Models), bones, nil, nil)
			if err != nil {
				return nil, err
			}
			out = append(out, m)
		case AnimsF:
			still := Channels{Bone: "TopN", Rest: [9]float64{1, 1, 1}}
			out = append(out, Motion(name(AnimsF), max(1, r.Frames()), r.Loops(), []Channels{still}))
		}
	}
	for _, r := range list {
		if r.Folder == TexturesF && count[TexturesF] == 0 {
			t, _ := Texture(name(TexturesF), image.NewNRGBA(image.Rect(0, 0, 8, 8)), true)
			out = append(out, t)
		}
		if r.Folder == AnimClr && count[AnimClr] == 0 {
			x := animation("CLR0", 3, 0x24, name(AnimClr), max(1, r.length()), 0, r.Loops())
			x.index(nil)
			x.at(4, len(x.b))
			out = append(out, &Res{Folder: AnimClr, Name: "Blank", buffer: *x})
		}
	}
	if len(out) == 0 {
		out = append(out, Motion("Blank", 1, false, []Channels{{Bone: "TopN", Rest: [9]float64{1, 1, 1}}}))
	}
	return WriteRes(out), nil
}

func (r *Res) length() int {
	if len(r.b) < 0x20 {
		return 0
	}
	return int(be.Uint16(r.b[0x1C:]))
}

// Tint copies the first color track of a color animation to other materials.
func Tint(r *Res, materials []string) (out *Res) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	b := r.b
	g := int(be.Uint32(b[0x10:]))
	e := g + int(be.Uint32(b[g+8+16+12:]))
	flags := be.Uint32(b[e+4:])
	low := 0
	for low < 32 && flags>>low&3 == 0 {
		low += 2
	}
	if low >= 32 || flags>>low&3 != 1 { // only a track, not a fixed color
		return nil
	}
	frames := r.length()
	from := e + 12 + int(be.Uint32(b[e+12:]))
	colors := b[from : from+4*(frames+1)]
	x := animation("CLR0", 3, 0x24, r.Name, frames, len(materials), r.Loops())
	start, slots := x.index(materials)
	var at []int
	for i, n := range materials {
		o := len(x.b)
		x.at(slots[i], o-start)
		x.name(o, n)
		x.u32(int(flags&(3<<low)), int(be.Uint32(b[e+8:])))
		at = append(at, len(x.b))
		x.u32(0)
	}
	for _, o := range at {
		x.at(o, len(x.b)-o)
	}
	x.b = append(x.b, colors...)
	x.at(4, len(x.b))
	return &Res{Folder: AnimClr, Name: r.Name, buffer: *x}
}

// Renamer turns the names of one character into those of another.
func Renamer(from, to string) func(string) string {
	return func(s string) string {
		if from == "" {
			return s
		}
		i := strings.Index(strings.ToLower(s), strings.ToLower(from))
		if i < 0 {
			return s
		}
		n := to
		if s[i:i+1] == strings.ToLower(s[i:i+1]) {
			n = strings.ToLower(to)
		}
		return s[:i] + n + s[i+len(from):]
	}
}

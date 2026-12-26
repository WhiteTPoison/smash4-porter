package game

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Entry struct {
	Path             string
	off, csize, size uint32
}

type Game struct {
	src   source
	ls    map[uint32]lsEntry
	files map[string]Entry
	names []string
}

type lsEntry struct {
	off, size uint32
	dt        uint16
}

var le = binary.LittleEndian

// CRC32 with the first four bytes inverted
func crcPath(p string) uint32 {
	b := []byte(p)
	for i := 0; i < 4 && i < len(b); i++ {
		b[i] = ^b[i]
	}
	return crc32.ChecksumIEEE(b)
}

// Open takes a .wua or an extracted content folder.
func Open(path string) (*Game, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	g := &Game{ls: map[uint32]lsEntry{}, files: map[string]Entry{}}
	if st.IsDir() {
		dir := ""
		for _, p := range []string{path, filepath.Join(path, "content"), filepath.Join(path, "vol", "content")} {
			if _, err := os.Stat(filepath.Join(p, "ls")); err == nil {
				dir = p
				break
			}
		}
		if dir == "" {
			return nil, errors.New("that folder has no \"ls\" file; pick the game's content folder")
		}
		g.src = folder(dir)
	} else if g.src, err = openWua(path); err != nil {
		return nil, err
	}
	if err = g.index(); err != nil {
		g.src.Close()
		return nil, err
	}
	return g, nil
}

func (g *Game) Close() error { return g.src.Close() }

func (g *Game) index() error {
	n, ok := g.src.size("ls")
	if !ok {
		return errors.New("this isn't Super Smash Bros. for Wii U (no \"ls\" file)")
	}
	d, err := g.src.read("ls", 0, n)
	if err != nil {
		return err
	}
	for i := 0; i < int(le.Uint32(d[4:])); i++ {
		e := d[8+16*i:]
		g.ls[le.Uint32(e)] = lsEntry{le.Uint32(e[4:]), le.Uint32(e[8:]), le.Uint16(e[12:])}
	}
	found := false
	for _, r := range []string{"resource(us_en)", "resource(eu_en)", "resource(us_fr)", "resource(us_sp)", "resource(jp_jp)", "resource"} {
		if _, ok := g.ls[crcPath(r)]; !ok {
			continue
		}
		raw, err := g.buffer(r, 0, -1)
		if err != nil {
			return err
		}
		if err = g.tree(raw); err != nil {
			return fmt.Errorf("%s: %w", r, err)
		}
		found = true
		break
	}
	if !found {
		return errors.New("the dump has no resource file; is the update installed?")
	}
	for p := range g.files {
		g.names = append(g.names, p)
	}
	sort.Strings(g.names)
	return nil
}

func (g *Game) buffer(path string, off, size int64) ([]byte, error) {
	e, ok := g.ls[crcPath(path)]
	if !ok {
		return nil, fmt.Errorf("%s isn't in ls", path)
	}
	if size < 0 {
		size = int64(e.size)
	}
	return g.src.read(fmt.Sprintf("dt%02d", e.dt), int64(e.off)+off, size)
}

func inflate(b []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (g *Game) tree(raw []byte) error {
	at, clen, so := le.Uint32(raw[4:]), le.Uint32(raw[24:]), int(le.Uint32(raw[16:]))
	t, err := inflate(raw[at : at+clen])
	if err != nil {
		return err
	}
	for !bytes.Equal(t[so:so+4], []byte{0xBB, 0xBB, 0xBB, 0xBB}) {
		so += 4
	}
	end := so
	for t[so] == 0xBB {
		so++
	}
	st := so + 4
	ext := st + int(le.Uint32(t[so:]))*0x2000
	str := func(o int) string {
		b := t[st+o:]
		return string(b[:bytes.IndexByte(b, 0)])
	}
	exts := make([]string, le.Uint32(t[ext:]))
	for i := range exts {
		exts[i] = str(int(le.Uint32(t[ext+4+4*i:])))
	}
	var stack []string
	for o := 0; o+24 <= end; o += 24 {
		e := t[o:]
		name, flags := le.Uint32(e[4:]), le.Uint32(e[20:])
		k := int(name & 0xFFFFF)
		var s string
		if name&0x800000 != 0 {
			ref := int(le.Uint16(t[st+k:]))
			from := st + k - ((ref&0xC0)<<2 | ref>>8)
			s = string(t[from:from+(ref&0x1F)+4]) + str(k+2)
		} else {
			s = str(k)
		}
		s += exts[name>>24]
		depth := int(flags & 0xFF)
		if depth < len(stack) {
			stack = stack[:depth]
		}
		stack = append(stack, s)
		p := strings.Join(stack, "")
		g.files[p] = Entry{p, le.Uint32(e), le.Uint32(e[8:]), le.Uint32(e[12:])}
	}
	return nil
}

func (g *Game) Has(path string) bool { e, ok := g.files[path]; return ok && e.size > 0 }

func (g *Game) List(prefix string) []string {
	i := sort.SearchStrings(g.names, prefix)
	j := i
	for j < len(g.names) && strings.HasPrefix(g.names[j], prefix) {
		j++
	}
	return g.names[i:j]
}

func (g *Game) Read(path string) ([]byte, error) {
	e, ok := g.files[path]
	if !ok || e.size == 0 {
		return nil, fmt.Errorf("the game has no %s", path)
	}
	parts := strings.Split(path, "/")
	for i := len(parts); i > 0; i-- {
		p := strings.Join(parts[:i], "/")
		for _, q := range []string{"data(us_en)/" + p, "data/" + p, "data(us_en)/" + p + "/packed", "data/" + p + "/packed"} {
			if _, ok := g.ls[crcPath(q)]; !ok {
				continue
			}
			off := int64(0)
			if strings.HasSuffix(q, "/packed") {
				off = int64(e.off)
			}
			raw, err := g.buffer(q, off, int64(e.csize))
			if err != nil {
				return nil, err
			}
			if e.csize != e.size {
				k := max(0, bytes.Index(raw, []byte{0x78, 0x9C}))
				if raw, err = inflate(raw[k:]); err != nil {
					return nil, fmt.Errorf("%s: %w", path, err)
				}
			}
			if len(raw) != int(e.size) {
				return nil, fmt.Errorf("%s: got %d of %d bytes", path, len(raw), e.size)
			}
			return raw, nil
		}
	}
	return nil, fmt.Errorf("%s is listed but its data isn't in the dump", path)
}

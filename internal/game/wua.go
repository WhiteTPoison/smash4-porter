// Package game reads a Cemu .wua or an extracted content folder.
package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
)

const block = 0x10000

type span struct{ at, size int64 }

type source interface {
	read(name string, off, size int64) ([]byte, error)
	size(name string) (int64, bool)
	Close() error
}

type wua struct {
	f       *os.File
	dec     *zstd.Decoder
	data    int64
	records []byte
	files   map[string]span

	mu    sync.Mutex
	cache map[int64][]byte
	order []int64
}

func openWua(path string) (*wua, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	w := &wua{f: f, files: map[string]span{}, cache: map[int64][]byte{}}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	foot := make([]byte, 144)
	if _, err = f.ReadAt(foot, st.Size()-144); err != nil {
		f.Close()
		return nil, errors.New("not a .wua file (too short)")
	}
	be := binary.BigEndian
	if be.Uint32(foot[140:]) != 0x169F52D6 {
		f.Close()
		return nil, errors.New("not a .wua file, or it is still downloading")
	}
	if int64(be.Uint64(foot[128:])) != st.Size() {
		f.Close()
		return nil, errors.New("the .wua is incomplete")
	}
	sec := func(i int) ([]byte, error) {
		b := make([]byte, be.Uint64(foot[16*i+8:]))
		_, err := f.ReadAt(b, int64(be.Uint64(foot[16*i:])))
		return b, err
	}
	w.data = int64(be.Uint64(foot))
	var names, tree []byte
	for _, p := range []struct {
		i int
		b *[]byte
	}{{1, &w.records}, {2, &names}, {3, &tree}} {
		if *p.b, err = sec(p.i); err != nil {
			f.Close()
			return nil, err
		}
	}
	name := func(off uint32) string {
		n := int(names[off])
		off++
		if n&0x80 != 0 {
			n = n&0x7F | int(names[off])<<7
			off++
		}
		return string(names[off : int(off)+n])
	}
	var walk func(i int, path string)
	walk = func(i int, path string) {
		e := tree[16*i:]
		head, a, b, c := be.Uint32(e), be.Uint32(e[4:]), be.Uint32(e[8:]), be.Uint32(e[12:])
		if head>>31 != 0 {
			w.files[path] = span{int64(a) | int64(c&0xFFFF)<<32, int64(b) | int64(c>>16)<<32}
			return
		}
		for k := int(a); k < int(a+b); k++ {
			n := name(be.Uint32(tree[16*k:]) & 0x7FFFFFFF)
			if path != "" {
				n = path + "/" + n
			}
			walk(k, n)
		}
	}
	walk(0, "")
	w.dec, err = zstd.NewReader(nil)
	return w, err
}

func (w *wua) Close() error { return w.f.Close() }

func (w *wua) block(n int64) ([]byte, error) {
	w.mu.Lock()
	b, ok := w.cache[n]
	w.mu.Unlock()
	if ok {
		return b, nil
	}
	rec := n / 16 * 40
	if rec+40 > int64(len(w.records)) {
		return nil, io.ErrUnexpectedEOF
	}
	be := binary.BigEndian
	at := w.data + int64(be.Uint64(w.records[rec:]))
	k := n % 16
	for i := int64(0); i < k; i++ {
		at += int64(be.Uint16(w.records[rec+8+2*i:])) + 1
	}
	raw := make([]byte, int(be.Uint16(w.records[rec+8+2*k:]))+1)
	if _, err := w.f.ReadAt(raw, at); err != nil {
		return nil, err
	}
	if len(raw) != block {
		var err error
		if raw, err = w.dec.DecodeAll(raw, make([]byte, 0, block)); err != nil {
			return nil, err
		}
	}
	w.mu.Lock()
	if len(w.order) >= 256 {
		delete(w.cache, w.order[0])
		w.order = w.order[1:]
	}
	w.cache[n] = raw
	w.order = append(w.order, n)
	w.mu.Unlock()
	return raw, nil
}

func (w *wua) find(name string) (span, bool) {
	// update files override the base game
	best, ok, top := span{}, false, ""
	for p, s := range w.files {
		if i := strings.Index(p, "/content/"); i > 0 && p[i+9:] == name && p[:i] > top {
			best, ok, top = s, true, p[:i]
		}
	}
	return best, ok
}

func (w *wua) size(name string) (int64, bool) {
	s, ok := w.find(name)
	return s.size, ok
}

func (w *wua) read(name string, off, size int64) ([]byte, error) {
	s, ok := w.find(name)
	if !ok {
		return nil, fmt.Errorf("%s isn't in the .wua", name)
	}
	if off+size > s.size {
		return nil, io.ErrUnexpectedEOF
	}
	out := make([]byte, 0, size)
	for pos := s.at + off; int64(len(out)) < size; {
		b, err := w.block(pos / block)
		if err != nil {
			return nil, err
		}
		b = b[pos%block:]
		if n := size - int64(len(out)); int64(len(b)) > n {
			b = b[:n]
		}
		if len(b) == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		out = append(out, b...)
		pos += int64(len(b))
	}
	return out, nil
}

type folder string

func (d folder) Close() error { return nil }
func (d folder) size(name string) (int64, bool) {
	st, err := os.Stat(filepath.Join(string(d), name))
	if err != nil {
		return 0, false
	}
	return st.Size(), true
}
func (d folder) read(name string, off, size int64) ([]byte, error) {
	f, err := os.Open(filepath.Join(string(d), name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, size)
	_, err = f.ReadAt(b, off)
	return b, err
}

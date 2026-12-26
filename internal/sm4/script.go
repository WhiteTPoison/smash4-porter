package sm4

import (
	"errors"
	"hash/crc32"
	"math"
	"sort"
	"strings"
)

type Scripts map[uint32][]uint32

func ReadScripts(d []byte) (Scripts, error) {
	if len(d) < 16 || string(d[:4]) != "ACMD" {
		return nil, errors.New("not a script file")
	}
	n := int(be.Uint32(d[8:]))
	if len(d) < 16+8*n {
		return nil, errors.New("script file cut short")
	}
	var ends []int
	for i := 0; i < n; i++ {
		ends = append(ends, int(be.Uint32(d[20+8*i:])))
	}
	sort.Ints(ends)
	ends = append(ends, len(d))
	out := Scripts{}
	for i := 0; i < n; i++ {
		o := int(be.Uint32(d[20+8*i:]))
		e := ends[sort.SearchInts(ends, o+1)]
		if e > len(d) {
			return nil, errors.New("script file cut short")
		}
		var w []uint32
		for ; o+4 <= e; o += 4 {
			w = append(w, be.Uint32(d[o:]))
		}
		out[be.Uint32(d[16+8*i:])] = w
	}
	return out, nil
}

func (s Scripts) Of(anim string) []uint32 {
	return s[crc32.ChecksumIEEE([]byte(strings.ToLower(anim)))]
}

const (
	Async  = 0x42ACFE7D
	Sync   = 0x4B7B6E51
	bodyOn = 0x96114CFC
)

// Hitboxes maps the hitbox commands to their argument counts.
var Hitboxes = map[uint32]int{0xB738EABD: 24, 0x2988D50F: 27, 0x14FCC7E4: 40, 0x7075DC5A: 43}

func F(w uint32) float64 { return float64(math.Float32frombits(w)) }

type Choice struct{ Frame, Group, Value int }

func Choices(w []uint32) (out []Choice) {
	frame := 0
	for i := 0; i < len(w); i++ {
		switch {
		case (w[i] == Async || w[i] == Sync) && i+1 < len(w):
			f := int(F(w[i+1]))
			if w[i] == Sync {
				f += frame
			}
			frame = f
			i++
		case w[i] == bodyOn && i+2 < len(w):
			out = append(out, Choice{frame, int(w[i+1]), int(int32(w[i+2]))})
			i += 2
		}
	}
	return
}

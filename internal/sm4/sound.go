package sm4

import (
	"errors"
	"fmt"
)

type Sound struct {
	Name string
	Rate int
	PCM  []int16
}

func Sounds(d []byte) (out []Sound, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("sound bank doesn't add up: %v", r)
		}
	}()
	if len(d) < 24 || string(d[:4]) != "NUS3" {
		return nil, errors.New("not a sound bank")
	}
	n := int(le.Uint32(d[20:]))
	p, at := 24+8*n, map[string]int{}
	for i := 0; i < n; i++ {
		at[string(d[24+8*i:28+8*i])] = p + 8
		p += 8 + int(le.Uint32(d[28+8*i:]))
	}
	t, k := at["TONE"], at["PACK"]
	if t == 0 || k == 0 {
		return nil, errors.New("sound bank is empty")
	}
	for i := 0; i < int(le.Uint32(d[t:])); i++ {
		o, s := int(le.Uint32(d[t+4+8*i:])), int(le.Uint32(d[t+8+8*i:]))
		if s <= 12 {
			continue
		}
		b := d[t+o : t+o+s]
		q := (13 + int(b[12]) + 3) / 4 * 4
		if le.Uint32(b[q:]) != 0 {
			continue
		}
		off, size := int(le.Uint32(b[q+8:])), int(le.Uint32(b[q+12:]))
		pcm, rate, err := idsp(d[k+off : k+off+size])
		if err != nil {
			continue
		}
		out = append(out, Sound{cstr(b[13 : 12+b[12]]), rate, pcm})
	}
	return out, nil
}

func idsp(b []byte) ([]int16, int, error) {
	if len(b) < 0x40 || string(b[:4]) != "IDSP" {
		return nil, 0, errors.New("not a sound")
	}
	ch, rate, count := int(be.Uint32(b[8:])), int(be.Uint32(b[12:])), int(be.Uint32(b[16:]))
	lace, head, each := int(be.Uint32(b[0x1C:])), int(be.Uint32(b[0x20:])), int(be.Uint32(b[0x24:]))
	start, size := int(be.Uint32(b[0x28:])), int(be.Uint32(b[0x2C:]))
	if ch < 1 || ch > 2 {
		return nil, 0, errors.New("too many channels")
	}
	sum := make([]int, count)
	for c := 0; c < ch; c++ {
		var data []byte
		body := b[start:]
		switch {
		case ch == 1:
			data = body
		case lace == 0:
			data = body[c*size : (c+1)*size]
		default:
			for o := c * lace; o < len(body); o += ch * lace {
				data = append(data, body[o:min(len(body), o+lace)]...)
			}
		}
		var co [16]int
		for i := range co {
			co[i] = int(int16(be.Uint16(b[head+c*each+0x1C+2*i:])))
		}
		h1, h2, at := 0, 0, 0
		for o := 0; o+8 <= len(data) && at < count; o += 8 {
			ps := int(data[o])
			c1, c2, scale := co[ps>>4%8*2], co[ps>>4%8*2+1], 1<<(ps&15)
			for i := 0; i < 14 && at < count; i++ {
				n := int(data[o+1+i/2])
				if i&1 == 0 {
					n >>= 4
				}
				if n &= 15; n > 7 {
					n -= 16
				}
				v := ((n*scale)<<11 + 1024 + c1*h1 + c2*h2) >> 11
				v = max(-32768, min(32767, v))
				h2, h1 = h1, v
				sum[at] += v
				at++
			}
		}
	}
	out := make([]int16, count)
	for i, v := range sum {
		out[i] = int16(v / ch)
	}
	return out, rate, nil
}

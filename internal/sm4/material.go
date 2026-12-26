package sm4

import (
	"errors"
	"fmt"
)

func Pack(d []byte) (map[string][]byte, error) {
	if len(d) < 16 || (string(d[:4]) != "KCAP" && string(d[:4]) != "PACK") {
		return nil, errors.New("not a motion pack")
	}
	n := int(be.Uint32(d[8:]))
	if len(d) < 16+12*n {
		return nil, errors.New("motion pack cut short")
	}
	out := map[string][]byte{}
	for i := 0; i < n; i++ {
		a, o, z := int(be.Uint32(d[16+4*i:])), int(be.Uint32(d[16+4*(n+i):])), int(be.Uint32(d[16+4*(2*n+i):]))
		if a >= len(d) || o+z > len(d) {
			return nil, errors.New("motion pack cut short")
		}
		out[cstr(d[a:])] = d[o : o+z]
	}
	return out, nil
}

type Switch struct {
	Object string
	Keys   []SwitchKey
}
type SwitchKey struct {
	Frame int
	On    bool
}

func (s *Switch) At(frame int) bool {
	on := len(s.Keys) == 0 || s.Keys[0].On
	for _, k := range s.Keys {
		if k.Frame <= frame {
			on = k.On
		}
	}
	return on
}

func Switches(d []byte) (out []Switch, frames int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("material animation doesn't add up: %v", r)
		}
	}()
	if len(d) < 40 || string(d[:4]) != "MTA4" {
		return nil, 0, errors.New("not a material animation")
	}
	frames = int(be.Uint32(d[8:]))
	n, at := int(be.Uint32(d[32:])), int(be.Uint32(d[36:]))
	for i := 0; i < n; i++ {
		e := d[be.Uint32(d[at+4*i:]):]
		s := Switch{Object: cstr(d[be.Uint32(e):])}
		t := d[be.Uint32(e[8:]):]
		k := d[be.Uint32(t[8:]):]
		for j := 0; j < int(be.Uint16(t[6:])); j++ {
			s.Keys = append(s.Keys, SwitchKey{int(be.Uint16(k[4*j:])), k[4*j+2] != 0})
		}
		out = append(out, s)
	}
	return
}

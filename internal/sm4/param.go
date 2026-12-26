package sm4

import "errors"

// Params reads a parameter file: typed values, split into groups of equal rows by type 0x20.
func Params(d []byte) (groups [][][]float64, err error) {
	if len(d) < 13 {
		return nil, errors.New("not a parameter file")
	}
	var list [][]float64
	var rows []int
	for p := 8; p < len(d); {
		t := d[p]
		p++
		size := map[byte]int{1: 1, 2: 1, 3: 2, 4: 2, 5: 4, 6: 4, 7: 4, 8: 4, 0x20: 4}[t]
		if size == 0 || p+size > len(d) {
			return nil, errors.New("parameter file doesn't add up")
		}
		b := d[p:]
		p += size
		v := 0.0
		switch t {
		case 0x20:
			list, rows = append(list, nil), append(rows, int(be.Uint32(b)))
			continue
		case 1, 2:
			v = float64(b[0])
		case 3, 4:
			v = float64(int16(be.Uint16(b)))
		case 5, 6:
			v = float64(int32(be.Uint32(b)))
		case 7:
			v = f32(b)
		case 8:
			p += int(be.Uint32(b))
		}
		if len(list) == 0 {
			list, rows = append(list, nil), append(rows, 1)
		}
		list[len(list)-1] = append(list[len(list)-1], v)
	}
	for i, l := range list {
		n := max(1, rows[i])
		var g [][]float64
		for w := len(l) / n; w > 0 && len(l) >= w; l = l[w:] {
			g = append(g, l[:w])
		}
		groups = append(groups, g)
	}
	return groups, nil
}

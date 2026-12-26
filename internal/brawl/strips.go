package brawl

import "sort"

// 10 position matrices per draw
func (r *ready) batches(textured bool) {
	seen := map[int]bool{}
	left := make([]int, len(r.corners))
	for i := range left {
		left[i] = i
	}
	x := &buffer{}
	for len(left) > 0 {
		have := map[int]int{}
		var lot []int
		for {
			var rest []int
			best, cost := -1, 11
			for _, t := range left {
				more := map[int]bool{}
				for _, c := range r.corners[t] {
					if _, ok := have[c.node]; !ok {
						more[c.node] = true
					}
				}
				if len(more) == 0 {
					lot = append(lot, t)
					continue
				}
				if len(have)+len(more) <= 10 && len(more) < cost {
					best, cost = t, len(more)
				}
				rest = append(rest, t)
			}
			left = rest
			if best < 0 {
				break
			}
			for _, c := range r.corners[best] {
				if _, ok := have[c.node]; !ok {
					have[c.node] = len(have)
				}
			}
		}
		order := make([]int, len(have))
		for n, s := range have {
			order[s] = n
			seen[n] = true
		}
		load := func(op uint8, base, size int) {
			for s, n := range order {
				x.u8(op)
				x.u16(n, (size-1)<<12|(base+size*s))
			}
		}
		load(0x20, 0, 12)
		load(0x28, 0x400, 9)
		put := func(c corner) {
			x.u8(uint8(3 * have[c.node]))
			x.u16(c.pos, c.nrm)
			if textured {
				x.u16(c.uv)
			}
			r.points++
		}
		var singles [][]corner
		for _, s := range r.strips(lot) {
			if len(s) == 3 {
				singles = append(singles, s)
				continue
			}
			x.u8(0x98)
			x.u16(len(s))
			for _, c := range s {
				put(c)
			}
		}
		if len(singles) > 0 {
			x.u8(0x90)
			x.u16(3 * len(singles))
			for _, s := range singles {
				for _, c := range s {
					put(c)
				}
			}
		}
	}
	x.pad(0x20)
	r.draw = x.b
	for n := range seen {
		r.nodes = append(r.nodes, n)
	}
	sort.Ints(r.nodes)
}

func (r *ready) strips(lot []int) (out [][]corner) {
	type edge struct{ a, b corner }
	by := map[edge][]int{}
	for _, t := range lot {
		c := r.corners[t]
		for k := range c {
			e := edge{c[k], c[(k+1)%3]}
			by[e] = append(by[e], t)
		}
	}
	used := map[int]bool{}
	third := func(t int, a, b corner) (corner, bool) {
		c := r.corners[t]
		for k := range c {
			if c[k] == a && c[(k+1)%3] == b {
				return c[(k+2)%3], true
			}
		}
		return corner{}, false
	}
	next := func(taken map[int]bool, a, b corner) (int, corner) {
		for _, t := range by[edge{a, b}] {
			if !used[t] && !taken[t] {
				if c, ok := third(t, a, b); ok {
					return t, c
				}
			}
		}
		return -1, corner{}
	}
	for _, t := range lot {
		if used[t] {
			continue
		}
		var best []corner
		var excluded map[int]bool
		for k := 0; k < 3; k++ {
			c := r.corners[t]
			s := []corner{c[k], c[(k+1)%3], c[(k+2)%3]}
			taken := map[int]bool{t: true}
			for len(s) < 0xFFF0 {
				a, b := s[len(s)-2], s[len(s)-1]
				if len(s)%2 == 1 {
					a, b = b, a
				}
				n, v := next(taken, a, b)
				if n < 0 {
					break
				}
				taken[n] = true
				s = append(s, v)
			}
			if len(s) > len(best) {
				best, excluded = s, taken
			}
		}
		for n := range excluded {
			used[n] = true
		}
		out = append(out, best)
	}
	return
}

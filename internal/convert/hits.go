package convert

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"smash4-porter/internal/brawl"
	"smash4-porter/internal/fighter"
)

// Hit is a hitbox or a throw. Start and End are the first and last frame it is out.
type Hit struct {
	Start  int     `json:"start"`
	End    int     `json:"end"`
	Damage int     `json:"damage"`
	Angle  int     `json:"angle"`
	Base   int     `json:"base"`
	Growth int     `json:"growth"`
	Set    int     `json:"set"`
	Size   float64 `json:"size"`
	Effect int     `json:"effect"`
	Throw  bool    `json:"throw,omitempty"`
}

// Move is what a subaction hits with.
type Move struct {
	Name   string
	Sub    int
	Frames int
	Timed  bool // the frames can be changed
	Hits   []Hit

	event []int        // for each hit, the event it is from
	close []int        // the event that ends it, or -1
	next  []int        // the hit that takes its place, or -1
	idle  map[int]bool // events that do nothing
}

// Edit is a change to a move. It only applies while the converter still gives Was.
type Edit struct {
	Was []Hit `json:"was"`
	Now []Hit `json:"now"`
}

type Edits map[string]Edit

const (
	hitbox  = 0x06000D00
	throw   = 0x060E1100
	hitsEnd = 0x06040000
	setLoop = 0x00040100
	atFrame = 0x00020100
)

func readMove(name string, ev []Event, frames int) (m Move) {
	m = Move{Name: name, Timed: true, idle: map[int]bool{}}
	frame := 0
	var open []int
	for i, e := range ev {
		switch e.ID {
		case atFrame:
			frame = int(scalar(e.Args[0]))
		case hitbox:
			id := e.Args[0].Value & 0xFFFF
			for n, k := range open {
				if ev[m.event[k]].Args[0].Value&0xFFFF != id {
					continue
				}
				if m.Hits[k].Start == frame+1 {
					m.idle[m.event[k]] = true
					m.drop(k)
					for q := range open {
						if open[q] > k {
							open[q]--
						}
					}
				} else {
					m.Hits[k].End, m.next[k] = frame, len(m.Hits)
				}
				open = slices.Delete(open, n, n+1)
				break
			}
			open = append(open, len(m.Hits))
			k := e.Args[3].Value
			m.add(i, Hit{Start: frame + 1, Damage: int(e.Args[1].Value), Angle: int(e.Args[2].Value), Base: int(e.Args[4].Value),
				Growth: int(k & 0xFFFF), Set: int(k >> 16), Size: math.Round(scalar(e.Args[5])*1000) / 1000, Effect: int(e.Args[12].Value & 0x1F)})
		case throw:
			m.Timed = false
			if e.Args[0].Value == 0 {
				m.add(i, Hit{Start: frame + 1, End: frame + 1, Damage: int(e.Args[2].Value), Angle: int(e.Args[3].Value),
					Growth: int(e.Args[4].Value), Set: int(e.Args[5].Value), Base: int(e.Args[6].Value), Effect: int(e.Args[7].Value), Throw: true})
			}
		case hitsEnd:
			m.idle[i] = len(open) == 0
			for _, k := range open {
				m.Hits[k].End, m.close[k] = max(frame, m.Hits[k].Start), i
			}
			open = nil
		default:
			if e.ID>>24 == 0 {
				m.Timed = false
			}
		}
	}
	m.Frames = frames
	for _, h := range m.Hits {
		m.Frames = max(m.Frames, h.Start, h.End)
	}
	for _, k := range open {
		m.Hits[k].End = m.Frames
	}
	return
}

func (m *Move) add(event int, h Hit) {
	m.Hits = append(m.Hits, h)
	m.close = append(m.close, -1)
	m.next = append(m.next, -1)
	m.event = append(m.event, event)
}

// drop takes out a hit that the next one added replaces.
func (m *Move) drop(k int) {
	m.Hits = slices.Delete(m.Hits, k, k+1)
	m.close = slices.Delete(m.close, k, k+1)
	m.next = slices.Delete(m.next, k, k+1)
	for i, n := range m.next {
		if n == k {
			m.next[i] = len(m.Hits)
		} else if n > k {
			m.next[i]--
		}
	}
	m.event = slices.Delete(m.event, k, k+1)
}

// Ends reports whether the last frame of a hitbox can be set. It can't when another
// hitbox takes its place, or when it stays out until the move is over.
func (m *Move) Ends(i int) bool { return m.Timed && m.close[i] >= 0 }

// SetStart moves a hitbox and the ones that come out with it. Moving it past its last
// frame moves that too.
func (m *Move) SetStart(i, frame int) error {
	old, end := m.Hits[i].Start, m.Hits[i].End
	if frame == old {
		return nil
	}
	if !m.Timed {
		return errors.New("The frames of this move can't be changed here.")
	}
	low, high := 1, m.Frames
	for k, h := range m.Hits {
		switch {
		case h.Start == old:
		case h.Start > old:
			high = min(high, h.Start-1)
		case m.close[k] >= 0 && h.End < old:
			low = max(low, h.End+1)
		default:
			low = max(low, h.Start+1)
		}
	}
	if m.Ends(i) {
		_, last := m.endLimits(i)
		high = min(high, max(end, last-(end-old)))
	}
	for k, h := range m.Hits {
		if h.Start == old && m.close[k] >= 0 && (!m.Ends(i) || m.close[k] != m.close[i]) {
			high = min(high, h.End)
		}
	}
	if frame < low || frame > high {
		return fmt.Errorf("The first frame has to be from %d to %d.", low, high)
	}
	if m.Ends(i) && frame > end {
		if err := m.SetEnd(i, frame+end-old); err != nil {
			return err
		}
	}
	for k := range m.Hits {
		if m.Hits[k].Start == old {
			m.Hits[k].Start = frame
		}
	}
	for k, n := range m.next {
		if n >= 0 {
			m.Hits[k].End = m.Hits[n].Start - 1
		}
	}
	return nil
}

func (m *Move) endLimits(i int) (low, high int) {
	low, high = 1, m.Frames
	for k, h := range m.Hits {
		if m.close[k] == m.close[i] {
			low = max(low, h.Start)
		} else if h.Start > m.Hits[i].End {
			high = min(high, h.Start-1)
		}
	}
	return
}

// SetEnd changes the last frame of a hitbox and the ones that end with it.
func (m *Move) SetEnd(i, frame int) error {
	if frame == m.Hits[i].End {
		return nil
	}
	if !m.Ends(i) {
		return errors.New("This hitbox stays out until another one takes its place or the move ends.")
	}
	low, high := m.endLimits(i)
	if frame < low || frame > high {
		return fmt.Errorf("The last frame has to be from %d to %d.", low, high)
	}
	for k := range m.Hits {
		if m.close[k] == m.close[i] {
			m.Hits[k].End = frame
		}
	}
	return nil
}

// Copy leaves the original's hits alone when the copy is edited.
func (m Move) Copy() Move {
	m.Hits = slices.Clone(m.Hits)
	return m
}

// write puts the changed hits into the events they were read from.
func (m *Move) write(ev []Event, now []Hit) []Event {
	var rows []timed
	frame, moved := 0, false
	at := make([]int, len(ev))
	ev = slices.Clone(ev)
	for i, e := range ev {
		if e.ID == atFrame {
			frame = int(scalar(e.Args[0]))
		}
		at[i] = frame
	}
	for k, h := range now {
		was, i := m.Hits[k], m.event[k]
		moved = moved || h.Start != was.Start || h.End != was.End
		if h.Start != was.Start {
			at[i] = h.Start - 1
		}
		if c := m.close[k]; c >= 0 && h.End != was.End {
			at[c] = h.End
		}
		a := slices.Clone(ev[i].Args)
		ev[i].Args = a
		if h.Throw {
			a[2], a[3], a[4] = brawl.I(h.Damage), brawl.I(h.Angle), brawl.I(h.Growth)
			a[5], a[6], a[7] = brawl.I(h.Set), brawl.I(h.Base), brawl.I(h.Effect)
			continue
		}
		a[1], a[2], a[4] = brawl.I(h.Damage), brawl.I(h.Angle), brawl.I(h.Base)
		a[3] = brawl.U(uint32(h.Set)<<16 | uint32(h.Growth))
		if h.Size != was.Size {
			a[5] = brawl.F(h.Size)
		}
		if h.Damage != was.Damage || h.Effect != was.Effect {
			a[12] = brawl.U(hitFlags(h.Damage, uint32(h.Effect)))
		}
	}
	if !moved || !m.Timed {
		return ev
	}
	for i, e := range ev {
		if e.ID != atFrame && !m.idle[i] {
			rows = append(rows, timed{at[i], e})
		}
	}
	return script(rows)
}

func rowsOf(ev []Event) (rows []timed) {
	frame := 0
	for _, e := range ev {
		if e.ID == atFrame {
			frame = int(scalar(e.Args[0]))
		} else {
			rows = append(rows, timed{frame, e})
		}
	}
	return
}

// edit lists the moves that hit and puts the changes in.
func (v *Moves) edit() {
	seen := map[string]bool{}
	for s, name := range v.subs {
		if name == "" || byOthers.MatchString(name) && !v.done[s] && !strings.HasPrefix(name, "Throw") {
			continue
		}
		ev := v.Set.Script(brawl.Main, s)
		m := readMove(name, ev, v.Clips[v.clipOf(name)])
		m.Sub = s
		if len(m.Hits) == 0 {
			continue
		}
		first := !seen[name]
		seen[name] = true
		if first {
			v.List = append(v.List, m)
		}
		e, ok := v.Edits[name]
		if !ok {
			continue
		}
		if !slices.Equal(e.Was, m.Hits) || len(e.Now) != len(e.Was) {
			if first {
				v.left("%s: your changes don't fit its hitboxes anymore, so they were left out.", v.title(s))
			}
			continue
		}
		ev = m.write(ev, e.Now)
		v.Set.SetScript(brawl.Main, s, ev)
		if m.Timed {
			v.Set.SetScript(brawl.Sfx, s, swings(rowsOf(ev)))
		}
		if first {
			v.say("%s has your changes.", v.title(s))
		}
	}
}

func (v *Moves) clipOf(name string) string {
	if q := v.slot(name); q != nil && q.Same != "" {
		return q.Same
	}
	return name
}

// ListMoves converts only the moveset, to see what each move hits with.
func ListMoves(f *fighter.Fighter, m *Model, b *Base) ([]Move, error) {
	set, err := b.moveset()
	if err != nil {
		return nil, err
	}
	slots := Plan(f, b.Slots)
	frames := map[string]int{}
	for _, s := range slots {
		n := 0
		for _, p := range s.Pieces {
			if a, err := f.Anim(p.Anim); err == nil {
				from, to := p.span(a.Frames)
				n += to - from
			}
		}
		frames[s.Name] = n
	}
	v := &Moves{F: f, M: m, Set: set, Slots: slots, Clips: frames, Base: b.Bones}
	if err = v.Convert(); err != nil {
		return nil, err
	}
	return v.List, nil
}

func (b *Base) moveset() (*brawl.Moveset, error) {
	raw, err := os.ReadFile(b.files[b.Moveset])
	if err != nil {
		return nil, err
	}
	if raw, err = brawl.Unpack(raw); err != nil {
		return nil, err
	}
	set, err := brawl.OpenMoveset(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", b.Moveset, err)
	}
	return set, nil
}

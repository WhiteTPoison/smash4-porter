package convert

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"smash4-porter/internal/brawl"
	"smash4-porter/internal/fighter"
	"smash4-porter/internal/sm4"
)

// ACMD commands
const (
	flagOn  = 0x661B30DA
	flagOff = 0x17232732
	speed   = 0x7172A764
	endHits = 0x9245E1A8
	throwIt = 0xDF057B20
	callA   = 0x9126EBA2
	callB   = 0xFA1BC28A
)

func stretched(c uint32) bool { return c == 0x2988D50F || c == 0x7075DC5A }

type (
	Event = brawl.Event
	timed struct {
		frame int
		ev    Event
	}
)

var moves = map[string][]string{
	"Attack11": {"attack11"}, "Attack12": {"attack12"}, "Attack13": {"attack13"}, "AttackDash": {"attackdash"},
	"AttackS3S": {"attacks3", "attacks3s"}, "AttackS3Hi": {"attacks3hi", "attacks3"}, "AttackS3Lw": {"attacks3lw", "attacks3"},
	"AttackHi3": {"attackhi3"}, "AttackLw3": {"attacklw3"},
	"AttackS4S": {"attacks4", "attacks4s"}, "AttackS4Hi": {"attacks4hi", "attacks4"}, "AttackS4Lw": {"attacks4lw", "attacks4"},
	"AttackHi4": {"attackhi4"}, "AttackLw4": {"attacklw4"},
	"AttackAirN": {"attackairn"}, "AttackAirF": {"attackairf"}, "AttackAirB": {"attackairb"}, "AttackAirHi": {"attackairhi"}, "AttackAirLw": {"attackairlw"},
	"DownAttackU": {"downattacku"}, "DownAttackD": {"downattackd"}, "SlipAttack": {"slipattack"}, "CatchAttack": {"catchattack"},
	"CliffAttackQuick": {"cliffattackquick"}, "CliffAttackSlow": {"cliffattackquick"},
}

type Moves struct {
	F     *fighter.Fighter
	M     *Model
	Set   *brawl.Moveset
	Slots []Slot
	Clips map[string]int
	Base  []brawl.Bone
	Log   []string
	Todo  []string // what is left to do by hand
	Edits Edits
	List  []Move // the moves that hit, as converted

	at     map[string]int
	subs   []string
	weapon *fighter.Shot
	done   map[int]bool

	harmless []int // sub actions that only hit in Brawl
}

func (v *Moves) say(f string, a ...any)  { v.Log = append(v.Log, fmt.Sprintf(f, a...)) }
func (v *Moves) left(f string, a ...any) { v.Todo = append(v.Todo, fmt.Sprintf(f, a...)) }

// title is what a move is called, with where to find it in a moveset editor.
func (v *Moves) title(sub int) string {
	n := v.subs[sub]
	if s := MoveName(n); s != n {
		return fmt.Sprintf("%s (%s, sub action %X)", s, n, sub)
	}
	return fmt.Sprintf("%s (sub action %X)", n, sub)
}

func (v *Moves) Convert() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("moveset: %v", r)
		}
	}()
	v.at = map[string]int{}
	v.done = map[int]bool{}
	old := len(v.Set.Data)
	for i, b := range v.M.Bones {
		v.at[b.Name] = i
	}
	to := make([]int, len(v.Base))
	for i := range v.Base {
		n, p := 0, i
		for ; p >= 0; p = v.Base[p].Parent {
			if k, ok := v.at[v.Base[p].Name]; ok {
				n = k
				break
			}
		}
		to[i] = n
	}
	v.Set.Renumber(to)
	v.subs = v.Set.Subactions()
	v.stats()
	v.hurtboxes()
	v.normals()
	v.throws()
	v.specials()
	v.finish()
	v.harmlessNote()
	v.retimeScripts()
	v.voices()
	v.share()
	v.edit()
	v.Set.Neutral(old)
	return nil
}

func (v *Moves) harmlessNote() {
	var list []string
	for _, s := range v.harmless {
		if !v.done[s] {
			list = append(list, fmt.Sprintf("%s (%X)", v.subs[s], s))
		}
	}
	if len(list) > 0 {
		v.say("Smash 4 has no hitboxes for these sub actions, so they don't hit: %s.", strings.Join(list, ", "))
	}
}

func (v *Moves) script(names ...string) []uint32 {
	for _, n := range names {
		if w := v.F.Hits.Of(n); w != nil {
			return w
		}
	}
	return nil
}

func (v *Moves) slot(name string) *Slot {
	for i := range v.Slots {
		if v.Slots[i].Name == name {
			return &v.Slots[i]
		}
	}
	return nil
}

func (v *Moves) ratio(name string) float64 {
	s := v.slot(name)
	if s == nil || s.Frames == 0 {
		return 1
	}
	n := v.Clips[name]
	if s.Same != "" {
		n = v.Clips[s.Same]
	}
	if n == 0 {
		return 1
	}
	return float64(n) / float64(s.Frames)
}

func hasHits(ev []Event) bool {
	for _, e := range ev {
		if e.ID>>24 == 6 || e.ID>>24 == 0x64 {
			return true
		}
	}
	return false
}

func jumps(ev []Event) bool {
	for _, e := range ev {
		if e.ID == 0x00090100 || e.ID == 0x00070100 {
			return true
		}
	}
	return false
}

// The hitboxes of these are items, or are done elsewhere.
var byOthers = regexp.MustCompile(`^(Swing|Item|Throw|LightThrow|HeavyThrow|SmashThrow|Special|Final)`)

func (v *Moves) normals() {
	done, loud := map[string][]Event{}, map[string][]Event{}
	for s, name := range v.subs {
		if name == "Attack100" || name == "Attack100Start" || name == "Attack100End" || name == "AttackEnd" {
			v.rapid(s, name)
			continue
		}
		old := v.Set.Script(brawl.Main, s)
		names, ok := moves[name]
		if !ok {
			if byOthers.MatchString(name) || !slices.ContainsFunc(old, func(e Event) bool { return brawl.IsHitbox(e.ID) }) {
				continue
			}
			names = []string{strings.ToLower(name)}
		}
		if !hasHits(old) && !jumps(old) {
			continue
		}
		w := v.script(names...)
		if w == nil {
			if name != "NONE" && !strings.HasPrefix(name, "Dummy") {
				v.harmless = append(v.harmless, s)
			}
			v.Set.SetScript(brawl.Main, s, unhit(old))
			v.Set.SetScript(brawl.Gfx, s, nil)
			v.Set.SetScript(brawl.Sfx, s, nil)
			continue
		}
		ev, noise := done[name], loud[name]
		if ev == nil || !hasHits(ev) {
			air, cut := strings.HasPrefix(name, "AttackAir"), 0
			if m := smash.FindStringSubmatch(name); m != nil {
				cut = charge(v.script(attack4(m[1])))
			}
			rows, n := v.translate(w, cut, air, cut > 0)
			if q := v.slot(name); n == 0 && q != nil && len(q.Pieces) == 1 {
				if s := v.F.Shot(q.Pieces[0].Anim); s != nil {
					shot, hits := v.flight(s, cut+v.Clips[name])
					for _, r := range shot {
						rows = append(rows, timed{max(0, r.frame-cut), r.ev})
					}
					n = hits
				}
			}
			rows = append(rows, kept(old, v.ratio(name), air, strings.HasPrefix(name, "Attack1"))...)
			ev = script(rows)
			noise = swings(rows)
			done[name], loud[name] = ev, noise
			if n == 0 {
				v.left("%s doesn't hit. In Smash 4 it hits with something that isn't in its script, such as a projectile.", v.title(s))
			}
		}
		v.Set.SetScript(brawl.Main, s, ev)
		v.Set.SetScript(brawl.Gfx, s, nil)
		v.Set.SetScript(brawl.Sfx, s, noise)
	}
}

func (v *Moves) rapid(s int, name string) {
	var ev, noise []Event
	switch name {
	case "Attack100Start":
		if w := v.script("attack100start"); w != nil {
			rows, _ := v.translate(w, 0, false, false)
			ev, noise = script(rows), swings(rows)
		}
	case "Attack100":
		w := v.script("attack100")
		if w == nil {
			for _, k := range []uint32{brawl.Main, brawl.Gfx, brawl.Sfx} {
				v.Set.SetScript(k, s, unhit(v.Set.Script(k, s)))
			}
			return
		}
		rows, n := v.translate(w, 0, false, false)
		if sub := v.script("attack100sub"); n == 0 && sub != nil {
			one, _ := v.translate(sub, 0, false, false)
			for i := 0; i+1 < len(w); i++ {
				if w[i] == sm4.Async {
					for _, r := range one {
						rows = append(rows, timed{int(sm4.F(w[i+1])) + r.frame, r.ev})
					}
				}
			}
		}
		ev = append([]Event{brawl.E(0x00040100, brawl.I(-1))}, script(rows)...)
		noise = append([]Event{brawl.E(0x00040100, brawl.I(-1))}, swings(rows)...)
		noise = append(noise, brawl.E(0x01000000), brawl.E(0x00030000), brawl.E(0x00050000))
		ev = append(ev, brawl.E(0x120A0100, brawl.V(0x22000019)), brawl.E(0x01000000), brawl.E(0x00030000), brawl.E(0x00050000))
	default:
		w := v.script("attack100end", "attackend")
		if w == nil {
			return
		}
		rows, _ := v.translate(w, 0, false, false)
		ev = script(append(rows, timed{max(1, v.Clips[name]*2/3), brawl.E(0x64000000)}))
	}
	if ev != nil {
		v.Set.SetScript(brawl.Main, s, ev)
		v.Set.SetScript(brawl.Gfx, s, nil)
		v.Set.SetScript(brawl.Sfx, s, noise)
	}
}

func (v *Moves) bone(n uint32) int {
	if v.weapon != nil {
		return v.M.From[v.weapon.Bone]
	}
	i := int(n)
	if i == 0 {
		return 0
	}
	if i >= 1000 {
		i = i - 1000 + 26
	}
	if i < len(v.F.Swing) && v.F.Swing[i] < len(v.F.Bones) {
		return v.M.From[v.F.Swing[i]]
	}
	return 0
}

func hit(a []uint32, id int, at [3]float64, bone int) Event {
	angle := a[4]
	if angle > 361 {
		angle = 361
	}
	dmg := int(sm4.F(a[3]) + 0.5)
	el := a[12] & 0x1F
	if el > 0x16 {
		el = 0
	}
	b := brawl.F
	return brawl.E(0x06000D00, brawl.I(bone<<16|id), brawl.I(max(1, dmg)), brawl.U(angle), brawl.U(a[6]<<16|a[5]&0xFFFF), brawl.U(a[7]),
		b(sm4.F(a[8])), b(at[0]), b(at[1]), b(at[2]), b(0), b(sm4.F(a[14])), b(sm4.F(a[15])), brawl.U(hitFlags(dmg, el)))
}

// hitFlags has the effect of a hitbox and the sound that goes with it.
func hitFlags(dmg int, effect uint32) uint32 {
	flags := uint32(0x39030200)
	if effect == 2 {
		flags = 0x3C430600
	}
	switch {
	case dmg >= 13:
		flags |= 0x80
	case dmg >= 5:
		flags |= 0x40
	}
	return flags | effect
}

func (v *Moves) translate(w []uint32, cut int, air, smash bool) (out []timed, hits int) {
	open := -1
	var read func(w []uint32, frame, deep int) int
	read = func(w []uint32, frame, deep int) int {
		for i := 0; i < len(w); {
			c := w[i]
			n, isHit := sm4.Hitboxes[c]
			switch {
			case (c == sm4.Async || c == sm4.Sync) && i+1 < len(w):
				f := int(sm4.F(w[i+1]))
				if c == sm4.Sync {
					f += frame
				}
				if f < 0 || f > 1000 {
					i++
					continue
				}
				frame = f
				if open >= 0 && smash && frame > open+2 {
					out = append(out, timed{open + 2, brawl.E(0x06040000)})
					open = -1
				}
				i += 2
			case isHit && i+n < len(w):
				a := w[i+1 : i+1+n]
				at := [3]float64{sm4.F(a[9]), sm4.F(a[10]), sm4.F(a[11])}
				b := v.bone(a[2])
				at = v.M.spot(b, at)
				out = append(out, timed{frame, hit(a, int(a[0]%5), at, b)})
				hits++
				if stretched(c) && a[0] < 2 {
					end := v.M.spot(b, [3]float64{sm4.F(a[n-3]), sm4.F(a[n-2]), sm4.F(a[n-1])})
					if d := math.Hypot(math.Hypot(at[0]-end[0], at[1]-end[1]), at[2]-end[2]); d > 0.5 {
						out = append(out, timed{frame, hit(a, int(a[0]+3), end, b)})
					}
				}
				open = frame
				i += 1 + n
			case c == endHits:
				out = append(out, timed{frame, brawl.E(0x06040000)})
				open = -1
				i++
			case c == speed && i+1 < len(w) && sm4.F(w[i+1]) > 0.2 && sm4.F(w[i+1]) < 5:
				out = append(out, timed{frame, brawl.E(0x04070100, brawl.F(1/sm4.F(w[i+1])))})
				i += 2
			case (c == flagOn || c == flagOff) && i+1 < len(w) && w[i+1] == 0x2100000D && air:
				id := uint32(0x120A0100)
				if c == flagOff {
					id = 0x120B0100
				}
				out = append(out, timed{frame, brawl.E(id, brawl.V(0x2200001E))})
				i += 2
			case (c == callA || c == callB) && i+1 < len(w) && v.F.Hits[w[i+1]] != nil && deep < 3:
				frame = read(v.F.Hits[w[i+1]], frame, deep+1)
				i += 2
			default:
				i++
			}
		}
		return frame
	}
	read(w, 0, 0)
	if open >= 0 {
		out = append(out, timed{open + 2, brawl.E(0x06040000)})
	}
	for i := range out { // Smash 4 counts frames from 1
		out[i].frame = max(0, out[i].frame-cut-1)
	}
	return
}

func scalar(a brawl.Arg) float64 { return float64(int32(a.Value)) / 60000 }

func kept(old []Event, ratio float64, air, jab bool) (out []timed) {
	frame, depth := 0.0, 0
	for _, e := range old {
		at := max(1, int(math.Round(frame*ratio)))
		switch e.ID {
		case 0x00020100:
			frame = scalar(e.Args[0])
		case 0x00010100:
			frame += scalar(e.Args[0])
		case 0x000A0100, 0x000A0200, 0x000A0400:
			depth++
		case 0x000F0000:
			depth = max(0, depth-1)
		case 0x06050100, 0x06080200, 0x06060100, 0x64000000:
			if depth == 0 {
				out = append(out, timed{at, e})
			}
		case 0x120A0100, 0x120B0100:
			b := e.Args[0].Value
			if depth == 0 && !air && (b == 0x22000002 || b == 0x22000010 || b == 0x22000011 || jab && b>>8 == 0x220000 && b != 0x2200001E) {
				out = append(out, timed{at, e})
			}
		case 0x00070100, 0x00090100:
			if air && depth == 0 {
				out = append(out, timed{at, brawl.E(0x64000000)})
			}
		}
	}
	return
}

func script(rows []timed) (out []Event) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].frame < rows[j].frame })
	now := 0
	for _, r := range rows {
		if r.frame > now {
			now = r.frame
			out = append(out, brawl.E(0x00020100, brawl.F(float64(now))))
		}
		out = append(out, r.ev)
	}
	return
}

func (v *Moves) throws() {
	for s, name := range v.subs {
		if !strings.HasPrefix(name, "Throw") {
			continue
		}
		old := v.Set.Script(brawl.Main, s)
		if len(old) == 0 {
			continue
		}
		w := v.script(strings.ToLower(strings.TrimSuffix(name, "Start")))
		var ev []Event
		i := 0
		for _, e := range old {
			if brawl.IsHitbox(e.ID) {
				continue
			}
			if e.ID == 0x060E1100 {
				for i+7 < len(w) && w[i] != throwIt {
					i++
				}
				if i+7 < len(w) {
					e.Args = append([]brawl.Arg{}, e.Args...)
					e.Args[2] = brawl.I(int(sm4.F(w[i+3]) + 0.5))
					e.Args[3] = brawl.U(min(361, w[i+4]))
					e.Args[4], e.Args[5], e.Args[6] = brawl.U(w[i+5]), brawl.U(w[i+6]), brawl.U(w[i+7])
					i += 8
				}
			}
			ev = append(ev, e)
		}
		if !jumps(ev) {
			ev = stretch(ev, v.ratio(name))
		}
		v.Set.SetScript(brawl.Main, s, ev)
	}
}

func stretch(ev []Event, ratio float64) []Event {
	if math.Abs(ratio-1) < 0.02 {
		return ev
	}
	out := append([]Event{}, ev...)
	for i, e := range out {
		if e.ID == 0x00020100 || e.ID == 0x00010100 {
			f := math.Round(scalar(e.Args[0]) * ratio)
			if scalar(e.Args[0]) >= 1 {
				f = max(1, f)
			}
			out[i] = brawl.E(e.ID, brawl.F(f))
		}
	}
	return out
}

var untouched = regexp.MustCompile(`^(Attack|Special|Throw|Item|Final)`)

func (v *Moves) retimeScripts() {
	for s, name := range v.subs {
		if name == "" || untouched.MatchString(name) {
			continue
		}
		if _, ok := moves[name]; ok {
			continue
		}
		r := v.ratio(name)
		if math.Abs(r-1) < 0.02 {
			continue
		}
		for _, k := range []uint32{brawl.Main, brawl.Gfx, brawl.Sfx, brawl.Other} {
			if ev := v.Set.Script(k, s); len(ev) > 0 && !jumps(ev) {
				v.Set.SetScript(k, s, stretch(ev, r))
			}
		}
	}
}

func (v *Moves) share() {
	at := map[string]int{}
	for s, n := range v.subs {
		if _, ok := at[n]; !ok && n != "" {
			at[n] = s
		}
	}
	for s, n := range v.subs {
		if q := v.slot(n); q != nil && q.Same != "" {
			if from, ok := at[q.Same]; ok {
				v.Set.ShareAnimation(s, from)
			} else {
				v.Set.SetAnimation(s, q.Same)
			}
		}
	}
}

const (
	ownSubactions = 0x1BB
	firstOwn      = 0x112 // the first status of a fighter's own
)

// action ids and requirements
const (
	statusWait  = 0x0
	statusFall  = 0xE
	statusSpent = 0x10
	onGround    = 3
	inAir       = 4
	animEnds    = 1
)

func (v *Moves) specials() {
	for _, k := range []struct {
		kind   string
		status int
	}{{"N", 0x112}, {"S", 0x113}, {"Hi", 0x114}, {"Lw", 0x115}} {
		if k.status-0x112 >= v.Set.Actions() {
			continue
		}
		ground, air := -1, -1
		for s := ownSubactions; s < len(v.subs); s++ {
			kind, up := specialOf(v.subs[s])
			if kind != k.kind {
				continue
			}
			if ground < 0 && !up {
				ground = s
			}
			if air < 0 && up {
				air = s
			}
		}
		if air < 0 {
			air = ground
		}
		if ground < 0 {
			ground = air
		}
		if ground < 0 {
			v.left("%s: the Brawl character has no animation of its own for it, so it still does what it did.", MoveName("Special"+k.kind))
			continue
		}
		title := v.title(ground)
		if kind, _ := specialOf(v.subs[ground]); !strings.HasPrefix(v.subs[ground], "Special") {
			title = fmt.Sprintf("%s (%s, sub action %X)", MoveName("Special"+kind), v.subs[ground], ground)
		}
		hits, rises := 0, false
		var shot *fighter.Shot
		for i, s := range []int{ground, air} {
			q := v.slot(v.subs[s])
			if q == nil || i == 1 && air == ground {
				continue
			}
			rows, n := v.pieces(q.Pieces)
			hits = max(hits, n)
			for _, p := range q.Pieces {
				if t := v.F.Shot(p.Anim); t != nil {
					shot = t
				}
			}
			if k.kind == "Hi" {
				var lift []timed
				lift, rises = v.recovery(q.Pieces)
				rows = append(rows, lift...)
			}
			v.fill(s, rows)
		}
		ev := plainSpecial(ground, air)
		if k.kind == "Hi" {
			ev = recovery(ground, air, rises)
		}
		for _, status := range v.stages(k.kind) {
			v.Set.SetAction(status, ev, nil)
		}
		v.Set.SetAction(k.status, ev, nil)
		if shot != nil {
			v.left("%s sends out its projectile (%s), but the path is an estimate and it disappears when the move ends.", title, shot.Weapon)
		} else if hits == 0 {
			v.left("%s plays its animation but doesn't hit. What it does in Smash 4 is in its code.", title)
		} else {
			v.say("%s has %d hitboxes.", title, hits)
		}
		if k.kind == "Hi" && !rises {
			v.left("%s rises with momentum events, because Smash 4 moves the character in code. Adjust their speeds to get the right height.", title)
		}
	}
}

// stages finds the original's later parts of a special. The game goes straight to one
// of those for some characters.
func (v *Moves) stages(kind string) (out []int) {
	for status := finalSmash + 1; status < firstOwn+v.Set.Actions(); status++ {
		entry, _ := v.Set.Action(status)
		for _, e := range entry {
			if e.ID>>16 != 0x0400 || len(e.Args) == 0 || e.Args[0].Type != brawl.Int || int(e.Args[0].Value) >= len(v.subs) {
				continue
			}
			if k, _ := specialOf(v.subs[e.Args[0].Value]); k == kind {
				out = append(out, status)
				break
			}
		}
	}
	return
}

func (v *Moves) pieces(list []Piece) (out []timed, hits int) {
	start := 0
	for _, p := range list {
		a, err := v.F.Anim(p.Anim)
		if err != nil {
			continue
		}
		from, to := p.span(a.Frames)
		if w := v.F.Hits.Of(p.Anim); w != nil {
			rows, n := v.translate(w, 0, false, false)
			hits += n
			for _, r := range rows {
				if r.frame <= to {
					out = append(out, timed{start + max(0, r.frame-from), r.ev})
				}
			}
		}
		if s := v.F.Shot(p.Anim); s != nil {
			rows, n := v.flight(s, a.Frames)
			hits += n
			for _, r := range rows {
				if r.frame <= to {
					out = append(out, timed{start + max(0, r.frame-from), r.ev})
				}
			}
		}
		start += to - from
		if len(list) > 1 {
			out = append(out, timed{start, brawl.E(0x06040000)})
		}
	}
	return
}

// flight is what a projectile does from its launch to the end of the animation.
func (v *Moves) flight(s *fighter.Shot, frames int) (out []timed, hits int) {
	v.weapon = s
	rows, hits := v.translate(s.Script, 0, false, false)
	v.weapon = nil
	launch := s.Launch(frames)
	for _, r := range rows {
		if f := launch + r.frame; f < frames && r.ev.ID != 0x06040000 {
			out = append(out, timed{f, r.ev})
		}
	}
	return append(out, timed{frames - 1, brawl.E(0x06040000)}), hits
}

func plainSpecial(ground, air int) []Event {
	req, bit := brawl.R, brawl.V(0x22000010)
	ev := []Event{
		brawl.E(0x02010200, brawl.I(statusWait), req(animEnds)), brawl.E(0x02040100, req(onGround)),
		brawl.E(0x02010200, brawl.I(statusFall), req(animEnds)), brawl.E(0x02040100, req(inAir)),
		brawl.E(0x00040100, brawl.I(-1)),
	}
	for n, q := range []struct{ sub, move, edge int }{{ground, 6, 1}, {air, 0xA, 5}} {
		where, other := brawl.E(0x000A0100, req(onGround)), uint32(inAir)
		if n == 1 {
			where, other = brawl.E(0x000E0000), onGround
		}
		ev = append(ev, where,
			brawl.E(0x0E000100, brawl.I(q.move)), brawl.E(0x08000100, brawl.I(q.edge)),
			brawl.E(0x000A0200, req(8), bit), brawl.E(0x04000200, brawl.I(q.sub), brawl.B(1)), brawl.E(0x000E0000),
			brawl.E(0x04000100, brawl.I(q.sub)), brawl.E(0x120A0100, bit), brawl.E(0x000F0000),
			brawl.E(0x04010200, brawl.I(n), req(other)))
	}
	return append(ev, brawl.E(0x000F0000), brawl.E(0x01010000), brawl.E(0x00050000))
}

func (v *Moves) recovery(list []Piece) (lift []timed, moves bool) {
	root := v.F.Bone("TransN")
	top, length := 0.0, 0
	for _, p := range list {
		a, err := v.F.Anim(p.Anim)
		if err != nil {
			continue
		}
		from, to := p.span(a.Frames)
		length += to - from
		if t := a.Tracks[root]; t != nil {
			for _, x := range t.T {
				top = max(top, x[1])
			}
		}
	}
	if top > 15 {
		return nil, true
	}
	push := func(f int, y float64) timed {
		return timed{f, brawl.E(0x0E080400, brawl.F(0), brawl.F(y), brawl.I(1), brawl.I(0))}
	}
	start := min(8, max(3, length/6))
	lift = append(lift, timed{start, brawl.E(0x0E080200, brawl.F(0), brawl.F(0))}, push(start, 2.6))
	for f := start + 1; f < min(length-6, start+34); f++ {
		lift = append(lift, push(f, 0.07))
	}
	return lift, false
}

func recovery(ground, air int, rises bool) []Event {
	req := brawl.R
	move := 0
	if rises {
		move = 0xA
	}
	return []Event{
		brawl.E(0x02010200, brawl.I(statusSpent), req(animEnds)),
		brawl.E(0x08000100, brawl.I(5)), brawl.E(0x08020100, brawl.I(2)),
		brawl.E(0x0E000100, brawl.I(move)),
		brawl.E(0x000A0100, req(onGround)), brawl.E(0x04000100, brawl.I(ground)), brawl.E(0x000E0000),
		brawl.E(0x04000100, brawl.I(air)), brawl.E(0x000F0000),
	}
}

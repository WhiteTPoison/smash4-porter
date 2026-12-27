package convert

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"smash4-porter/internal/fighter"
	"smash4-porter/internal/sm4"
)

type Slot struct {
	Name   string
	Frames int
	Loop   bool
	Pieces []Piece
	Same   string
	Guess  bool
	Swap   *Swap // comes from a Brawl character instead
}

var renamed = map[string]string{
	"WalkBrake": "WalkBrakeL", "RunBrake": "RunBrakeL", "EntryL": "Entry", "EntryR": "Entry",
	"HeavyWalk1": "HeavyWalk", "HeavyWalk2": "HeavyWalk", "CatchAir": "CatchDash", "DamageFace": "DamageHi1",
	"CliffAttackSlow": "CliffAttackQuick", "CliffClimbSlow": "CliffClimbQuick", "CliffEscapeSlow": "CliffEscapeQuick",
	"CliffJumpSlow1": "CliffJumpQuick1", "CliffJumpSlow2": "CliffJumpQuick2",
	"LadderCatchL": "LadderCatchR", "LadderCatchAirL": "LadderCatchAirR", "LadderCatchEndL": "LadderCatchEndR",
	"AttackAirLwHit": "AttackAirLw", "AttackDashHit": "AttackDash", "Final": "FinalStart", "FinalAir": "FinalAirStart", "FinalDash": "FinalReady",
	"SlipDash": "SlipEscapeF", "SlipTurn": "SlipWait", "ItemLauncher": "ItemScopeStart", "ItemLauncherFire": "ItemScopeFire",
	"ItemLauncherAirFire": "ItemScopeAirFire", "ItemLauncherFall": "Fall", "Swing4Hold": "Swing4Charge", "Swing4Start": "Swing4Charge",
	"ThrowHiStart": "ThrowHi", "ThrowHiShoot": "ThrowHi", "ThrowHiEnd": "ThrowHi", "ThrowAirStart": "ThrowHi",
	"ThrowAirFall": "Fall", "ThrowAirLanding": "LandingHeavy", "Attack100End": "AttackEnd",
}

var smash = regexp.MustCompile(`^Attack(S4|Hi4|Lw4)(Start|Hold|S|Hi|Lw|)$`)
var special = regexp.MustCompile(`^Special(Air)?(N|S|Hi|Lw)`)

// Wario's side special has a name of its own.
const shoulder = "ShoulderCharge"

// specialOf says which special an animation is from, such as N or Hi.
func specialOf(name string) (kind string, air bool) {
	if strings.HasPrefix(name, shoulder) {
		return "S", strings.Contains(name, "Air")
	}
	if m := special.FindStringSubmatch(name); m != nil && !borrowed.MatchString(name) {
		return m[2], m[1] != ""
	}
	return "", false
}

var borrowed = regexp.MustCompile(`(Bitten|Capture|Egg|Zitabata|SpecialSZ)`)

func charge(w []uint32) int {
	frame := 0
	for i := 0; i+1 < len(w); i++ {
		switch {
		case w[i] == sm4.Async:
			frame = int(sm4.F(w[i+1]))
			i++
		case w[i] == sm4.Sync:
			frame += int(sm4.F(w[i+1]))
			i++
		case w[i] == flagOn && w[i+1] == 0x2100001B:
			return frame
		}
	}
	return 0
}

func attack4(kind string) string { return "attack" + strings.ToLower(kind) }

func first(f *fighter.Fighter, names ...string) string {
	for _, n := range names {
		if f.Has(n) {
			return n
		}
	}
	return ""
}

// Special lists the animations of a special, in the order they play.
func Special(f *fighter.Fighter, kind string, air bool) []Piece {
	list := opening(f, kind, air)
	for _, p := range list {
		if f.Strikes(p.Anim) || f.Shot(p.Anim) != nil {
			return list
		}
	}
	for _, s := range f.Shots {
		if s.Kind == kind {
			return list
		}
	}
	if kind == "Lw" && counters[f.Name] {
		return list
	}
	// The game changes to the part that hits on its own.
	parts := []string{"Jump", "Spin", "Heading", "Dash", "Attack"}
	if !pickOne(f) {
		parts = append([]string{"2"}, parts...)
	}
	pre := []string{"Special" + kind, "SpecialAir" + kind}
	if air {
		pre[0], pre[1] = pre[1], pre[0]
	}
	for _, s := range parts {
		for _, a := range pre {
			if len(list) == 0 || !f.Has(a+s) || !f.Strikes(a+s) {
				continue
			}
			p := Piece{Anim: a + s}
			if an, err := f.Anim(p.Anim); err == nil && an.Frames > 90 {
				p.To = 60
			}
			if n := len(list) - 1; n > 0 && strings.Contains(list[n].Anim, "End") {
				return append(list[:n:n], p, list[n])
			}
			return append(list, p)
		}
	}
	return list
}

// These only hit back when they are attacked.
var counters = map[string]bool{"gekkouga": true, "shulk": true}

// pickOne reports whether the numbers in the names stand for different specials to pick
// from, as they do for Palutena and the Mii fighters.
func pickOne(f *fighter.Fighter) bool {
	return slices.ContainsFunc(f.Anims, func(a string) bool { return strings.HasPrefix(a, "SpecialN3") })
}

func opening(f *fighter.Fighter, kind string, air bool) []Piece {
	try := func(pre string) (out []Piece) {
		if start := first(f, pre+"Start", pre+"StartL", pre+"1Start", pre+"Ready"); start != "" {
			out = append(out, Piece{Anim: start})
		} else if n := first(f, pre+"1"); n != "" && !f.Has(pre) {
			return []Piece{{Anim: n}}
		}
		long := func(n string) Piece {
			if a, err := f.Anim(n); err == nil && a.Frames > 90 && len(out) > 0 {
				return Piece{Anim: n, To: 40}
			}
			return Piece{Anim: n}
		}
		main := first(f, pre, pre+"2")
		if main != "" {
			out = append(out, long(main))
		} else if n := first(f, pre+"Loop", pre+"Hold", pre+"Spin", pre+"Dash", pre+"Charge", pre+"HoldS"); n != "" {
			out = append(out, Piece{Anim: n, To: 30})
		}
		if n := first(f, pre+"Shoot", pre+"Fire", pre+"FireS", pre+"Attack", pre+"Throw", pre+"End", pre+"EndR"); n != "" && len(out) > 0 && (main == "" || len(out) == 1 && !f.Has(pre)) {
			out = append(out, Piece{Anim: n})
		}
		if len(out) > 0 {
			return
		}
		var any []string
		for _, a := range f.Anims {
			if strings.HasPrefix(a, pre) && !borrowed.MatchString(a) && !strings.Contains(a, "Stick") {
				any = append(any, a)
			}
		}
		sort.SliceStable(any, func(i, j int) bool { return f.Hits.Of(any[i]) != nil && f.Hits.Of(any[j]) == nil })
		if len(any) > 0 {
			return []Piece{{Anim: any[0]}}
		}
		return nil
	}
	pre := []string{"Special" + kind, "SpecialAir" + kind}
	if air {
		pre[0], pre[1] = pre[1], pre[0]
	}
	a := try(pre[0])
	b := try(pre[1])
	if len(a) == 0 || len(b) > len(a) && len(a) == 1 && strings.HasSuffix(a[0].Anim, "Start") {
		if len(a) == 1 && len(b) > 1 {
			return append(a, b[1:]...)
		}
		return b
	}
	return a
}

// A special's projectile leaves in the last of its animations.
func aim(f *fighter.Fighter) {
	for _, s := range f.Shots {
		if f.Has(s.Kind) {
			f.Fire(s.Kind, s.Kind)
			continue
		}
		for _, air := range []bool{false, true} {
			if list := Special(f, s.Kind, air); len(list) > 0 {
				f.Fire(s.Kind, list[len(list)-1].Anim)
			}
		}
	}
}

func Plan(f *fighter.Fighter, slots []Slot) []Slot {
	out := append([]Slot{}, slots...)
	made := map[string]string{}
	for i := range out {
		s := &out[i]
		s.Pieces = pieces(f, s.Name)
		if once(s.Name) {
			s.Loop = false
		}
		if len(s.Pieces) == 0 {
			s.Guess = true
			n := "Wait1"
			if strings.Contains(s.Name, "Air") || strings.Contains(s.Name, "Fall") {
				n = "Fall"
			}
			s.Pieces = []Piece{{Anim: n}}
		}
		key := ""
		for _, p := range s.Pieces {
			key += p.Anim + ":" + string(rune(p.From)) + string(rune(p.To)) + " "
		}
		if n, ok := made[key]; ok {
			s.Same = n
		} else {
			made[key] = s.Name
		}
	}
	return out
}

// The specials wait for their animation to end.
func once(name string) bool {
	kind, _ := specialOf(name)
	return kind != "" || strings.HasPrefix(name, "Final")
}

func pieces(f *fighter.Fighter, name string) []Piece {
	if m := smash.FindStringSubmatch(name); m != nil {
		main := first(f, "Attack"+m[1]+m[2], "Attack"+m[1], "Attack"+m[1]+"S")
		if m[2] == "Start" || m[2] == "Hold" {
			main = first(f, "Attack"+m[1], "Attack"+m[1]+"S")
		}
		hold := first(f, "Attack"+m[1]+"Charge", "Attack"+m[1]+"Hold")
		c := charge(f.Hits.Of(attack4(m[1])))
		switch {
		case main == "":
			return nil
		case m[2] == "Start":
			return []Piece{{Anim: main, To: c + 1}}
		case m[2] == "Hold" && hold != "":
			return []Piece{{Anim: hold}}
		case m[2] == "Hold":
			return []Piece{{Anim: main, From: c, To: c + 1}}
		}
		return []Piece{{Anim: main, From: c}}
	}
	if kind, air := specialOf(name); kind != "" {
		return Special(f, kind, air)
	}
	if n := renamed[name]; !f.Has(name) && f.Has(n) {
		return []Piece{{Anim: n}}
	}
	if f.Has(name) {
		return []Piece{{Anim: name}}
	}
	if strings.HasPrefix(name, "SmashThrow") {
		return pieces(f, "LightThrow"+strings.TrimPrefix(name, "SmashThrow"))
	}
	best := ""
	for _, a := range f.Anims {
		if len(a) >= 5 && len(a) > len(best) && strings.HasPrefix(name, a) {
			best = a
		}
	}
	if best != "" {
		return []Piece{{Anim: best}}
	}
	for _, n := range []string{name + "1", name + "S", name + "N", name + "R", strings.TrimRight(name, "0123456789")} {
		if f.Has(n) {
			return []Piece{{Anim: n}}
		}
	}
	return nil
}

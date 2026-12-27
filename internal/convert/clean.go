package convert

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"smash4-porter/internal/brawl"
)

// Sounds any character may use.
const (
	swingPunch = 0x35 // small, medium, large
	swingSword = 0x38
	jumpLow    = 0x48
	jumpHigh   = 0x49
	dashStart  = 0x5A
	dashStop   = 0x5B
	footstep   = 0x7F
	landing    = 0x90
)

var standIns = []struct {
	name  *regexp.Regexp
	sound int
}{
	{regexp.MustCompile(`^(RunBrake|WalkBrake)`), dashStop},
	{regexp.MustCompile(`^Dash$`), dashStart},
	{regexp.MustCompile(`^(Walk|Run|Turn|Escape[^A]|Step|CatchDash|HeavyWalk|ItemHammerMove)`), footstep},
	{regexp.MustCompile(`^(Landing|Passive|DownStand|DownForward|DownBack)`), landing},
	{regexp.MustCompile(`^Jump(F|B)`), jumpHigh},
	{regexp.MustCompile(`^(Jump|CliffJump|EscapeAir|PassiveCeil|PassiveWallJump)`), jumpLow},
	{regexp.MustCompile(`^Swing`), swingPunch + 1},
}

// These pick the version of a step or landing that fits the ground.
const (
	landByGround = 0x0A090100
	byGround     = 0x0A0A0100
)

func play(sound int) Event { return brawl.E(0x0A000100, brawl.I(sound)) }

// swings has a sound for each time an attack starts to hit.
func swings(rows []timed) []Event {
	var out []timed
	last := -100
	loud := map[int]int{}
	for _, r := range rows {
		if r.ev.ID != 0x06000D00 {
			continue
		}
		size := 0
		if d := r.ev.Args[1].Value; d >= 13 {
			size = 2
		} else if d >= 5 {
			size = 1
		}
		s := swingPunch
		if r.ev.Args[12].Value&0x1F == 2 {
			s = swingSword
		}
		loud[r.frame] = max(loud[r.frame], s+size)
	}
	for _, r := range rows {
		if s := loud[r.frame]; s > 0 && r.frame >= last+5 {
			last = r.frame
			out = append(out, timed{max(1, r.frame-2), play(s)})
		}
	}
	return script(out)
}

// voices puts common sounds where the original character has its own. The rest of
// those go in Neutral.
func (v *Moves) voices() {
	for s, name := range v.subs {
		if name == "" {
			continue
		}
		sound := 0
		for _, k := range standIns {
			if k.name.MatchString(name) {
				sound = k.sound
				break
			}
		}
		if sound == 0 {
			continue
		}
		for _, kind := range []uint32{brawl.Main, brawl.Sfx} {
			old := v.Set.Script(kind, s)
			var ev []Event
			frame, last, changed := 0.0, -100.0, false
			for _, e := range old {
				switch {
				case e.ID == 0x00020100:
					frame = scalar(e.Args[0])
				case e.ID == 0x00010100:
					frame += scalar(e.Args[0])
				case brawl.IsSound(e) && !brawl.Common(e.Args[0].Value):
					changed = true
					if e.ID != 0x0A000100 && e.ID != byGround && e.ID != landByGround || frame < last+5 {
						continue
					}
					last = frame
					e = brawl.E(e.ID, brawl.I(sound))
				}
				ev = append(ev, e)
			}
			if changed {
				v.Set.SetScript(kind, s, ev)
			}
		}
	}
}

func (v *Moves) hurtboxes() {
	var list []brawl.Capsule
	for _, r := range v.F.Hurt {
		if len(r) < 11 {
			continue
		}
		b := v.bone(uint32(r[7]))
		list = append(list, brawl.Capsule{From: v.M.spot(b, [3]float64{r[0], r[1], r[2]}), To: v.M.spot(b, [3]float64{r[3], r[4], r[5]}), Size: r[6],
			Bone: b, Zone: int(r[8]) & 3, Part: int(r[9]) & 3})
	}
	if len(list) == 0 {
		v.say("Smash 4's hurtboxes were not found, so the ones of the Brawl character stay")
		return
	}
	v.Set.SetHurtboxes(list)
	var ledge [][4]float64
	for _, r := range v.F.Ledge {
		if len(r) == 4 {
			ledge = append(ledge, [4]float64(r))
		}
	}
	v.Set.SetLedgeReach(ledge)
}

const finalSmash = 0x116

// finish does the Final Smash, and empties what is left of the original's specials.
func (v *Moves) finish() {
	ground, air := -1, -1
	for s := ownSubactions; s < len(v.subs); s++ {
		switch n := v.subs[s]; {
		case !strings.HasPrefix(n, "Final"):
		case strings.HasPrefix(n, "FinalAir"):
			if air < 0 {
				air = s
			}
		case ground < 0:
			ground = s
		}
	}
	if air < 0 {
		air = ground
	}
	if ground < 0 {
		ground = air
	}
	if ground >= 0 && finalSmash-firstOwn < v.Set.Actions() {
		hits := 0
		for i, s := range []int{ground, air} {
			q := v.slot(v.subs[s])
			if q == nil || i == 1 && air == ground {
				continue
			}
			rows, n := v.pieces(q.Pieces)
			hits = max(hits, n)
			v.fill(s, rows)
		}
		ev := append([]Event{brawl.E(0x0C060000)}, plainSpecial(ground, air)...)
		v.Set.SetAction(finalSmash, ev, []Event{brawl.E(0x0C070000)})
		if hits == 0 {
			v.say("Final Smash: plays the start of the Smash 4 one but doesn't hit")
		} else {
			v.say("Final Smash: only the start of the Smash 4 one, %d hitboxes", hits)
		}
	}
	for s := ownSubactions; s < len(v.subs); s++ {
		if n := v.subs[s]; !v.done[s] && (once(n) || strings.HasPrefix(n, "Special")) {
			for _, k := range []uint32{brawl.Main, brawl.Gfx, brawl.Sfx, brawl.Other} {
				v.Set.SetScript(k, s, nil)
			}
		}
	}
}

// fill replaces the scripts of a special.
func (v *Moves) fill(s int, rows []timed) {
	v.done[s] = true
	v.Set.PlayOnce(s)
	v.Set.SetScript(brawl.Main, s, script(rows))
	v.Set.SetScript(brawl.Sfx, s, swings(rows))
	v.Set.SetScript(brawl.Gfx, s, nil)
	v.Set.SetScript(brawl.Other, s, nil)
}

// unhit drops the hitboxes of an attack that Smash 4 has none for.
func unhit(old []Event) (ev []Event) {
	for _, e := range old {
		if !brawl.IsHitbox(e.ID) {
			ev = append(ev, e)
		}
	}
	return
}

// Title is a character's name the way Brawl spells them in its files.
func Title(name string) string { return strings.ToUpper(name[:1]) + name[1:] }

var otherFile = regexp.MustCompile(`^[A-Z][A-Za-z]*\d*(_en)?\.pac$`)

// others writes empty versions of the files for the entrance, Final Smash and results.
func (j *Job) others(files string) error {
	list, err := os.ReadDir(j.Base.Dir)
	if err != nil {
		return err
	}
	skip := map[string]bool{j.Base.Moveset: true, j.Base.Motion: true}
	if j.Base.twin != nil {
		skip[j.Base.twin.Motion] = true
	}
	for _, n := range j.Base.Costumes {
		skip[n] = true
	}
	for _, e := range list {
		n := e.Name()
		if skip[n] || !strings.HasPrefix(n, "Fit"+j.Base.Name) || !otherFile.MatchString(n[3+len(j.Base.Name):]) {
			continue
		}
		if strings.EqualFold(j.Base.Name, "Kirby") && !strings.Contains("KirbyEntry.pac KirbyFinal.pac KirbyFinalSpy.pac KirbyResult.pac KirbyFake.pac", n[3:]) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(j.Base.Dir, n))
		if err != nil {
			return err
		}
		if raw, err = brawl.Blank(raw, j.rename()); err != nil {
			continue
		}
		if err = os.WriteFile(filepath.Join(files, n), raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (j *Job) rename() func(string) string { return brawl.Renamer(j.Base.Name, Title(j.F.Name)) }

package convert

import "math"

// Offset in Brawl's attribute table -> value number in fighter_param.bin.
// The two games share most of this table.
var plainStats = map[uint32]int{
	0x000: 1, 0x004: 2, 0x008: 3, // walk
	0x00C: 7, 0x010: 8, 0x014: 9, 0x018: 10, 0x01C: 11, // traction, dash, run
	0x034: 13, 0x03C: 14, 0x040: 15, 0x04C: 16, // sideways speed of jumps
	0x064: 24, 0x068: 25, 0x084: 27, // gravity, fall, fast fall
	0x074: 20, 0x078: 21, 0x07C: 22, 0x080: 23, // moving in the air
	0x0B0: 33, 0x0B4: 44, // weight, size
	0x13C: 40, 0x140: 28, 0x144: 29, 0x148: 30, 0x14C: 31, 0x150: 32, // landing
	0x164: 70, 0x168: 71, 0x16C: 113, // wall jump
	0x260: 143, 0x264: 144, 0x268: 145, 0x26C: 146, 0x270: 147, 0x274: 148, 0x278: 149, // reach for items
}

var wholeStats = map[uint32]int{0x030: 12, 0x060: 34, 0x154: 41} // jump squat, jumps, hard landing

const (
	fullHop, shortHop, airJump = 0x038, 0x044, 0x048
	shieldSize                 = 0x0C4
)

// These are set as a share of the full hop.
var hopShares = []uint32{0x050, 0x054, 0x0C8, 0x1F0}

func (v *Moves) stats() {
	row := v.F.Stats
	if row == nil {
		v.say("Smash 4's walk speed, weight and so on were not found, so those are still the Brawl character's.")
		return
	}
	at := v.Set.Attributes()
	get := func(o uint32) float64 { return float64(math.Float32frombits(v.Set.Word(at + o))) }
	set := func(o uint32, x float64) { v.Set.SetWord(at+o, math.Float32bits(float32(x))) }
	for o, i := range plainStats {
		set(o, row[i])
	}
	// Smash 4 stores jump heights, Brawl stores speeds.
	g := row[24]
	hop := func(height float64) float64 { return math.Sqrt(2*g*height) + g/2 }
	old, now := get(fullHop), hop(row[17])
	set(fullHop, now)
	set(shortHop, hop(row[18]))
	for _, o := range hopShares {
		set(o, get(o)*now/old)
	}
	jumps := get(airJump) > 0
	if jumps {
		set(airJump, hop(row[19])/now)
	}
	for o, i := range wholeStats {
		if o != 0x060 || jumps {
			v.Set.SetWord(at+o, uint32(int(row[i])))
		}
	}
	if !jumps && int(row[34]) != int(v.Set.Word(at+0x060)) {
		v.say("The Brawl character's extra jumps are part of its own code, so it keeps them.")
	}
	set(shieldSize, row[45]/1.2)
}

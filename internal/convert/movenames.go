package convert

import (
	"regexp"
	"strings"
)

var moveNames = map[string]string{
	"Attack11": "Jab 1", "Attack12": "Jab 2", "Attack13": "Jab 3",
	"Attack100Start": "Rapid jab start", "Attack100": "Rapid jab", "Attack100End": "Rapid jab end", "AttackEnd": "Rapid jab end",
	"AttackDash": "Dash attack",
	"AttackS3S":  "Forward tilt", "AttackS3Hi": "Forward tilt, up", "AttackS3Lw": "Forward tilt, down",
	"AttackHi3": "Up tilt", "AttackLw3": "Down tilt",
	"AttackS4S": "Forward smash", "AttackS4Hi": "Forward smash, up", "AttackS4Lw": "Forward smash, down",
	"AttackHi4": "Up smash", "AttackLw4": "Down smash",
	"AttackAirN": "Neutral air", "AttackAirF": "Forward air", "AttackAirB": "Back air", "AttackAirHi": "Up air", "AttackAirLw": "Down air",
	"CatchAttack": "Pummel", "ThrowF": "Forward throw", "ThrowB": "Back throw", "ThrowHi": "Up throw", "ThrowLw": "Down throw",
	"DownAttackU": "Get-up attack, face up", "DownAttackD": "Get-up attack, face down", "SlipAttack": "Trip attack",
	"CliffAttackQuick": "Ledge attack", "CliffAttackSlow": "Ledge attack, over 100%",
}

var (
	specialMove  = regexp.MustCompile(`^Special(Air)?(N|S|Hi|Lw)`)
	specialNames = map[string]string{"N": "Neutral special", "S": "Side special", "Hi": "Up special", "Lw": "Down special"}
)

// MoveName is what players call the move of a sub action.
func MoveName(sub string) string {
	if n := moveNames[sub]; n != "" {
		return n
	}
	if m := specialMove.FindStringSubmatch(sub); m != nil {
		if m[1] != "" {
			return specialNames[m[2]] + ", air"
		}
		return specialNames[m[2]]
	}
	if strings.HasPrefix(sub, "FinalAir") {
		return "Final Smash, air"
	}
	if strings.HasPrefix(sub, "Final") {
		return "Final Smash"
	}
	return sub
}

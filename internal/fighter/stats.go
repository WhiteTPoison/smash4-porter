package fighter

import (
	"smash4-porter/internal/game"
	"smash4-porter/internal/sm4"
)

// Fighters in the order of their ids.
var ids = []string{"miifighter", "miiswordsman", "miigunner", "mario", "donkey", "link", "samus", "yoshi", "kirby", "fox", "pikachu",
	"luigi", "captain", "ness", "peach", "koopa", "zelda", "sheik", "marth", "gamewatch", "ganon", "falco", "wario", "metaknight", "pit",
	"szerosuit", "pikmin", "diddy", "dedede", "ike", "lucario", "robot", "toonlink", "lizardon", "sonic", "purin", "mariod", "lucina",
	"pitb", "rosetta", "wiifit", "littlemac", "murabito", "palutena", "reflet", "duckhunt", "koopajr", "shulk", "gekkouga", "pacman",
	"rockman", "mewtwo", "ryu", "lucas", "roy", "cloud", "bayonetta", "kamui"}

// stats is the fighter's row of fighter_param.bin.
func stats(g *game.Game, name string) []float64 {
	d, err := g.Read("param/fighter/fighter_param.bin")
	if err != nil {
		return nil
	}
	groups, err := sm4.Params(d)
	if err != nil || len(groups) == 0 {
		return nil
	}
	for id, n := range ids {
		if n != name {
			continue
		}
		for _, row := range groups[0] {
			if len(row) > 120 && int(row[0]) == id {
				return row
			}
		}
	}
	return nil
}

// body is where the fighter can be hit and how far it reaches for a ledge.
func body(g *game.Game, name string) (hurt, ledge [][]float64) {
	d, err := g.Read("param/fighter/fighter_param_vl_" + name + ".bin")
	if err != nil {
		return nil, nil
	}
	groups, err := sm4.Params(d)
	if err != nil || len(groups) < 7 || len(groups[4]) == 0 || len(groups[4][0]) != 12 {
		return nil, nil
	}
	return groups[4], groups[6]
}

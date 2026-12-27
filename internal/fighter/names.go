package fighter

import "strings"

// The names the files of both games use, for the characters that go by another one in English.
var called = map[string]string{
	"captain": "Captain Falcon", "dedede": "King Dedede", "diddy": "Diddy Kong", "donkey": "Donkey Kong",
	"duckhunt": "Duck Hunt", "gamewatch": "Mr. Game & Watch", "ganon": "Ganondorf", "gekkouga": "Greninja",
	"gkoopa": "Giga Bowser", "kamui": "Corrin", "koopa": "Bowser", "koopag": "Giga Bowser", "koopajr": "Bowser Jr.",
	"littlemac": "Little Mac", "littlemacg": "Giga Mac", "lizardon": "Charizard", "lizardonm": "Mega Charizard X",
	"lucariom": "Mega Lucario", "mariod": "Dr. Mario", "metaknight": "Meta Knight", "mewtwom": "Mega Mewtwo Y",
	"miienemyf": "Mii Brawler (enemy)", "miienemyg": "Mii Gunner (enemy)", "miienemys": "Mii Swordfighter (enemy)",
	"miifighter": "Mii Brawler", "miigunner": "Mii Gunner", "miiswordsman": "Mii Swordfighter",
	"murabito": "Villager", "pacman": "Pac-Man", "pikmin": "Olimar", "pitb": "Dark Pit",
	"pokefushigisou": "Ivysaur", "pokelizardon": "Charizard", "poketrainer": "Pokemon Trainer", "pokezenigame": "Squirtle",
	"popo": "Ice Climbers", "purin": "Jigglypuff", "reflet": "Robin", "robot": "R.O.B.", "rockman": "Mega Man",
	"rosetta": "Rosalina", "szerosuit": "Zero Suit Samus", "toonlink": "Toon Link", "warioman": "Wario-Man",
	"wiifit": "Wii Fit Trainer",
}

// FullName is the English name of a character, from the name its files have.
func FullName(file string) string {
	if s := called[strings.ToLower(file)]; s != "" {
		return s
	}
	if file == "" {
		return ""
	}
	return strings.ToUpper(file[:1]) + file[1:]
}

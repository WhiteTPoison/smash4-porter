package fighter

type set = map[int][]string

type hint struct {
	groups map[int]set
	start  map[int]int
	hide   []string // ? matches any one letter, * any number
	only   map[string]string
}

const smashes = "AttackS4,AttackHi4,AttackLw4"

var known = map[string]hint{
	"diddy":     {groups: map[int]set{0: {0: {"Barreljet"}}}, start: map[int]int{0: 1}, only: map[string]string{"Diddy_Gun": "SpecialN,SpecialAirN"}},
	"duckhunt":  {groups: map[int]set{0: {0: {"toji"}, 1: {"wing"}}}},
	"falco":     {groups: map[int]set{0: {1: {"falco_blaster"}}}},
	"fox":       {groups: map[int]set{0: {1: {"fox_blaster"}}}},
	"gamewatch": {hide: []string{"BucketM", "Oil*", "PanM", "?HammerM", "AlarmM", "KeyM", "ChairM", "BlockM", "FlagM", "HelmetM", "SparkyM", "Diver*", "HeadBM", "?Zzz*", "Maru*", "BallM", "?handHold_", "?handOpen_", "NoseM2"}},
	"ike":       {groups: map[int]set{0: {0: {"ike_sword"}}}},
	"koopag":    {groups: map[int]set{0: {0: {"MainBody"}, 1: {"ShellModel"}}}},
	"koopajr": {groups: map[int]set{2: {1: {"Koopajr_tongue"}, 2: {"Koopajr_drill_l", "Koopajr_drill_r"}, 3: {"Koopajr_fork_l", "Koopajr_fork_r"},
		4: {"Koopajr_glove_l", "Koopajr_glove_r"}, 5: {"Koopajr_ironball_l", "Koopajr_ironball_r"}, 6: {"Koopajr_saw"}},
		3: {0: {"Koopajr_hand_l"}, 1: {"Koopajr_hold_l"}}, 4: {0: {"Koopajr_hand_r"}, 1: {"Koopajr_hold_r"}}},
		hide: []string{"Koopajr_index_*", "Koopajr_unfold_*"}, only: map[string]string{"Koopajr_cannon": "SpecialN,SpecialAirN"}},
	"link":         {groups: map[int]set{0: {0: {"link_ken"}, 1: {"link_kenb", "link_sayatuka"}}, 1: {0: {"link_tate"}, 1: {"link_tateb"}}}},
	"toonlink":     {groups: map[int]set{0: {0: {"KenM", "KenEdgeM"}, 1: {"KenMb"}}, 1: {0: {"TateM"}, 1: {"TateMb"}}}},
	"littlemac":    {hide: []string{"Littlemac_Swet"}},
	"lucina":       {groups: map[int]set{0: {0: {"handFalchion"}, 1: {"waistFalchion"}}}},
	"marth":        {groups: map[int]set{0: {0: {"WeaponbladeM", "WeapongripM"}, 1: {"tsuka"}}}},
	"miiswordsman": {groups: map[int]set{0: {0: {"MiiS_Sword"}}}},
	"murabito": {groups: map[int]set{0: {2: {"murabito_scoop"}, 3: {"murabito_axe"}, 4: {"murabito_splinkling"}, 5: {"murabito_woodenstick"},
		6: {"murabito_turnip_1"}, 7: {"murabito_turnip_2"}, 8: {"murabito_turnip_3"}}},
		hide: []string{"murabito_finger_l"}, only: map[string]string{"murabito_shovel": "AttackLw4", "murabito_glove_l": "Attack11,Attack12,Attack13,Attack100", "murabito_glove_r": "Attack11,Attack12,Attack13,Attack100"}},
	"ness":    {only: map[string]string{"NormalBatM": "AttackS4"}},
	"pacman":  {hide: []string{"Aaka*", "Aosuke*", "Guzuta*", "Pinkey*", "PizaM", "Finalpowere*", "board*", "Ijike*"}},
	"peach":   {groups: map[int]set{1: {0: {"CrownM"}, 1: {"CrownBM"}}}, hide: []string{"RacketM", "ClubM"}, only: map[string]string{"PanM": "AttackS4"}},
	"pikachu": {hide: []string{"CameraHit"}},
	"pit":     {groups: map[int]set{0: {3: {"pit_Arm"}}}, hide: []string{"pit_WpnNagiRM", "pit_WeaponLM"}, only: map[string]string{"pit_LBit": "SpecialLw,SpecialAirLw", "pit_RBit": "SpecialLw,SpecialAirLw", "pit_YumiRM": "SpecialN,SpecialAirN"}},
	"pitb":    {groups: map[int]set{0: {3: {"pit_Arm"}}}, hide: []string{"pit_WpnNagiRM", "pit_WeaponLM", "pit_Final"}, only: map[string]string{"pit_LBit": "SpecialLw,SpecialAirLw", "pit_RBit": "SpecialLw,SpecialAirLw", "pit_YumiRM": "SpecialN,SpecialAirN"}},
	"reflet":  {hide: nil, only: map[string]string{"thunderswordM": smashes, "bronzeswordM": "!" + smashes}},
	"rockman": {hide: []string{"rockman_buster_*", "rockman_spark_*"}},
	"samus":   {only: map[string]string{"samus_ball": "SpecialLw,SpecialAirLw"}},
	"shulk":   {groups: map[int]set{0: {0: {"monadhand"}, 1: {"monadbehind"}}}, start: map[int]int{0: 1}, hide: []string{"FlatHood"}},
	"sonic":   {hide: []string{"sonic_RingM", "sonic_sphereM"}},
	"yoshi":   {groups: map[int]set{0: {0: {"yoshi_body"}, 1: {"TamagoM"}}}},
}

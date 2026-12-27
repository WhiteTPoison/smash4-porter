<img src="assets/logo.png" width="96" alt="">

# Smash 4 Porter

Converts a Smash 4 (Wii U) character onto a Brawl character: model, textures, costumes, animations, hitboxes, hurtboxes, throws, stats, and basic projectiles. Each costume is also saved as a .blend file. Runs on Windows, Mac, and Linux.

![Robin replacing Marth in Project+](docs/robin.gif)

There is nothing to install. Unpack the download and run it. Settings are kept in a `data` folder next to the program, so the whole folder can be moved or deleted.

The amd64 downloads are for Intel and AMD processors, and arm64 is for ARM ones. On a Mac, take arm64 if it has an M1 or newer and amd64 if it has an Intel processor. Most Linux PCs need amd64.

On a Mac the executable isn't signed by a registered developer, so the first time you have to right click it and choose Open. If the Mac still refuses, allow it under System Settings, Privacy & Security.

On Linux it needs the X11 libraries most desktops already have. On Debian and Ubuntu: `sudo apt install libx11-6 libxft2 libxss1 libfontconfig1`.

You need your own dumps of both games. No game files are included here.

- Smash 4: a .wua, or the extracted `content` folder with the update installed over it.
- Brawl: the `fighter` folder of the disc. In Dolphin, right click the game, Properties, Filesystem, and extract `fighter`.
- To port onto a mod like Project+, its `pf/fighter` folder as well.

## Using it

1. File > Open Smash 4 dump.
2. File > Open Brawl fighter folder.
3. For a mod, File > Open mod's fighter folder. Mods only have the files they change, so the rest is taken from the disc's.
4. Pick a character on the left, and the one it replaces in the box at the bottom right.
5. Convert and pick an output folder. Each conversion gets a folder of its own in there, like `Little Mac on Marth`.

Drag a preview to rotate it, right drag to pan, and use the wheel to zoom. The Costume box switches both views.

![Switching costumes in the preview](docs/costumes.gif)

The left view shows the model roughly the way Smash 4 draws it, with the lights and reflections of Battlefield read from your dump. The right view shows the converted files the way Brawl draws them, with Brawl's Battlefield lights. Use it to see what a character will look like before putting it in the game.

Some characters have spare meshes that switch during a move, like Duck Hunt's folded and open wings. The game's files only number these switches, so the code guesses which mesh is which. If something shows at the wrong time, change it under Meshes. The change is remembered for that character.

## Putting it in the game

The converted files have the same names as the originals and go over them:

- Project+: `Project+/pf/fighter/marth` on the SD card.
- Brawl with a file patch code: `private/wii/app/RSBE/pf/fighter/marth` on the SD card.

`notes.txt` in the output folder lists what is left to do by hand for that character, with the sub actions it is about. It also says which Smash 4 costume went into which slot.

The `pictures` folder has the portraits, battle portraits, and stock icons in the sizes Brawl uses, ready to import with BrawlCrate or BrawlInstaller. The `sounds` folder has the moves, voice, and crowd chant as .wav files.

All costumes are converted, whichever one is showing. If the Brawl character has fewer slots, the rest are saved in a folder called `more costumes`.

![A conversion running](docs/converting.gif)

![All eight Bowser Jr. costumes in the game](docs/bowserjr.png)

## Which character to replace

The fighter's module isn't changed, so whatever it does in code stays. Marth and Mario are good ones to start with. These need more work afterwards:

- Characters with extra jumps or gliding keep those.
- Characters that transform or come in pairs, like Zelda and Sheik or the Ice Climbers, still do.

## Changing moves

![The Moves window](docs/moves.png)

Moves lists every attack, throw, and special that hits, with the numbers it will have in Brawl and its sub action. Pick a hitbox and type new ones below. To change several at once, select them with Ctrl or Shift. A star marks the moves you changed. The changes are remembered for that character and go in when you convert.

- An angle of 361 is the Sakurai angle.
- The first frame is the first one that hits, like in frame data. The timer in the moveset file is one less.
- Hitboxes that come out together share their first frame, and the ones that end together share their last. For smash attacks, the frames count from when the charge is let go.
- The frames of throws and rapid jabs can't be changed here.
- You can't add hitboxes to a move that has none, or change what else a move does. Open the converted `Fit<Name>.pac` in PSA Compressor or another moveset editor for that.

## The skeleton

The converted model has a skeleton in the style of Brawl's. The bones have Brawl's names (`L1stNa` instead of `LIndex1N`), the fingers hang from the hand, and the body, arms, legs, and fingers point the way they do on Brawl's own characters. The animations, hitboxes, and hurtboxes are turned to match.

## Using Brawl animations

Any animation can come from a Brawl character instead. Select it in the list and pick the character in the box above the Brawl view. It uses that character's animation of the same name, and the second box changes it to another one. To change several at once, select them with Ctrl or Shift first. Pick Smash 4 to go back.

The box lists the same characters as the one at the bottom right. A star marks the animations you changed. The choices are remembered for that character and go in when you convert.

The animation is fitted to the model: steps get longer or shorter with the legs and the feet stay on the ground. Capes, skirts, and hair use the movement of the nearest one the Brawl character has, and hang still if it has none. The face is the character's normal one.

Hitboxes still come out on the frames of the Smash 4 move, so an attack may need its frames changed under Moves.

## Trimming the animations yourself

Smash 4 has a key on every frame, which is more than Brawl has room for. The converter normally drops the keys that make the least difference until the file fits.

Tick "Keep all keyframes" next to Convert to skip that and do it by hand. The motion file then has a key on every frame for everything that moves, and you can edit it in BrawlCrate. Most characters end up well over the limit, and the game won't load them until enough keys are gone. `notes.txt` says how much has to go and lists the size of each animation.

BrawlCrate uses up to three times the room for each key in an animation you change, so check the size of the file after saving. Hair, capes, and fingers are good places to start.

## Blender files

The `blender` folder has one .blend for each costume, with the converted model, its bones, weights, and textures. Bone, mesh, and material names are the same as in the converted files, so the model can be edited and exported to use in BrawlCrate. They open in Blender 2.93 and newer.

- Y is up, like in Brawl, so the character lies on its back in Blender. Leave it that way when you export.
- Switch the viewport to Material Preview to see the textures.
- Faces and props that start out invisible are hidden. Their `visibility_bone` property names the bone that shows them in the game.
- Animations aren't in there, they are in the motion file.

## What is left of the original

The original character's model, textures, animations, props, effects, voice, and moves are all replaced or emptied. This is what you will still see of it in BrawlCrate:

- The file names, and a few names in the moveset file that the game looks up, such as `paramMarthSpecialN`.
- Physics settings, the numbers the computer player goes by, and the hitboxes of item swings.

The fighter's code is a separate file that isn't touched, and neither are the portraits, the name, and the announcer. Kirby's copy of the original isn't changed either.

## What only converts partly

- Projectiles fly with the right model and hitbox, but the path is an estimate because Smash 4 keeps it in code. They also disappear when the move ends, and don't stop at walls. Projectiles that are only an effect in Smash 4 become a plain ball.
- The up special gets a generic rise if Smash 4 moves the character in code instead of in the animation. The rise is made of momentum events, so its height can be changed in the moveset.
- Walk, run, jump, fall, weight, and landing lag are Smash 4's numbers, so the character falls faster than most of Brawl's cast. Extra jumps stay with characters that have them in Brawl.

## What doesn't convert

- Specials that need their own code, like counters, reflectors, traps, and command grabs. The animation plays and any hitboxes work.
- Specials with several parts. The move plays its first part, plus the next one that hits if the first doesn't.
- Final Smash. It plays the start of the Smash 4 one, with the hitboxes that part has.
- Sounds. The moves use hit and swing sounds that all of Brawl's characters share, and the voice is silent.
- The name, portraits, and announcer. The pictures are saved for you, but they still have to go into the menu files.

## Command line

    smash4porter <dump> list
    smash4porter <dump> convert [-allkeys] [-disc <fighter folder>] <character> <brawl character folder> <output folder>

- The character can be the name of its files or its English name, like `murabito` or `Villager`. `list` shows both.
- `-disc` is the disc's `fighter` folder. It is needed when the Brawl character comes from a mod.
- `-allkeys` is the same as ticking "Keep all keyframes".

## Building

You need Go 1.27.

    go build ./cmd/smash4porter

`build/package.sh` makes the same packages as the release page, for example `build/package.sh linux amd64`. GitHub builds all of them on every push to master and every pull request. A tag that starts with `v` also publishes a release, with the notes from CHANGELOG.md.

## Credits

Code this borrows from:

- [Smash Forge](https://github.com/jam1garner/Smash-Forge) by jam1garner and contributors. The Smash 4 preview follows the formulas in its character shader, and the lighting file and parameter names come from its source and labels. See `licenses/smash-forge.txt`.

References for the formats and for how the games draw things. None of their code is used here:

- [BrawlCrate](https://github.com/soopercool101/BrawlCrate) by soopercool101 and contributors, and BrawlBox by Kryal and BlackJax96 before them, for the model, texture, animation, archive, and attribute layouts.
- [Blender](https://www.blender.org), for the .blend format.
- [PSA2](https://github.com/a-r-t/psa2) by a-r-t, and Project Smash Attacks by Phantom Wings, for the moveset file and event ids.
- The OpenSA wiki by Dantarion, for the moveset layout.
- KingJigglypuff, for the fighter parameter labels in Smash Forge.
- [ZArchive](https://github.com/Exzap/ZArchive) by Exzap, for the .wua format.
- [Dolphin](https://github.com/dolphin-emu/dolphin), for how the Wii lights and blends work.
- [Cemu](https://github.com/cemu-project/Cemu) and its [graphic packs](https://github.com/cemu-project/cemu_graphic_packs), for how Smash 4 finishes a frame, and AMD's AddrLib for the texture tiling.
- [SmashWiki](https://www.ssbwiki.com), for screenshots of how both games look.

Libraries:

- [tk9.0](https://gitlab.com/cznic/tk9.0) by Jan Mercl and the other modernc.org packages it uses, for the window, and [Tcl/Tk](https://www.tcl-lang.org) underneath.
- [purego](https://github.com/ebitengine/purego) by the Ebitengine authors.
- [compress](https://github.com/klauspost/compress) by Klaus Post, for zstd.
- [imaging](https://github.com/disintegration/imaging) by Grigory Dryapak, and the golang.org/x packages by the Go authors.
- [rsrc](https://github.com/akavel/rsrc) by Mateusz Czaplinski, to put the icon in the Windows program.

Their licenses are in the `licenses` folder of every download.

Super Smash Bros. belongs to Nintendo. This is a fan project and has nothing to do with them.

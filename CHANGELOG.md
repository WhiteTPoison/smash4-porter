# Changelog

## Unreleased

- The skeleton now has Brawl's bone names and directions, so animations from Brawl characters work on the model.
- Animations can come from Brawl characters, fitted to the size of the converted one.
- The Moves window changes the damage, angle, knockback, size, effect and frames of the converted attacks.
- "Keep all keyframes" saves the animations without trimming them, to do it by hand in BrawlCrate.
- Specials that only hit in a later part, like Ike's up special, now play that part too.
- Fixed Ike's and Giga Mac's faces missing the mouth or eyelids.
- Fixed Mega Man's eyes, Fox's and Falco's eyepieces, and the dark lips of Peach, Palutena and Zero Suit Samus.

## 0.0.1

First release.

- Converts a Smash 4 character's model, textures, costumes, animations, hitboxes, hurtboxes, throws and stats onto a Brawl character.
- Replaces or empties what the original character had: props, effects, voice and moves.
- Basic projectiles for the specials that need one.
- Saves each costume as a .blend file.
- Previews of the Smash 4 model and the Brawl result, with every animation and costume.
- Windows, Mac and Linux.

Not all characters have been tested, so some may need fixing up. Sounds and menu art still have to be put in by hand, and Final Smashes only play their start.

Take amd64 for Intel and AMD processors, and arm64 for Macs with an M1 or newer and other ARM machines.

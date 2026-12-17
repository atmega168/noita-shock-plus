# Noita Shock Plus

Noita sends damage, fire and death to your PiShock or OpenShock, or both at once.

**Use at your own risk.** This controls a device that gives you electric shocks. Never wear it on the neck or chest, and don't use it if you have a heart condition, a pacemaker or another implanted device, epilepsy, or are pregnant. Keep a way to take it off within reach.

## Install

You need a PiShock with V3 firmware or an OpenShock device.

1. Unzip `noita_shock_plus` into Noita's `mods` folder. The folder must keep that name.
2. In Noita's Mods menu, allow unsafe mods and enable Noita Shock Plus. Unsafe mods have full access to your computer, so only enable ones you trust. This one needs it to start its program.
3. Start a new game once. This creates `config.json` in the mod folder.
4. Put your keys and shocker IDs in `config.json`. Changes apply right away.
5. In Mod Settings, switch on PiShock, OpenShock or both.

To check your keys, open a terminal in the mod folder and run `noita-shock-plus.exe -test` (on Linux `./noita-shock-plus-linux -test`). Every service that is set up gets one gentle vibration.

`noita-shock-plus.log` in the mod folder shows what was sent and why something was refused. It never contains keys.

**Without unsafe mods, or from the Steam Workshop:** everything works except starting the program. Download it from GitHub and start it yourself before you play. `config.json` is then next to the program.

**Linux:** the mod starts the Windows program inside Proton. If that does not work, switch off "Start the program with the game" and run `./noita-shock-plus-linux` instead. It finds the Proton save folder by itself.

Started by the mod, the program is hidden and quits together with Noita. Started by hand, it runs until you close its window.

## config.json

```json
"pishock":   { "api_key": "...", "shocker_ids": ["12345"], "share_codes": [] },
"openshock": { "api_token": "...", "shocker_ids": ["..."] }
```

Keys are only kept here, so they never show up on a stream. Don't share this file.

Outputs, limits and effects are normally set in Mod Settings. Switch off "Use the settings on this page" there to take them from `config.json` instead. These are only in the file:

- `fire`: timing of the fire effect, strength of its vibration, and `ignore_hits_below_ms` (damage this small counts as burn damage while you burn)
- `api_url`: for a self-hosted OpenShock server
- `noita_save`: the Noita save folder, if it is not found

## What it does

- **Hits:** the more health you lose, the longer the shock. The less you have left, the stronger. The strongest is the limit you set for each output.
- **Fire:** a 5% shock of 300 ms every 500 ms with vibration in between.
- **Death:** one shock at full strength.
- **Icons:** shown while a command that was accepted is running. Without unsafe mods the mod cannot check that, and shows what should be happening instead. "Preview" in Mod Settings keeps them visible while you set up your stream.
- **Vignette:** the edges of the screen turn white during a shock. Off by default.

## Emergency stop

**F8** stops everything, also while the game is paused. It stays off, even after a restart, until you press **Shift + F8** (wait two seconds after the last press). The key can be changed in Mod Settings. A message shows for a few seconds after every press, and at the start of a run that begins with shocks stopped.

- It only works while Noita has focus and responds. If Noita freezes or crashes, the program stops by itself within about a second.
- OpenShock cuts off a shock that is already running. PiShock has no command for that, so it runs to its end.

OpenShock allows 120 requests per minute. During a long burn the vibration stops after about 15 seconds and the fire shocks after about 35, so that hits and death still get through.

## Build

GitHub builds every push and pull request; the zips are attached to the run under Actions. Pushing a tag such as `v0.1.0` also publishes a release with both zips.

To build it yourself you need Go 1.24 and `zip`, then run `sh build.sh`. `mod/` is the Noita mod, `program/` the Go program, and `program/flags.go` describes how they talk to each other.

## Credits

Based on [Noita Shock Mod](https://github.com/caesarakalaeii/noita_shock_mod) by caesarakalaeii. Licensed under AGPL-3.0.

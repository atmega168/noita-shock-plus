# Noita Shock Plus

Noita sends damage, fire and death to your PiShock or OpenShock devices through [ShockBridge](https://github.com/atmega168/ShockBridge).

**Use at your own risk.** This controls a device that gives you electric shocks. Wear it on the arm or thigh, never on the neck or chest, and don't use it if you have a heart condition, a pacemaker or another implanted device, epilepsy, or are pregnant. Keep a way to take it off within reach.

## How it works

The mod talks to ShockBridge, a separate app that runs next to the game. ShockBridge holds your PiShock and OpenShock accounts, your devices and their limits, and plays the shocks. The mod only says what happened in the game.

Your keys stay in ShockBridge and never touch the mod folder, so they never show up on a stream.

## Install

1. Download ShockBridge from its [releases page](https://github.com/atmega168/ShockBridge/releases) and set it up: add your account and your devices with their limits, then arm the devices. Devices start disarmed; the command-line version arms them at start with `-arm all` (or `-arm 1,2`). See the ShockBridge README.
2. In ShockBridge, put the devices you want to use in a group named `all`, or note their numbers.
3. Download `noita_shock_plus.zip` from the [releases page](https://github.com/atmega168/noita-shock-plus/releases) and unzip it into Noita's `mods` folder. The folder must keep the name `noita_shock_plus`.
4. In Noita's Mods menu, allow unsafe mods and enable Noita Shock Plus. Unsafe mods have full access to your computer, so only enable ones you trust. This one needs it for its connection to ShockBridge.
5. In Mod Settings, under ShockBridge, check the device group or device numbers.

Start ShockBridge before the game, or any time during it. The mod connects on its own and shows "Connected to ShockBridge" at the top of the screen. It reconnects by itself if ShockBridge is closed and opened again.

Noita Shock Plus is not on the Steam Workshop. Workshop mods cannot open network connections.

**Linux:** Noita runs in Proton, ShockBridge runs natively. They reach each other on `127.0.0.1` without extra setup.

## What it does

- **Hits:** the more health you lose, the longer the shock. The less you have left, the stronger. "Strongest hit" is a percent of each device's limit in ShockBridge.
- **Fire:** a weak 300 ms shock every 500 ms with vibration in between, while you burn.
- **Death:** one shock at the strongest hit strength.
- **Icons:** shown while ShockBridge plays one of the mod's cues. "Preview" in Mod Settings keeps them visible while you set up your stream.
- **Vignette:** the edges of the screen turn white during a shock. Off by default.

ShockBridge applies each device's limits and dose budget on top of this. If a shock is shorter or weaker than expected, the ShockBridge log says why.

### Cue slots

The mod writes its cues into three ShockBridge cue slots: hits in the first slot (1 by default), fire in the next, death in the one after. To play your own cue instead, load it into that slot in ShockBridge and lock the slot. The mod then plays your cue: hits stretch one cycle of it to the length of the hit and scale it by the hit's strength, fire repeats it while you burn.

## Emergency stop

**F8** stops every cue on every device, also while the game is paused. Shocks stay off, even after a restart, until you press **Shift + F8** (wait two seconds after the last press). The key can be changed in Mod Settings. A message shows for a few seconds after every press, and at the start of a run that begins with shocks stopped.

ShockBridge has its own Stop all hotkey that works outside the game.

If Noita freezes, crashes or closes, ShockBridge stops the mod's cues within about a second.

## Mod Settings

| Setting | Does |
| --- | --- |
| Address | Where ShockBridge listens, `ws://127.0.0.1:47170` by default |
| Devices | A ShockBridge device group name, or device numbers such as `1,2` |
| First cue slot | The first of the three slots the mod uses |
| Strongest hit | Percent of each device's limit, reached at very low health and on death |
| Hits and death | Shock, vibrate or beep |
| Shortest hit / Longest hit | Hit length range. OpenShock over the internet needs at least 300 ms |
| Pause after a hit | Hits during the pause merge into one |
| Fire effect, Death shock | Switch each effect on or off, with its strength or length |

## Build

GitHub builds every push and pull request; the zip is attached to the run under Actions. Pushing a tag such as `v0.2.0` also publishes a release.

The mod connects with [pollnet](https://github.com/probable-basilisk/pollnet) (MIT licence). GitHub builds `pollnet.dll` for 32-bit Windows from a pinned pollnet commit. To build the zip yourself, put that DLL at `vendor/pollnet.dll` (or set `POLLNET_DLL`) and run `sh build.sh`. `luajit test/bridge_test.lua` tests the connection code.

| Path | Does |
| --- | --- |
| `mod/init.lua` | Watches the player, sends hits, fire and death, draws icons and messages |
| `mod/settings.lua` | Mod Settings page |
| `mod/files/bridge.lua` | ShockBridge connection: requests, replies, playback events, keepalive, reconnect |
| `mod/files/pollnet.lua` | LuaJIT binding for pollnet's WebSocket client |

## Credits

Based on [Noita Shock Mod](https://github.com/caesarakalaeii/noita_shock_mod) by caesarakalaeii. Licensed under AGPL-3.0. pollnet by probable-basilisk, MIT licence, see `files/pollnet-LICENSE.txt`.

# Noita Shock Plus

Noita sends damage, fire and death to your PiShock or OpenShock, or both at once.

**Use at your own risk.** This controls a device that gives you electric shocks. Never wear it on the neck or chest, and don't use it if you have a heart condition, a pacemaker or another implanted device, epilepsy, or are pregnant. Keep a way to take it off within reach.

## Install

You need a PiShock or an OpenShock device.

1. Install the mod: subscribe on the Steam Workshop, or unzip `noita_shock_plus.zip` from the [releases page](https://github.com/atmega168/noita-shock-plus/releases) into Noita's `mods` folder (the folder must keep the name `noita_shock_plus`). Enable it in Noita's Mods menu. It needs no unsafe mods.
2. Download the program for your system from the same releases page (`noita-shock-plus-windows.zip` or `noita-shock-plus-linux.zip`), unzip it anywhere and start it.
3. In the program's window:
   - **PiShock:** enter your username and API key (both on the Account page of pishock.com). Create a share code for each shocker on pishock.com, enter it and press **Add device**.
   - **OpenShock:** enter an API token and press **Find devices**.

   Select the devices to use and press **Save**. **Test with a vibration** sends one gentle vibration to every selected device.
4. Start Noita. In Mod Settings, switch on PiShock, OpenShock or both.

Start the program before you play, or any time during a run. It finds Noita's save folder by itself, also inside Proton on Linux, and runs until you close its window. The window shows whether the game is running and what was sent.

Every selected device gets every hit, fire shock and death shock. Strength and timing come from Mod Settings.

The PiShock API key and the OpenShock token are kept in the system keyring (Windows Credential Manager, the macOS Keychain, or the Secret Service on Linux). Everything else is in `config.json` next to the program, which also writes `noita-shock-plus.log` there. Neither file contains keys. Keys from an older `config.json` move to the keyring when the program starts. Keep the window off your stream while a key is on screen.

PiShock is controlled through its [legacy API](https://docs.pishock.com/pishock/api-documentation/pishock-legacy-api-documentation.html), which takes whole seconds: every PiShock command lasts at least 1 second, and the fire effect slows down to fit.

The window needs WebView2 on Windows (part of Windows 10 and 11) and GTK 4 with WebKitGTK 6.0 on Linux. `-nogui` runs the program without its window, for example on a Linux machine without a desktop.

## config.json

The window covers accounts and devices, everything else is in Mod Settings. Switch off "Use the settings on this page" there to take outputs, limits and effects from `config.json` instead. These are only in the file:

- `fire`: timing of the fire effect, strength of its vibration, and `ignore_hits_below_ms` (damage this small counts as burn damage while you burn)
- `api_url`: for a self-hosted server (the OpenShock one is also in the window)
- `noita_save`: the Noita save folder, if it is not found

## What it does

- **Hits:** the more health you lose, the longer the shock. The less you have left, the stronger. The strongest is the limit you set for each output.
- **Fire:** a 5% shock of 300 ms every 500 ms with vibration in between.
- **Death:** one shock at full strength.
- **Icons:** show what the program should be doing. "Preview" in Mod Settings keeps them visible while you set up your stream.
- **Vignette:** the edges of the screen turn white during a shock. Off by default.

## Emergency stop

**F8** stops everything, also while the game is paused. It stays off, even after a restart, until you press **Shift + F8** (wait two seconds after the last press). The key can be changed in Mod Settings. A message shows for a few seconds after every press, and at the start of a run that begins with shocks stopped.

- It only works while Noita has focus and responds. If Noita freezes or crashes, the program stops by itself within about a second.
- OpenShock cuts off a shock that is already running. PiShock has no command for that, so it runs to its end.

OpenShock allows 120 requests per minute. During a long burn the vibration stops after about 15 seconds and the fire shocks after about 35, so that hits and death still get through.

## Build

GitHub builds every push and pull request; the zips are attached to the run under Actions. Pushing a tag such as `v0.1.0` also publishes a release with the mod zip and both programs.

To build it yourself you need Go 1.26 and `zip`, then run `sh build.sh`. The Linux program needs cgo with the GTK 4 and WebKitGTK 6.0 headers (see `.github/workflows/build.yml`); `LINUX_TAGS=purego` builds it without cgo, `LINUX_TAGS=nogui` without the window. `mod/` is the Noita mod, `program/` the Go program (`window.go` and `frontend/index.html` are the window), and `program/flags.go` describes how they talk to each other.

## Credits

Based on [Noita Shock Mod](https://github.com/caesarakalaeii/noita_shock_mod) by caesarakalaeii. Licensed under AGPL-3.0. The window uses [Wails](https://wails.io) (MIT).

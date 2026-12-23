# Noita Shock Plus & Notia Shock Bridge

A Noita mod that shocks you when you take damage, catch fire or die. It works with PiShock & Opensock. It supports both API and Serial control. You can use A OpenShock & PiShock account at the same time. Control as many devices you wish under the account.

**Use at your own risk.** This controls a device that gives you electric shocks. Never wear it on your neck or chest. Don't use it if you have a heart condition, a pacemaker or another implanted device, or epilepsy, or if you are pregnant. This list is not exaustive, it is recomended to consult a doctor before using such equipment. Make sure you can take it off quickly. 

## How it works

There are two parts:

- **The mod** runs inside Noita and notes when you take damage, burn or die.
- **The bridge** is a small program that runs next to the game. It picks up those events and sends the commands to your devices.

Why is it Seperate?

2. **The mod can be on the Steam Workshop.** Talking to the internet from a Noita mod needs unsafe mods turned on, which Workshop mods can't use. This mod only sets flags in your Noita save folder, and the bridge reads them.

1. **The game doesn't lock up.** Sending commands to several APIs takes time. If the mod did it, Noita could freeze while it waited for each one to answer. The bridge does the waiting instead.

## 1. Install the mod

**From the Steam Workshop:** Haha - not published yet but soon.

**By hand:**

1. Download the mod zip from the [releases page](https://github.com/atmega168/noita-shock-plus/releases).
2. Unzip it into the `mods` folder of your Noita install. In Steam, right-click Noita, then **Manage > Browse local files** to find it. Keep the folder name `noita_shock_plus`.

Then start Noita, open **Mods** and enable **Noita Shock Plus**.

## 2. Get the bridge

### Option A: Download the exe

Download the bridge from the [releases page](https://github.com/atmega168/noita-shock-plus/releases) and put it in any folder. You don't need to install anything else. Windows may warn you that it doesn't recognize the program. If you'd rather not run the exe, use option B.

### Option B: run the script with Node.js

1. Install [Node.js](https://nodejs.org) 22.12 or newer.
2. Download this repository and open a terminal in the folder with `bridge.js`.
3. Install the dependencies and start it:

   ```
   npm install
   node bridge.js
   ```

## 3. Set up the bridge

1. Start the bridge once. It creates a config file and closes:

   ```
   %USERPROFILE%\AppData\LocalLow\NoitaShockBridge\config.json
   ```

2. Open that file in a text editor and fill in the sections for your devices. **Delete the `pishock` or `openshock` section if you don't use it**, or at least remove the example data.
3. Start the bridge again and leave it running while you play. To stop it, close its window or press **Ctrl + C**.

`config.json` contains your API keys, so don't share it or show it on stream.

### PiShock

```json
"pishock": {
  "api_key": "your-api-key",
  "share_codes": ["0882S3HP99"],
  "shocker_ids": ["39483"]
}
```

Your API key is on the Account page of [pishock.com](https://pishock.com). Use share codes, shocker IDs or both, but list each shocker only once.

### OpenShock

```json
"openshock": {
  "api_url": "https://api.openshock.app/",
  "api_key": "your-api-token",
  "shocker_ids": ["your-shocker-id"]
}
```

Create an API token on [openshock.app](https://openshock.app). Change `api_url` only if you use your own server.

### USB Instead of the Internet

With your shock hub plugged into your PC, the bridge can talk to it directly. Set `enabled` to `true` and `port` to the hub's COM port, which is listed in Device Manager under **Ports (COM & LPT)**.

```json
"pishock_serial": {
  "enabled": true,
  "port": "COM3",
  "shocker_ids": [39483]
},
"openshock_serial": {
  "enabled": true,
  "port": "COM4",
  "shockers": [{ "model": "caixianlin", "id": 12345 }]
}
```

- PiShock hubs need V3 firmware.
- For OpenShock, `id` is the shocker's RF ID (0 to 65535). If you edit a shocker in the OpenShock Dashobard you can find the RFID if you need it again. `model` is `caixianlin`, `petrainer`, `petrainer998dr`, `wellturnt330` or `d80`.
- Make sure no other programs are using the serial ports.
- Don't list the same shocker here and in the api sections, or it gets every command twice.

[!IMPORTANT]
**Limits set on your PiShock or OpenShock account don't apply over USB.** Only the levels in this file do.

### Shock levels

Levels go from 0 to 100. **Start low and work your way up.**

| Section | What it does | Settings |
|---|---|---|
| `damage_shock` | One shock per hit. The more of your total health it takes, the stronger the shock. | `minlevel`, `maxlevel` |
| `fire_shock` | Short shocks alternating with full vibration while you burn, for up to 2 minutes. | `level` |
| `death_shock` | Four short shocks, then a longer one at `maxlevel`. | `minlevel`, `maxlevel` |

[!TIP]
Pausing the game pauses shocking & patterns too. Also, if your game crashes, the bridge will stop outputs after 2 seconds.

## Command line options

| Option | What it does |
|---|---|
| `-c`, `--config` | Use a different config file |
| `-f`, `--flag-dir` | Use a different Noita flag folder |
| `-d`, `--debug` | Show detailed timing for every command |
| `-h`, `--help` | Show all options |

## If nothing happens

- Check that the bridge window is open and says `baseline: ... existing flags ignored`. If it doesn't, the bridge can't find Noita's flag folder. Check `flag_dir` in the config.
- Check that the mod is enabled in Noita's **Mods** menu.
- Look for errors in the bridge console window. Starting it in debug mode, `-d`, shows more.

## Modifying Paterns & Events

None of the action decisions are made in the Noita mod. Everything is in the bridge. You can edit the bridge app and run your own version. Make your own paterns & add your own logic. You can also reach out to me for requested changes or features. 


## Credits

Thank you to [caesarakalaeii](https://github.com/caesarakalaeii) for the original idea and for [noita_shock_mod](https://github.com/caesarakalaeii/noita_shock_mod), which this is based on.

Thank you to [Fibi](https://www.twitch.tv/fibivt), [Koi](https://www.twitch.tv/cutelittlekoi_) and [Eshenna](https://www.twitch.tv/eshenna) for introducing me to Noita, PiShock and OpenShock. Without them I would not have been inspired or motivated to make this. Please check them out, they are wounderful people. 

## Contributing

Contributions are welcome:

1. Fork this repository.
2. Make your change on a new branch and test it.
3. Open a pull request that says what you changed and why.

For bigger changes, reach out first so we can talk it through.

## Reach out to me

Found a bug, need help or have an idea? Get in touch:

- **Discord:** perlx3

For bugs, include what the bridge printed with `-d` turned on. Remove your API keys, share codes and shocker IDs first.

## No warranty

This software is provided "as is", without warranty of any kind, express or implied, including but not limited to the warranties of merchantability, fitness for a particular purpose and noninfringement. It controls devices that deliver electric shocks. Bugs, network problems, wrong settings or hardware faults can cause shocks that are stronger, longer or more frequent than you expect, or that come at the wrong time.

You use it entirely at your own risk. To the fullest extent permitted by law, the authors and contributors are not liable for any injury, death, damage, loss or other claim arising from the software or its use. You are responsible for following your device's safety instructions, and for only using it on yourself or on adults who have agreed to it.

This project is not affiliated with or endorsed by PiShock, OpenShock or Nolla Games.

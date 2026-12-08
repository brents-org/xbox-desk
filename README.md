# xbox-desk

One monitor, a PC and an Xbox, no KVM. A small Windows tray app that, on a hotkey:

- **Ctrl+Alt+F9**: switches the monitor to the Xbox's input over DDC/CI, removes it from the
  Windows desktop so your windows move to your other displays, and wakes the Xbox.
- **Ctrl+Alt+F10**: puts the monitor back on the desktop, switches it to the PC's input and turns
  the Xbox off.

If the monitor is your only display, it stays on the desktop.

It is a single ~9 MB Go executable with no runtime to install, it idles at about 15 MB of RAM,
and it keeps itself up to date from this repository's releases.

## Install

Download the latest `xbox-desk-<version>.exe` from
[Releases](https://github.com/brents-org/xbox-desk/releases) and run it. It installs itself per
user, so it needs no admin rights:

- copies itself to `%LOCALAPPDATA%\Programs\xbox-desk`
- starts at every logon (the per-user `Run` key)
- appears in Settings > Apps, where you can uninstall it

Then right-click the tray icon and choose **Sign in to Xbox...**. Your browser opens a Microsoft
sign-in; use the account your Xbox is signed in to.

On the Xbox, set **Settings > General > Power options** to **Sleep** and turn on **Settings >
Devices & connections > Remote features > Enable remote features**. A console that is fully off
cannot be woken over the network.

## How it works

- **Monitor**: Windows' DDC/CI API (`dxva2.dll`) wakes the monitor whose EDID model id matches
  `monitor.modelId` (VCP code `0xD6`, power mode) and writes VCP code `0x60` (input source),
  retrying while the monitor's DDC/CI bus is busy and re-sending until it reports the new input.
  A monitor in standby on the Xbox's input may not answer DDC/CI at all; switching back to the PC
  then wakes the Xbox so the monitor wakes on its signal, switches it, and turns the Xbox off. Input values are vendor-specific; common
  ones are `15` DisplayPort 1, `16` DisplayPort 2, `17` HDMI 1 and `18` HDMI 2. Some monitors use
  others, and most do not report their current input, so try values until one switches.
- **Xbox**: the same Xbox Live remote-management API the Xbox app uses. The Microsoft sign-in
  goes through MSAL with the `XboxLive.signin` and `XboxLive.offline_access` scopes, and is
  exchanged for an Xbox user token and then an XSTS token. Power commands go to
  `xccs.xboxlive.com`. The token cache is encrypted with DPAPI for your Windows account.
- **Updates**: about a minute after start and every four hours, it reads this repository's latest
  release. When the release is newer, it downloads `xbox-desk-<version>.exe`, checks it against
  `SHA256SUMS.txt` from the same release, swaps it in place of the running exe and restarts.

## Settings

Everything lives in `%LOCALAPPDATA%\XboxDesk`: the log, the encrypted token cache, and an
optional `settings.json`. Values you leave out keep their defaults:

```json
{
  "monitor": { "modelId": "SAM71DC", "consoleInput": 17, "pcInput": 15 },
  "hotkeys": { "console": "Ctrl+Alt+F9", "pc": "Ctrl+Alt+F10" },
  "xbox": { "consoleId": "" },
  "updates": { "checkEvery": "4h", "firstCheckAfter": "1m" },
  "errors": { "command": [], "repeatAfter": "24h" }
}
```

- `monitor.modelId` is the three-letter vendor code plus product code from the monitor's
  hardware id (Device Manager > Monitors > Details > Hardware Ids, for example `MONITOR\SAM71DC`).
- `xbox.consoleId` picks a console when the account has more than one; empty uses the first.
- `errors.command` is an optional program plus arguments to run when the app logs an error (a
  failed switch, update check or sign-in). It gets a plain-text report on stdin: the error, the
  version and the last lines of the log. The same error runs it at most once per
  `errors.repeatAfter`. "Not signed in" and a command the Xbox never received never run it: both
  need you, not a code change, and the tray already says what to do.
- Hotkeys are modifiers (`Ctrl`, `Alt`, `Shift`, `Win`) plus one key (`F1`-`F24`, `A`-`Z`, `0`-`9`).

Restart the app (tray > Exit, then run it from the Start menu or the install folder) after
editing. The tray menu's **Open settings and log folder** opens the folder.

## Audio

The Xbox's audio arrives at the monitor over HDMI. To hear it through the PC's speakers, run a
3.5 mm cable from the monitor's headphone jack to the PC's line-in (blue) and turn on **Sound >
Recording > Line In > Properties > Listen > Listen to this device**.

## Build

```sh
go test ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=1.2.3" -o xbox-desk.exe ./cmd/xbox-desk
```

`xbox-desk.exe --portable` runs without installing itself, for testing a build.

## License

MIT

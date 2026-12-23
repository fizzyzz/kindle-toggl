# Kindle Toggl

[Русский](README.ru.md) · [Download v0.4.4](https://github.com/fizzyzz/kindle-toggl/releases/tag/v0.4.4)

I built Kindle Toggl for my Paperwhite 2 so I could track reading time in Toggl Track without leaving the book. Open the reading toolbar and tap **Старт** (Start). Tap **Стоп** (Stop) to save the session with the book title as its description. If Wi-Fi is off, the plugin syncs later.

<p align="center"><img src="docs/main.png" width="31%" alt="Settings"> <img src="docs/history.png" width="31%" alt="Session history"> <img src="docs/statistics.png" width="31%" alt="Reading statistics"></p>

The Kindle interface and Mac setup app are in Russian. The screenshots use fictional data. This is an independent, experimental project.

## My setup

| Component | Configuration |
| --- | --- |
| Reader | Amazon Kindle Paperwhite 2 (PW2), stock reader in portrait, 758 × 1024 |
| Firmware | 5.12.2.2 |
| Jailbreak | [WinterBreak2](https://kindlemodding.org/jailbreaking/WinterBreak2/) · `jb.sh 2.6.0` |
| Launcher | [SH Integration](https://github.com/KindleModding/sh_integration) for launching shell scripts from the library, with FBInk |
| Plugin | 0.4.4, Linux ARMv7, Go 1.23.12 |
| Setup | macOS 12 or later, Apple Silicon or Intel |

I’ve only tested the plugin on my Paperwhite 2. I tuned the toolbar detection and touch handling for its screen. Your Kindle must already support launching `.sh` files from the library. Firmware and jailbreak tools are not included.

## First use

1. Create or choose a Toggl Track project named **Reading**. Get your own API token from your [Toggl profile](https://track.toggl.com/profile).
2. Download the release ZIP and extract it on the Mac. Connect the reader by USB. The setup app expects the volume at `/Volumes/Kindle`.
3. Copy the folder `Kindle/toggl-timer` to the root of the device. Copy the three files inside `Kindle/documents` into the existing documents folder. Keep your other books in place.
4. Run **Kindle Toggl.app** on the Mac. Paste your token, click **Проверить** (Verify), check the project and workspace, then **Сохранить на Kindle** (Save to Kindle). If Reading is missing, the app offers other active projects. The screen heading stays Reading. The app is ad hoc signed and has no Apple notarization. You can build it locally below.
5. Eject the device and unplug it. Open **Toggl Timer** once. Look for **Toggl ON**. Open **Toggl Settings** to check connectivity, then **Закрыть** (Close). Repeat the Timer step after a reboot.

## Reading

- Tap near the top of a book. The plugin looks for the native page controls before showing the button at the bottom left. A short tap starts or stops timing. Hold for 1–2 seconds and release to open settings without stopping the timer. A launcher shortcut may lose its Kindle collection membership when reindexed. Holding the button avoids launching that shortcut.
- Open the reading toolbar during a session. Elapsed time stays visible at the top while the **Стоп** (Stop) button is on screen. Closing the toolbar hides the indicator and keeps the timer running.
- If the button is missing, try three quick taps at the top center. Alternatively open **Toggl Start** in the library, then open a book within two minutes. Leaving the reader or entering sleep ends the session. **Toggl Timer** switches the plugin itself on or off.
- The plugin tries book metadata, then the filename, then the fallback entered on the Mac. Removing a book leaves its sessions intact.

## Sync and privacy

Only completed sessions are uploaded. **Saved** means stored locally. **Synced** means delivery succeeded. The queue retries when Wi-Fi returns while the device is awake. **Синхронизировать** requests an immediate check. The plugin checks for remote deletions of its sessions roughly every ten minutes when active and online. It does not import your older Toggl history.

**История** lists local sessions. Select rows and confirm to delete those sessions on Kindle and in Toggl. Unsent sessions are cancelled. **Проверка** indicates an uncertain upload that requires review in Toggl. **Статистика** summarizes the sessions on this reader.

The app sends credentials directly to Toggl over HTTPS. Pairing temporarily stores the token in plaintext in `toggl-timer/pair.json` on USB. On successful setup the plugin moves the configuration into `/var/local/kindle-toggl` and removes the USB copy. Local storage is unencrypted. Never share the device folder or commit pairing data. Rotate the token if exposed. People with access to project entries may see book titles, start times and durations. The plugin checks touch events and a small screen region in memory. It does not save screenshots or send book text to Toggl.

## Build and update

On macOS with Go 1.23.12 and Xcode Command Line Tools installed, run from the repository root:

```sh
(cd src && go test ./...)
./build.sh
```

The tests use a local HTTP server. The build outputs `dist/Kindle-Toggl-0.4.4.zip`. For an existing installation, close any active session and replace only `timer` and `launch.sh` inside the device's toggl-timer folder. Eject and launch **Toggl Settings** once. The older 0.2 string in the version marker is a pairing compatibility marker.

## Changes

- **0.4.4** keeps elapsed time visible while the reading toolbar is open. I removed the display timeout selector from Settings.
- **0.4.3** detects an already open or slowly rendered toolbar.
- **0.4.2** adds explicit page navigation and three timer display options.
- **0.4.1** keeps history local to this reader and removes the experimental project archive import.
- **0.4.0** introduced settings by long press and removed bulk deletion of all history.
- **0.3.x** added history, statistics, reconnect handling and the in-book button.

[Dependency notices](src/licenses) · [Public Mozilla CA bundle via curl](https://curl.se/docs/caextract.html) · [Toggl API](https://engineering.toggl.com/docs/tracking/)

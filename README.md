<p align="center">
  <img src="assets/icon.png" alt="IPCammer logo: a camera lens with a red recording dot" width="96" height="96">
</p>

<h1 align="center">IPCammer</h1>

<p align="center"><strong>English</strong> · <a href="README.es.md">Español</a></p>

<p align="center">
  Desktop viewer for <strong>Hikvision / Safire</strong> recorders (DVR and NVR) on Windows.<br>
  Import the QR codes exported by Hik-Connect, watch several cameras at once and review recordings, without an Android phone.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#usage">Usage</a> ·
  <a href="#how-it-connects-to-each-device">How it connects</a> ·
  <a href="#troubleshooting">Troubleshooting</a> ·
  <a href="#building-from-source">Build</a>
</p>

> **Status:** personal project in active use, **Windows 64-bit only**. Tested with Hikvision recorders of the DS-72xx series; Safire builds on Hikvision hardware and uses the same QR format, but has not been tested. Other brands are not supported. **The interface is in Spanish**; button names below are given as they appear on screen.

## What it does

- **Imports Hik-Connect / iVMS / Safire QR codes**: paste a screenshot (Ctrl+V), drag the image in or paste the QR text. It decrypts the address, user and password of each device.
- **Recorder list** stored on your PC, with the state of each one: what works (live, recordings) and, if something fails, why.
- **Live grid** of 1, 4, 9 or 16 channels. Only the sizes that make sense for the number of cameras are offered. The grid uses the low-quality substream to save bandwidth; double-click a channel to see it large in high quality.
- **Recordings** with a timeline that marks recorded spans in green. Zoom in with the mouse wheel down to 5 minutes, drag to pan and click to play. Buttons for previous/next day, previous/next recording and ±30 s.
- **Audio** from the channel you pick, if the camera records it.
- **Works with half-configured sites**: if a site only forwards the port in the QR (Hikvision's SDK port) and not the standard video port, it still connects through the SDK.

## Quick start

**Requirements**

- Windows 10 or 11, 64-bit.
- Microsoft Edge or Google Chrome. The app opens as its own window in one of them; if neither is found it uses the default browser.
- Network access to the recorder: on your local network, or over the Internet with its ports forwarded (see [How it connects](#how-it-connects-to-each-device)).

**Running it**

1. Lay out the files like this:

   ```text
   IPCammer/
   ├── ipcammer.exe
   ├── bin/
   │   ├── go2rtc.exe            # required
   │   ├── hiksdk.exe            # optional: devices that only expose the SDK port
   │   └── *.dll, HCNetSDKCom/   # Hikvision SDK, used by hiksdk.exe
   └── data/                     # created automatically
   ```

   Get `go2rtc.exe` from the [go2rtc releases](https://github.com/AlexxIT/go2rtc/releases) (file `go2rtc_win64.zip`; tested with v1.10.0). For `hiksdk.exe` and the DLLs, see [Building from source](#building-from-source).

2. Run `ipcammer.exe`. A window opens with the interface (served at `http://127.0.0.1:8090`), plus a console with the log. Closing the console stops the app and its helper processes.

3. Click **Importar QR** (Import QR) and paste the QR screenshot. Tick the devices you want and click **Añadir** (Add). Devices are added instantly; each one is then checked in the background (ports, credentials, channels) and shows as "Comprobando…" (checking) until it is ready.

## Usage

### Live

| Action | How |
|---|---|
| Change the grid size | Grid icons in the top bar |
| See more channels | ‹ › arrows (shown when there are more channels than tiles) |
| See a channel large, in high quality | Double-click it, or the ⤢ button on hover |
| Listen to a channel | Speaker button on hover (only one channel plays sound at a time) |
| Full screen | ⤢ button on the right of the bar |

### Recordings

| Action | How |
|---|---|
| Play from a moment | Click the timeline. Clicking a gap jumps to the next recording |
| Zoom in / out | Mouse wheel over the timeline (centered on the pointer), or the magnifier buttons |
| Pan the timeline | Drag with the mouse, or Shift + wheel |
| See what is at a point | Hover: shows the exact time and whether it was recorded |
| Change day | ‹ › next to the date, click the date to pick one, or **Hoy** (Today) |
| Jump between recordings | ⏮ ⏭ (previous/next recording) and −30 s / +30 s |
| Go to an exact time | Time box + **Ir** (Go) |

While playing, the timeline follows the playhead unless you have just moved or zoomed it yourself.

### Command line

```text
ipcammer.exe                       opens the interface at http://127.0.0.1:8090
ipcammer.exe -no-window            starts without opening the window
ipcammer.exe -addr 0.0.0.0:8090    reachable from other devices on your network (see Security)
```

If an instance is already running, starting it again just opens another window onto the existing one.

## How it connects to each device

A Hikvision recorder offers several protocols, each on its own port. From the Internet you can only reach the ports the site's router forwards, so each device can behave differently. The app checks this when a device is added (and with the ⟳ button) and picks on its own, separately for live view and recordings:

| Protocol | Default port | What the app uses it for |
|---|---|---|
| **RTSP** (standard) | 554 | Live view; also first choice for recordings |
| **HTTP / ISAPI** (Hikvision's API) | 80 | Finding which times have recordings |
| **Hikvision SDK** (private) | 8000; it is the port in the QR | Whatever the others can't provide: live, recordings or the recording search |

Each device's header shows, for example, `Directo · RTSP` (live) and `Grabaciones · SDK` (recordings): which way each feature goes.

```text
browser ── WebRTC/MSE ──▶ ipcammer.exe ──▶ go2rtc.exe ──RTSP──────────────▶ recorder
                               │               ▲
                               │               └── MPEG-TS ── hiksdk.exe ──SDK──▶ recorder
                               └── ISAPI / searches ──────────────────────────────▶ recorder
```

- **go2rtc** forwards the video to the browser without re-encoding it, and only while someone is watching.
- **hiksdk.exe** speaks the SDK and hands the video to go2rtc. It is a separate program so that an SDK crash cannot take the app down, and it only starts when a device needs it.
- RTSP recordings go through an internal proxy that asks the recorder for the exact time. Without it, Hikvision recorders start at the beginning of the file, which can be hours earlier.

<details>
<summary><strong>Technical details</strong></summary>

- **RTSP paths:** live at `/Streaming/Channels/{channel}01` (high) and `{channel}02` (low); recordings at `/Streaming/tracks/{channel}01?starttime=…&endtime=…`. Recorders ignore that `starttime` and only honor the time if the `PLAY` request carries `Range: clock=…`. go2rtc does not send that header, so `rtspproxy.go` adds it, along with the credentials.
- **SDK:** delivers MPEG-PS; `internal/psmux` repackages it as MPEG-TS without re-encoding. It also smooths timestamps when a recording jumps a gap, so the player does not stall.
- **Audio:** whatever the device sends is forwarded (usually G.711). Over RTSP it passes through as is; over the SDK, G.711 µ-law is converted to A-law with a fixed table, because go2rtc only understands A-law.
- **Channels:** over RTSP, channels 1 to 32 are probed. Over the SDK, each channel the recorder declares is opened and only those that deliver a picture are kept, because recorders also declare inputs with no camera.
- **SDK search:** uses `NET_DVR_FindFile_V30`, because older recorders reject V50.
</details>

## Security and privacy

- **Passwords are stored encrypted** in `data/cameras.json` with Windows DPAPI: only your Windows user, on this machine, can decrypt them. If you copy the folder to another PC you will have to type them again.
- **The interface has no password.** By default it only listens on `127.0.0.1`, so it is only reachable from this PC. With `-addr 0.0.0.0:8090`, anyone on your network can watch the cameras and decode the QR codes they paste; use it only on trusted networks.
- **Exported QR codes do not protect the credentials.** The "QR password" is encrypted with a fixed key that is the same on every device, so whoever has the QR has the user and password. Treat them like passwords.
- If a password is wrong, the check stops right away, so the recorder does not lock the account after failed attempts.

## Troubleshooting

<details>
<summary><strong>"Solo responde el puerto 8000 (SDK de Hikvision)…" (only port 8000 answers)</strong></summary>

That site's router only forwards the SDK port. Make sure `bin/hiksdk.exe` and its DLLs are in place: with them, the app uses the SDK. Without them, the alternative is to also forward port 554 (RTSP).
</details>

<details>
<summary><strong>A channel is black or shows "Sin imagen" (no picture)</strong></summary>

- The channel may have no camera connected. Many recorders then show a "NO VIDEO" screen.
- In the large view, try the **Baja** (low) quality: the browser may not decode high-quality H.265 on older PCs.
- Use **Reintentar** (Retry) or the ⟳ button in the header to check the device again.
</details>

<details>
<summary><strong>The recordings timeline shows no green marks</strong></summary>

If the device does not allow searching recordings (neither over HTTP nor the SDK), the timeline cannot know which times were recorded, but clicking still plays that time. On recorders that record on motion, clips last a few seconds: zoom in with the wheel to see them.
</details>

<details>
<summary><strong>"Usuario o contraseña incorrectos" (wrong user or password) or a locked account</strong></summary>

Fix the password with the device's pencil button. If the recorder locked the user after failed attempts, wait a few minutes (how long depends on the recorder) before checking again.
</details>

## Building from source

Requirements: Go 1.27 or later. The main program needs neither the Hikvision SDK nor a C compiler.

```powershell
go test ./...
go build -o ipcammer.exe .
```

`cmd/hiksdk` only builds with the `hiksdk` tag, so `go build ./...` and `go vet ./...` work on a fresh clone.

### `hiksdk.exe` (optional)

It needs the **Hikvision SDK**, which is not included in this repository because it is under Hikvision's own license, and a C++ compiler (mingw-w64) on the `PATH`.

1. Download the *Device Network SDK* for Windows 64-bit from Hikvision's support site and extract it; it must contain the `incEn` and `lib` folders.
2. Copy it into the Go wrapper:

   ```powershell
   .\third_party\go-hikvision-sdk\scripts\vendor-sdk.ps1 -Win64Sdk C:\path\to\sdk
   ```

3. Build:

   ```powershell
   $env:CGO_ENABLED = 1
   go build -tags hiksdk -o bin\hiksdk.exe .\cmd\hiksdk
   ```

4. Copy every `*.dll` and the `HCNetSDKCom` folder from the SDK's `lib` into `bin\`.

### Executable icon

The icon is already embedded: `rsrc_windows_amd64.syso` is a Windows resource that `go build` picks up automatically. The source is in [`assets/`](assets/) (`icon.png`, `icon.ico`; the vector version is [`web/icon.svg`](web/icon.svg)). If you change the icon, regenerate the resource, for example with [go-winres](https://github.com/tc-hib/go-winres):

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --icon assets/icon.png --product-name IPCammer
```

### Project layout

| Path | Contents |
|---|---|
| `main.go`, `api.go`, `video.go` | Startup, local HTTP API and video |
| `probe.go` | Device check: ports, credentials, channels, which feature goes which way |
| `qr.go`, `hikaes.go` | Decoding exported QR codes (Hikvision's 4-round AES) |
| `rtsp.go`, `isapi.go`, `digest.go` | Minimal RTSP and ISAPI clients with Digest authentication |
| `rtspproxy.go` | RTSP proxy that requests the exact time for recordings |
| `go2rtc.go`, `sdk.go` | Management of the `go2rtc.exe` and `hiksdk.exe` processes |
| `cmd/hiksdk/` | Helper that speaks the Hikvision SDK |
| `internal/psmux/` | MPEG-PS → MPEG-TS conversion without re-encoding, with G.711 audio |
| `third_party/go-hikvision-sdk/` | Go wrapper for the SDK (modified copy, see [License](#license)) |
| `web/` | Interface: HTML, CSS and framework-free JavaScript, embedded in the `.exe` |
| `assets/`, `rsrc_windows_amd64.syso` | App icon and the Windows resource that embeds it in the `.exe` |

## License

IPCammer's code is released under the **[0BSD](LICENSE)** license: you may use, copy, modify and distribute it for any purpose, with no obligation to credit the authors.

That license does **not** apply to third-party code, which keeps its own:

- [go2rtc](https://github.com/AlexxIT/go2rtc) by AlexxIT (MIT): not in this repository; distributed separately as `bin/go2rtc.exe`.
- [go-hikvision-sdk](https://github.com/elyor04/go-hikvision-sdk) by Elyor Tuxtamuratov (MIT): included in `third_party/` with one change, the recording search uses `NET_DVR_FindFile_V30` because older recorders reject V50.
- [gozxing](https://github.com/makiuchi-d/gozxing) (MIT) and the `golang.org/x/*` modules (BSD-3-Clause), compiled into `ipcammer.exe`.

The full texts are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md); include it if you distribute the executables.

The **Hikvision SDK** is proprietary Hikvision software. It is not part of this repository and must not be included in any distribution: each user must download it from Hikvision and accept its terms.

## Legal notice

- IPCammer is an independent project, not affiliated with or endorsed by Hikvision or Safire. "Hikvision", "Hik-Connect", "iVMS" and "Safire" are trademarks of their respective owners and are only used here to state which devices it works with.
- Reading the exported QR codes is based on analysis of the format for interoperability: it lets each user reach **their own** devices with the credentials they already have. It cannot be used to access other people's devices and does not bypass any protection of the recorders.
- Only use it with recorders you own or are authorized to view. Recording or watching cameras may be regulated by the data-protection laws of your country.
- Provided "as is", without warranty (see [LICENSE](LICENSE)).

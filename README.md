<div align="center">

# LiteRay

**A lightweight VPN client for sing-box share links on Windows and Android, with per-app split tunneling and a Material You interface.**

[**Download for Windows**](https://github.com/Tu2525/LiteRay/releases/latest/download/literay.exe) · [**Download for Android**](https://github.com/Tu2525/LiteRay/releases/latest/download/literay-android.apk) · [All releases](https://github.com/Tu2525/LiteRay/releases)

[![CI](https://img.shields.io/github/actions/workflow/status/Tu2525/LiteRay/ci.yml?branch=main&logo=githubactions&logoColor=white&label=CI)](https://github.com/Tu2525/LiteRay/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Tu2525/LiteRay?logo=github&label=release)](https://github.com/Tu2525/LiteRay/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/Tu2525/LiteRay/total?logo=github&label=downloads)](https://github.com/Tu2525/LiteRay/releases)
[![Stars](https://img.shields.io/github/stars/Tu2525/LiteRay?style=flat&logo=github&label=stars)](https://github.com/Tu2525/LiteRay/stargazers)
[![Forks](https://img.shields.io/github/forks/Tu2525/LiteRay?style=flat&logo=github&label=forks)](https://github.com/Tu2525/LiteRay/forks)
[![Last commit](https://img.shields.io/github/last-commit/Tu2525/LiteRay?logo=git&logoColor=white)](https://github.com/Tu2525/LiteRay/commits)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0078D6?logo=windows)](#windows)
[![Android](https://img.shields.io/badge/Android-7.0%2B-3DDC84?logo=android&logoColor=white)](#android)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](go.mod)
[![sing-box](https://img.shields.io/badge/sing--box-v1.14.4-5C6BC0)](https://github.com/SagerNet/sing-box)
[![UI](https://img.shields.io/badge/UI-Gio%20%C2%B7%20Material%203-6750A4)](https://gioui.org)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)

<img src="docs/screenshots/servers.png" alt="LiteRay server list (dark theme)" width="760">

</div>

---

LiteRay turns a pasted `vless://`, `vmess://`, `trojan://`, `ss://`, `hysteria2://` or `tuic://` link into a system-wide TUN connection. It embeds [sing-box](https://github.com/SagerNet/sing-box) in-process (no sidecar binary, no config files to manage) and ships as a **single portable `.exe`** that idles at about **41 MB** of memory while connected.

## Features

- **Six protocols.** VLESS (incl. Reality), VMess, Trojan, Shadowsocks (incl. 2022 ciphers), Hysteria2 and TUIC, over TCP, WebSocket, gRPC, HTTPUpgrade and QUIC transports, with uTLS fingerprints.
- **Per-app split tunneling.** Pick running apps or browse to an `.exe`, then choose whether they *bypass* the proxy or are the *only* apps that use it. Changes apply in about a second.
- **Bypass websites.** Add sites (subdomains included) that always skip the proxy, shown with their own icons.
- **System-wide TUN.** Captures all traffic through wintun, with a choice of `mixed`, `system` or `gvisor` network stacks and separate remote (DoH) / direct DNS.
- **Subscriptions.** Import and refresh server lists from subscription URLs, optionally on startup.
- **Latency testing.** Test one server or all of them in parallel.
- **Traffic accounting.** Lifetime totals per server, a 30-day chart and a daily up/down breakdown (90 days kept).
- **Material You UI.** A Material 3 interface drawn with [Gio](https://gioui.org): light, dark or system theme, and a full tonal palette generated from one seed color (your Windows accent by default).
- **Stays out of the way.** Lives in the system tray, starts with Windows (via Task Scheduler, so no UAC prompt at login), auto-connects, and runs as a single instance.
- **Portable.** Settings and usage live next to the exe; copy the folder and you're done.

## Screenshots

| Server usage | Per-app split tunneling |
|:---:|:---:|
| <img src="docs/screenshots/usage.png" alt="Usage dialog with 30-day chart" width="420"> | <img src="docs/screenshots/apps.png" alt="Apps page" width="420"> |
| **Settings** | **Light theme, custom seed color** |
| <img src="docs/screenshots/settings.png" alt="Settings page" width="420"> | <img src="docs/screenshots/servers-light.png" alt="Server list in light theme" width="420"> |

<sub>Screenshots use placeholder servers on <code>example.net</code>.</sub>

## Getting started

### Install

Both builds come from the [latest release](https://github.com/Tu2525/LiteRay/releases/latest).

#### Windows

| | |
|---|---|
| **Download** | [`literay.exe`](https://github.com/Tu2525/LiteRay/releases/latest/download/literay.exe) |
| **Requires** | Windows 10 or 11, x64, and administrator rights (a TUN adapter needs them; LiteRay asks via UAC) |

Put it in its own folder and run it.

#### Android

| | |
|---|---|
| **Download** | [`literay-android.apk`](https://github.com/Tu2525/LiteRay/releases/latest/download/literay-android.apk) |
| **Requires** | Android 7.0+ (arm64 or x86_64) |

Open the APK and allow installs from your browser or file manager, then accept the VPN permission on first connect. The Android app is a work in progress: servers (add by link, edit with the same form as Windows), per-app split tunneling, bypass websites, a log, and usage: a per-server 14-day chart and 30-day totals, plus a per-app tally for apps routed through the VPN (Android has no per-app byte counts from the VPN itself, so these come from the system's per-app totals).

### Use

1. Copy one or more share links, then go to **Servers → Paste links**.
2. Double-click a server (or select it and press **Connect**).
3. Optional: **Apps → Add running app…** to route specific programs around (or exclusively through) the proxy.

Closing the window keeps LiteRay running in the tray; right-click the tray icon → **Exit** to quit. To quit from a script (no admin needed):

```powershell
[Threading.EventWaitHandle]::OpenExisting('Local\LiteRay.Quit').Set()
```

## Building from source

CI builds both apps on every push ([`ci.yml`](.github/workflows/ci.yml)); pushing a `v*` tag publishes a release with `literay.exe` and `literay-android.apk` ([`release.yml`](.github/workflows/release.yml)).

### Windows

```powershell
git clone https://github.com/abdulrahman-a-dev/LiteRay.git
cd LiteRay
.\build.ps1
```

Requires **Go 1.27.4+**. The script generates the icon and manifest resources, runs the test suite, then builds `dist\literay.exe` with only the sing-box features LiteRay needs (`with_gvisor,with_quic,with_utls`).

| Task | Command |
|---|---|
| Release build + tests | `.\build.ps1` |
| UI preview build (no admin, can't connect) | `.\preview.ps1` |
| Open the preview on a given screen | `$env:LITERAY_SCREEN='settings'` (also `apps`, `sites`, `log`, `subs`, `usage`, `pick`, `edit`, `rename`) |
| Live latency test against a real server | `$env:LITERAY_LIVE='vless://...'; go test -run Live -tags "with_gvisor,with_quic,with_utls,badlinkname,tfogo_checklinkname0" -ldflags=-checklinkname=0 ./internal/core/` |
| Debug log | run with `--log-file` to also write `literay.log` |

### Android

Needs Go, JDK 17 (not 24), the Android SDK 36/37 and NDK 29.0.13599879. Build the native library once, then Gradle:

```bash
android/tools/build-aar.sh
cd android && ./gradlew :app:assembleDebug
```

## Architecture

```
main.go             entry point: single instance, autostart flag, logging
ui.go               screens and dialogs
m3.go, m3color.go   Material 3 components; Material You palette from a seed color
anim.go             motion
controller.go       app logic: connect, subscriptions, apps, settings
editwin.go          server editor window
winapi_windows.go   tray, clipboard, file picker, app icons, title-bar colors

internal/link       share-link parsers and encoders (table-driven tests per protocol)
internal/core       builds the sing-box config and runs it in-process; latency test,
                    subscriptions, speed counters
mobile/              gomobile facade for Android (parse, build config, edit links)
internal/store      config.json
internal/usage      per-server traffic book (usage.json)
internal/winutil    process list, autostart, single instance, memory trim, quit signal
internal/icon       app icon drawing
third_party/sing-tun  patched sing-tun (see below)
```

Every config LiteRay generates is validated by sing-box itself in the test suite, for both split-tunneling modes.

### Memory: the wintun ring patch

`third_party/sing-tun` is a copy of sing-tun (the version sing-box v1.14.4 pins) with one change: the wintun packet ring, hardcoded upstream at 8 MiB per direction, is now a variable (`ring_windows_literay.go`). LiteRay defaults it to 2 MiB. Measured on a ~26 Mbit/s line:

| Ring size | Working set | Throughput |
|---|---|---|
| 8 MiB (upstream) | 53 MB | 25.8 Mbit/s |
| **2 MiB (default)** | **41 MB** | 25.9 Mbit/s |
| 512 KiB | 38 MB | 26.5 Mbit/s |

That is a 23% memory saving with no measurable throughput cost. Override it with `"ring_kb": 512` (a power of two from 128 to 65536) in `config.json`.

The window is destroyed (GPU resources included) when closed to the tray, so the ~41 MB figure holds during normal use; with the window open, expect roughly +50 MB.

> **Upgrading sing-box:** re-copy the matching sing-tun version into `third_party/sing-tun` and re-apply the one-line change in `tun_windows.go` (`StartSession(WintunRingCapacity)`).

## Configuration

`config.json` (next to the exe) is managed from the UI. Notable fields:

| Field | Default | Meaning |
|---|---|---|
| `mode` | `bypass` | `bypass`: listed apps go direct. `proxy_only`: only listed apps use the proxy. |
| `stack` | `mixed` | TUN stack: `mixed`, `system` or `gvisor` |
| `remote_dns` | `https://1.1.1.1/dns-query` | DNS resolved through the proxy |
| `direct_dns` | `8.8.8.8` | DNS for direct traffic |
| `theme` / `accent` | system / Windows accent | Appearance |
| `ring_kb` | `2048` | wintun ring size (see above) |

LAN addresses always go direct. Traffic stats count only proxied traffic.

## Acknowledgements

- [sing-box](https://github.com/SagerNet/sing-box) and [sing-tun](https://github.com/SagerNet/sing-tun) by SagerNet: the proxy core
- [Gio](https://gioui.org): immediate-mode GUI
- [wintun](https://www.wintun.net): the TUN driver

## License

LiteRay is licensed under the [GNU General Public License v3.0](LICENSE), as required by the sing-box and sing-tun libraries it embeds.

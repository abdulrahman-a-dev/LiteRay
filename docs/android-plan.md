# LiteRay for Android: plan

**Decision:** Kotlin + Jetpack Compose (Material 3, dynamic color) on top of sing-box `libbox` (gomobile AAR). Not Flutter: the only native work is `VpnService` + libbox bindings, both Kotlin.

```mermaid
flowchart LR
  UI[Compose UI] --> VM[ViewModels + DataStore]
  VM --> SVC[VpnService foreground]
  SVC --> LB[libbox AAR]
  LB --> SB[sing-box + sing-tun]
  Shared[Go: link / config / sub / urltest / usage] -.gomobile facade.-> LB
```

## Reuse / drop
- Reuse: `internal/link`, `internal/core/{config,sub,urltest,traffic}.go`, `internal/usage`, `internal/update`.
- Drop: `winutil`, `*_windows.go`, Gio UI, wintun, Task Scheduler.
- Per-app split = `VpnService.addAllowedApplication/addDisallowedApplication` (no custom sing-tun flow code).

## Phases
| # | Phase | Done when |
|---|-------|-----------|
| 1 | Spike: build libbox AAR (sing-box v1.14.4), bare Compose app starts VPN with hardcoded VLESS | public IP changes on device |
| 2 | Go facade `mobile/` (strings/JSON only): ParseLinks, BuildConfig, FetchSub, TestLatency | `go test ./mobile` passes, Windows build unaffected |
| 3 | Foreground VpnService, PlatformInterface, notification, boot auto-connect | survives screen-off, reconnects |
| 4 | UI: servers, paste/QR, subscriptions, latency, usage chart, apps picker, bypass sites, settings | parity with Windows screens |
| 5 | Hardening: Doze/battery, IPv6/DNS leak, arm64 first, R8 + `-ldflags "-s -w"`, memory | APK <30 MB, stable idle memory |
| 6 | Release: signed APK on GitHub Releases, reuse update check | install on clean device |

## Feature parity (required, same as Windows README)
| Windows feature | Android equivalent | Phase |
|---|---|---|
| 6 protocols (VLESS/Reality, VMess, Trojan, SS incl. 2022, Hysteria2, TUIC), TCP/WS/gRPC/HTTPUpgrade/QUIC, uTLS | same `internal/link` + sing-box tags `with_utls,with_quic` | 2 |
| Per-app split (bypass / only) | `addDisallowedApplication` / `addAllowedApplication`, installed-app picker | 4 |
| Bypass websites (+subdomains, favicons) | route rules `domain_suffix` -> direct; favicon fetch | 4 |
| System-wide TUN, stack choice, remote DoH / direct DNS | libbox TUN via VpnService; DNS settings in `BuildConfig` | 2-3 |
| Subscriptions, refresh on startup | `FetchSub` + WorkManager | 2, 4 |
| Latency test (one / all parallel) | `TestLatency` (TCP connect to server, like commit 402275f) | 2 |
| Traffic accounting (per server, 30-day chart, 90 days kept) | port `internal/usage` via facade; libbox traffic stats | 2, 4 |
| Material You, light/dark/system, seed color | Compose dynamic color + custom seed option | 4 |
| Tray, start at boot, auto-connect | persistent notification, BOOT_COMPLETED, always-on VPN | 3 |
| Update check | reuse `internal/update` | 6 |
| Single instance, portable settings | N/A on Android (app-private storage, export/import JSON as bonus) | - |

Facade (phase 2) must therefore also expose: `TestLatency`, usage record/query, settings load/save, update check.

## Parallel work (first wave, non-overlapping)
- **A. Go facade** (`mobile/`, Go only).
- **B. Android project + Compose UI with fake data** (`android/`, no libbox dependency).
- **C. libbox AAR build script** (`android/tools/build-libbox.ps1`, output to gitignored `android/app/libs/`).

Wave 2 (after merge): wire B to A/C via VpnService, then phases 3-5.

## Risks
GPLv3 + sing-box naming clause (fine); gomobile vs Go 1.27; APK size ~20-30 MB; Play VPN-service declaration (ship via GitHub/F-Droid first).

<p align="center">
  <img src="site/icon.png" width="112" alt="FishLine">
</p>

<h1 align="center">FishLine</h1>

<p align="center">
  A lightweight, native GPU-rendered <a href="https://github.com/MetaCubeX/mihomo">Mihomo (Clash Meta)</a> client built in Go — zero Electron, zero WebView, zero ads, zero telemetry.
</p>

<p align="center">
  <a href="README.md"><b>English</b></a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="#openwrt--istoreos-side-router-plugin-luci-app-fishline">Router Plugin</a> ·
  <a href="router/README.md">Router Guide</a> ·
  <a href="docs/architecture.md">Architecture</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="https://github.com/FFreshFish/FishLine">GitHub</a>
</p>

<p align="center">
  <sub>
    Modified from <a href="https://github.com/21stware/bowel">21stware/bowel</a> (upstream commit <code>d25e1800</code>) ·
    Toolbox, Age crypto &amp; node UX inspired by <a href="https://github.com/appshubcc/Bettbox">appshubcc/Bettbox</a> ·
    Router broadband guardrails &amp; smart scheduling inspired by <a href="https://github.com/kiddin9/openwrt-kwall">kiddin9/openwrt-kwall</a> ·
    Original license: PolyForm Noncommercial 1.0.0 (<a href="LICENSE">LICENSE</a>, Copyright (c) 2026 Willingforce LLC)
  </sub>
</p>

<p align="center">
  <img src="docs/images/showcase-en.jpg" width="100%" alt="FishLine Cross-Platform Showcase (Desktop, Android &amp; iOS)">
</p>

---

## Direct Downloads

Latest stable release assets are built automatically via GitHub Actions with bundled Mihomo core and GeoIP/GeoSite databases:

| Platform | Package | Direct Download |
| --- | --- | --- |
| **Windows (x64 Installer)** | `fishline-windows-amd64-setup.exe` | [Direct EXE](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-windows-amd64-setup.exe) |
| **Windows (x64 Portable)** | `fishline-windows-amd64-portable.zip` | [Direct ZIP](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-windows-amd64-portable.zip) |
| **Windows (ARM64 Installer)** | `fishline-windows-arm64-setup.exe` | [Direct EXE](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-windows-arm64-setup.exe) |
| **Android (ARM64 Phones)** | `fishline-android-arm64.apk` | [Direct APK](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-android-arm64.apk) |
| **Android (ARMv7 / TV Box)** | `fishline-android-armv7.apk` | [Direct APK](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-android-armv7.apk) |
| **iOS (Unsigned IPA)** | `fishline-ios-unsigned.ipa` | [Direct IPA](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-ios-unsigned.ipa) |
| **OpenWrt / iStoreOS (x86_64 Router)** | `luci-app-fishline-x86_64.ipk` | [Direct IPK](https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-x86_64.ipk) |
| **OpenWrt / iStoreOS (ARM64 / aarch64)** | `luci-app-fishline-aarch64_generic.ipk` | [Direct IPK](https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-aarch64_generic.ipk) |

> **Android In-Place Upgrade Note**: Starting from `v0.1.3`, all Android APKs are signed with FishLine's permanent release keystore (SHA-256: `49:1B:A8:B6:17:2B:97:FD:8D:D0:69:06:82:86:04:17:04:65:C1:30:20:35:23:B9:DF:7D:E3:C6:72:BB:7B:DB`) and monotonic `versionCode`, enabling seamless in-place upgrades across all future versions with zero package conflicts. (If upgrading from earlier `v0.1.0`–`v0.1.2` ephemeral-key builds, back up settings and do a one-time reinstall to `v0.1.3`.)
>
> **iOS Note**: `fishline-ios-unsigned.ipa` includes the full `PacketTunnel.appex` VPN Network Extension and Widgets. Install directly via **TrollStore**, or re-sign with a paid Apple Developer certificate carrying the `Network Extension (Packet Tunnel)` and `App Groups` entitlements (free 7-day Apple ID signing cannot grant VPN Network Extension entitlements).
>
> **OpenWrt / iStoreOS Note**: Install via `opkg install --force-reinstall luci-app-fishline-*.ipk` and open **Services → FishLine** in LuCI or `http://<router-ip>:9098`. Runs alongside existing OpenClash / Mihomo setups with zero downtime. See [All Releases](https://github.com/FFreshFish/FishLine/releases).

## Highlights

### 1. Mihomo Mainline, Age Encrypted Configs & Minimal Permissions
- **Mihomo mainline core**: Runs the Mihomo sidecar directly over a private Windows named pipe / Unix domain socket (with TCP fallback) for hot-reloading without restarting connections.
- **Age configuration protection (`internal/agecrypt`)**: Built-in `filippo.io/age` support for X25519 keys (`age1...` / `AGE-SECRET-KEY-1...`) and passphrases, in both binary and ASCII-armored formats. Encrypted subscriptions decrypt transparently on import/update; secret keys remain machine-local and are never exported.
- **Minimal permissions & zero telemetry**: No ads, no background analytics, no silent remote telemetry, and Android manifest stripped of unnecessary permissions (e.g. `REQUEST_INSTALL_PACKAGES` removed).
- **Desktop TUN & Managed Routing out of the box**: Elevated Windows TUN launcher, macOS/Linux TUN helpers, and managed per-purpose route groups (AI, Streaming, Dev, Direct, Default) ready immediately after installation.

### 2. Low-Footprint Memory & Power Optimization
- **Native Go + GPU UI (MyGo)**: Eliminates Chromium/Electron overhead across Windows, macOS, Linux, and Android.
- **Desktop low-memory residency (`memlimit.go`, `memtrim_windows.go`)**: Configurable low-memory mode (`64 MB` soft heap cap, `GOGC=30`) paired with Windows `K32EmptyWorkingSet` trimming when minimized to tray.
- **Mobile Doze & smart idle auto-stop (`PowerGuard.kt`)**: Listens to Android Doze idle transitions and screen-off idle timers to cut background battery drain.
- **Bettbox true-connection latency URL**: Defaults to `https://www.gstatic.com/generate_204` with one-click presets for `gstatic`, `apple`, `google`, `cloudflare`, and `apple-html` in Settings.

### 3. Non-Blocking Dual Config Validation & Extreme-Network Resilience
- **Two-stage validation (`internal/core/dual_validate.go`)**:
  1. **Stage 1 (instant pure-Go)**: Static YAML & schema sanity check before touching disk or kernel state.
  2. **Stage 2 (kernel-direct)**: Direct `mihomo -t` / live hot-reload verification off the UI thread so the interface never freezes.
- **Last-known-good rollback (`config.lastgood.yaml`)**: Every successfully loaded runtime config is atomically persisted for safe recovery.
- **Flaky network retries (`internal/provider/store.go`)**: Exponential-backoff retries (3 attempts) on transient TLS/timeout/5xx subscription errors while keeping last-good provider files intact.

### 4. Card-Style Node Display & Right-Click Single-Node Export
- **List / Card view switcher (`ui_node_export.go`)**: Toggle between dense table rows and multi-column proxy cards inside both the Route Node Drawer and Providers page — styled natively with every FishLine skin.
- **Right-click single-node clipboard export (`internal/provider/share.go`)**: Right-click any node to copy:
  - Standard share URI (`ss://`, `ssr://`, `vmess://`, `vless://`, `trojan://`, `hysteria://`, `hysteria2://`, `tuic://`, `anytls://`, `socks5://`, `http://`, `wireguard://`)
  - Clean single-node Mihomo YAML snippet
  - Node name, single-node delay test, or direct jump to IP / Media Unlock diagnostics in the Toolbox.

### 5. Real-Time Home IP Detection, Full Bettbox-Style 12-Module Toolbox, Silky Transitions & 27 Bundled Skins
- **Home real-time Network / IP Detection card (`ui_ip_detect.go`)**: Live country flag, public exit IP, privacy mask toggle, datacenter risk alert, manual refresh, and click-to-inspect detail on both Desktop and Mobile Home (auto-refreshes when takeover, mode, or exit node changes).
- **1:1 Bettbox Bento Toolbox & 12 dedicated visual pages (`ui_toolbox.go`, `ui_toolbox_views.go`, `ui_toolbox_charts.go`)**: Customizable Bento grid (`Small / Wide / Tall`) opening dedicated full-page visual tools across Desktop (`Cmd/Ctrl+5`) and Mobile — featuring a GPU-painted **240° semicircular Speed Test gauge** (latency/jitter/download/upload + outbound/rule/server info card + history), **3-mode Traceroute** (`Fast / Standard / Continuous`), **Traffic Stats Donut Ring chart**, **Media Unlock status cards**, **Ping RTT sparkline**, and structured cards for all 12 tools.
- **Unified silky Home-card transitions (`ui_motion.go`)**: Matched-geometry sliding active tab pill in the desktop title bar, directional GPU cross-fade + micro-scale across all Desktop/Mobile tabs, Settings sections, segmented controls, and Toolbox views (respects `SkinStill`).
- **27 bundled local skins (including original "Fish Ocean")**: All 26 original `21stware/bowel` skins plus **Fish Ocean (`fish-ocean`)** bundled directly in **My Skins** with zero gallery fetches, alongside adaptive full-bleed Android edge-to-edge bottom navigation.

| Tag | Module | Capability |
| --- | --- | --- |
| `NET` | **Speed Test** | 240° GPU speed gauge with latency, jitter, download & upload phases + server presets |
| `ROUTE` | **Route Trace** | Inspect which user rule, template, or rule-set matches a domain/IP |
| `IP` | **IP & Risk Lookup** | Check exit IP, country/city, ASN/Org, and datacenter risk score |
| `RULE` | **Rule / MRS Lookup** | Search active user rules, route templates, and cached rule sets |
| `DNS` | **DNS Query** | Resolve `A`/`AAAA`/`CNAME`/`TXT`/`MX`/`NS`/`HTTPS` via UDP or DoH |
| `NAT` | **NAT / STUN** | Dual-server RFC 5389 STUN probe for external mapping & NAT type |
| `PING` | **Local Ping** | Multi-round TCP/HTTP latency, jitter, and packet-loss test |
| `HOP` | **Traceroute** | Hop-by-hop path trace (`tracert` / `traceroute`, zero console flash) |
| `BW` | **iPerf3 Test** | Run `iperf3` client benchmark (`-R` reverse supported) with TCP fallback |
| `AGE` | **Age Crypto** | Generate X25519 keys, encrypt/decrypt configs, save secret key to Settings |
| `MEDIA` | **Media Unlock** | Concurrent unlock probes for OpenAI, Claude, Gemini, Netflix, Disney+, YouTube, TikTok, GitHub Copilot |
| `STAT` | **Traffic Stats** | Live speed, today/month volume, per-route breakdown, and top active hosts |

### 6. CLI, TUI, Daemon, Skins & MCP Server
- **CLI & TUI**: `fishline` controls a running instance (`--json` for scripts); `fishline tui` runs over SSH; `fishline daemon` runs headless.
- **Skins preserved**: Every original skin pack in `skins/` (`Paper`, `Broadsheet`, `Phosphor`, `Neon`, `Samaritan`, `Machine`, etc.) works seamlessly across the main board, card nodes, and 12-module toolbox.
- **Built-in MCP server**: `fishline mcp` exposes read-only diagnostics and user-confirmed mutations to AI agents.

---

## OpenWrt / iStoreOS Side-Router Plugin (`luci-app-fishline`)

Brings FishLine's **multi-provider aggregation pool**, **per-service route groups with multi-select region & airport filters**, **12-module Bettbox toolbox**, and **[KWall](https://github.com/kiddin9/openwrt-kwall) domestic broadband silent guardrails & smart scheduling** directly onto OpenWrt / iStoreOS soft routers. Powered by a statically compiled single-binary Go daemon (`fishline-routerd`, `GOMEMLIMIT=48MiB`, ~`19 MB` RSS in live x86_64 testing) with native LuCI integration (**Services → FishLine**) and zero-downtime OpenClash / Mihomo coexistence. See [router/README.md](router/README.md) for deployment details.

### 1. Multi-Provider Aggregation Pool (Zero Single-Config Switching)
- **All subscriptions live at once**: Auto-discovers every subscription under `/etc/openclash/config` and `/etc/fishline/profiles` (block/flow YAML, pure JSON, inline `proxy-providers`, URI/Base64, and Age-encrypted files). Toggle any provider **ON / OFF** and sort provider priority (`↑`/`↓`) to pull its nodes directly into route groups without manually switching monolithic configs.
- **Deterministic naming & fault isolation**: Tags cross-provider nodes with `[provider]` suffixes to avoid name collisions, filters out expiry/banner pseudo-nodes, isolates broken subscriptions per provider without breaking other providers, and reloads Mihomo in ~2s via fast proxy-only preflight validation.
- **Single-node clipboard export**: Switch between dense list and card views, filter by region/provider, and copy any node as a clean share URI or Mihomo YAML snippet (automatically stripping internal `[provider]` tags).

### 2. FishLine Route Groups & Full-Mode Region / Provider Filtering
- **Per-service outbound control**: Built-in `AI 服务` (AI), `流媒体` (Streaming), `开发` (Dev), `直连` (Direct), `拦截` (Block), and `其他流量` (Default) plus custom route groups, inline rule editing, and per-group **QUIC (UDP 443) blocking**.
- **Five outbound strategies**: Supports `Auto Fastest` (`url-test`), `Ordered Failover` (`fallback` across multiple providers), `Fixed Node`, `Follow Default`, and `Direct`.
- **Multi-select Region & Provider filters everywhere**: Filter by multiple regions (including compact airport codes such as `GGYHK128`) and providers, sort by latency or provider priority, and bulk-append filtered matches into ordered failover queues in one click.

### 3. Domestic Broadband Silent Guardrails (5) & Smart Scheduling (3)
Integrates battle-tested broadband protection and scheduling patterns inspired by [kiddin9/openwrt-kwall](https://github.com/kiddin9/openwrt-kwall), individually toggleable with live probe telemetry under **Settings → Broadband Guardrails & Smart Scheduling**:

| Category | Module | Mechanism & Verified Behavior |
| --- | --- | --- |
| **Guardrail 1** | **Private HTTPDNS Anti-Bypass** | Isolated `nftables` `table inet fishline_guard` rejects 26 domestic private HTTPDNS IPs on TCP 80/443 (TCP RST / ICMP reject) + Mihomo DNS returns `rcode://refused` for 18 HTTPDNS domains, preventing apps from bypassing FakeIP while keeping public DoH (`223.5.5.5`) intact |
| **Guardrail 2** | **55-Entry Industrial FakeIP Filter** | Injects a curated `fake-ip-filter` whitelist covering payment/banking, STUN/WebRTC, gaming consoles (PSN/Xbox/Nintendo), captive portals, and LAN discovery |
| **Guardrail 3** | **RTC-Less Cold-Boot Bare-IP NTP Rescue** | Syncs clock directly against bare IPs (`203.107.6.88` / `119.29.29.29`, 3s timeout) before DNS/TLS bootstrap, pairs with UDP 123 + 15 NTP domains `DIRECT` and `/etc/hotplug.d/ntp/30-fishline-resync` |
| **Guardrail 4** | **Domestic Dual-Stack + Overseas AAAA Strip** | Preserves native IPv6 dual-stack for domestic domains while tagging overseas proxy DNS resolvers with `#默认&disable-ipv6=true` to eliminate 20s IPv6 stalls on IPv4-only nodes |
| **Guardrail 5** | **Dynamic WAN `/24` Privacy ECS** | Detects the router's true public IPv4, rejects RFC1918 & carrier `100.64.0.0/10` CGNAT ranges, and injects truncated `#ecs=x.x.x.0/24&ecs-override=true` exclusively on domestic DoH resolvers |
| **Scheduler 1** | **AI Sticky Anti-Risk Pool** | Probes the `AI` route group via `https://chat.openai.com/cdn-cgi/trace` with high stickiness (`tolerance: 30000`) and automatically excludes high-risk regions (`HK/MO/CN/RU/BY/IR/KP`) |
| **Scheduler 2** | **Hysteria2 Multi-Port Hopping** | Automatically fills `hop-interval: 30` on Hysteria2 proxies configured with multi-port `ports` ranges to mitigate UDP QoS throttling |
| **Scheduler 3** | **BT / Tracker Direct Anti-Ban** | Prepends `DST-PORT,6881-6889` and 12 public BitTorrent tracker domain suffixes to `DIRECT` to protect provider accounts from P2P bans |

### 4. On-Router Bettbox Toolbox & Quick Install
- **12-module toolbox right on the router**: Run true-connection speed tests, **Scamalytics IP fraud score & 5-blacklist inspections**, streaming/AI unlock checks, route trace, DNS/NAT/Ping/Traceroute, and Age crypto tools from any LAN browser or phone (3 skins: Paper / Ocean Light / Ocean Abyss).
- **Quick Install (OpenWrt / iStoreOS SSH)**:

```sh
# x86_64 soft routers (N100 / J4125 / VMware / PVE)
wget -O /tmp/luci-app-fishline.ipk https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-x86_64.ipk
opkg install --force-reinstall /tmp/luci-app-fishline.ipk

# ARM64 routers (NanoPi R2S/R4S/R5S/R6S / MT7981 / MT7986 / Raspberry Pi)
wget -O /tmp/luci-app-fishline.ipk https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-aarch64_generic.ipk
opkg install --force-reinstall /tmp/luci-app-fishline.ipk
```

---

## Architecture Overview

```text
FishLine/
├── cmd/
│   └── fishline-routerd/ # Single-binary OpenWrt / iStoreOS side-router daemon entrypoint
├── internal/
│   ├── brand/            # Single source of truth for identity, URLs, presets & attribution
│   │   └── logo/         # Embedded pixel-art FishLine logo & nearest-neighbor tray rendering
│   ├── agecrypt/         # Age v1 X25519 / passphrase config encryption & decryption
│   ├── toolbox/          # All 12 network diagnostic, crypto, unlock & stats engines
│   ├── routerd/          # Side-router backend (multi-provider pool, route compiler, KWall guardrails, Web UI)
│   ├── model/            # Pure zero-UI view-model structs shared by app & UI
│   ├── core/             # Mihomo sidecar lifecycle, dual validation & config.lastgood.yaml
│   ├── provider/         # Subscription fetch w/ backoff retry, Age decrypt & single-node export
│   ├── routes/           # Out-of-the-box managed routing template & user rules
│   ├── ruleset/          # Remote/local rule-set parser & live matcher
│   ├── settings/         # Portable vs machine-local settings store
│   └── droidvpn/         # Android VpnService, Quick Settings tile & Doze PowerGuard.kt
├── router/               # OpenWrt LuCI menu/ACL, procd init, NTP hotplug & pure-Python IPK packager
├── process/              # Standalone stdlib-only HTTP/HTTPS inspection module
├── skins/                # Original theme packs (untouched)
├── app_*.go              # Split application lifecycle, config, actions, providers, toolbox, MCP
└── ui_*.go               # Split native GPU UI (home board, card nodes, right-click export, toolbox, settings)
```

See [docs/architecture.md](docs/architecture.md) for full technical details.

---

## Build & Development

### Prerequisites
- **Go 1.25+** (verified with `go1.27.3 windows/amd64`)
- Bundled Mihomo binary placed in `resources/` (run `scripts/fetch-core.sh` or place `mihomo.exe` for local desktop runs)

### Quick Build (Windows / macOS / Linux)

```bash
# 1. Build the FishLine desktop + CLI binary
go build -o build/fishline.exe .       # Windows
go build -o build/fishline .           # macOS / Linux

# 2. Build the standalone process module
go build -C process ./...

# 3. Cross-compile & package OpenWrt / iStoreOS router plugin (x86_64)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/fishline-routerd-amd64 ./cmd/fishline-routerd
python3 router/build_ipk.py --binary build/fishline-routerd-amd64 --rootfs router/openwrt --out build/luci-app-fishline-x86_64.ipk --version 0.1.6 --arch x86_64

# 4. Verify CLI
./build/fishline.exe --help
./build/fishline.exe version
```

### Run Tests

```bash
go vet ./...
go test ./internal/brand/... ./internal/agecrypt/... ./internal/model/... \
        ./internal/toolbox/... ./internal/routerd/... ./internal/settings/... \
        ./internal/provider/... ./internal/routes/... ./internal/i18n \
        ./internal/droidvpn ./internal/iosvpn ./internal/nowindow
```

---

## Acknowledgements

- **[Bowel](https://github.com/21stware/bowel)**: Tribute to the original author's pioneering exploration and foundational open-source architecture
- **[Bettbox](https://github.com/appshubcc/Bettbox)**: Inspired by the outstanding Bettbox open-source project — tribute to its author's innovation and contributions
- **[KWall](https://github.com/kiddin9/openwrt-kwall)**: Tribute to KWall's practical OpenWrt engineering for domestic broadband silent guardrails (HTTPDNS anti-bypass, FakeIP whitelist, RTC-less NTP rescue, dual-stack AAAA stripping, privacy ECS) and AI sticky / BT anti-ban scheduling
- **[Mihomo](https://github.com/MetaCubeX/mihomo)**: Powerful and flexible proxy core engine
- **[Contributors](https://github.com/FFreshFish/FishLine/graphs/contributors)**: Thanks to everyone contributing code, issue reports, and community feedback to FishLine
  - **[FFreshFish](https://github.com/FFreshFish)** — Project Creator & Maintainer
  - **Antigravity** — Architecture refactoring, Age config encryption, 12-module toolbox, card-style node UI, single-node export, skin-synced animated menus, TUN coexistence priority, OpenWrt side-router plugin & release automation
  - **Codex** — Engineering co-author & code iteration contributor
- Special thanks for inspiration and reference to: [FlClash](https://github.com/chen08209/FlClash), [Zashboard](https://github.com/Zephyruso/zashboard), [CMFA](https://github.com/MetaCubeX/ClashMetaForAndroid), [Sparkle](https://github.com/xishang0128/sparkle), [SFA](https://github.com/SagerNet/sing-box-for-android), [HUSI](https://github.com/xchacha20-poly1305/husi), [V2rayN](https://github.com/2dust/v2rayN), and [Bett-rules](https://github.com/appshubcc/bett-rules).

---

## Disclaimer

> This software is free and open-source, provided strictly for **educational learning, networking research, and non-commercial personal testing only**. Please comply with all applicable local laws and regulations, and **never use this software for any illegal purpose**.
>
> FishLine does not provide any proxy nodes, subscriptions, or network relay services. The behavior and content of any proxy or proxy service provider are entirely unrelated to this software and its developers. Using or continuing to run this software indicates that you fully understand and accept this disclaimer; if you do not agree, please stop using and exit the software immediately.

---

## License

- Modified from [21stware/bowel](https://github.com/21stware/bowel) (`d25e1800d72c7246ef4447d8705f613aef939e99`). Retains the original upstream [PolyForm Noncommercial 1.0.0](LICENSE) license (`Copyright (c) 2026 Willingforce LLC`). The `process/` module is dual-licensed (`GPL-3.0-only OR PolyForm-Noncommercial-1.0.0`); `mihomo` and mobile bridge components remain `GPL-3.0-only`.

# FishLine Router Web UI Design System (`DESIGN.md`)

## 1. Visual Philosophy
FishLine Router (`luci-app-fishline`) brings FishLine's tactile, low-noise native aesthetic directly to OpenWrt / iStoreOS side routers. Zero generic neon-purple AI slop, zero external CDN dependencies (100% offline LAN operation), zero layout shift on mobile or desktop.

## 2. Skin Token Matrix (CSS Custom Properties)

| Token | Paper & Ink (`paper`, Default) | Fish Ocean Light (`ocean-light`) | Fish Ocean Dark (`ocean-dark`) |
| --- | --- | --- | --- |
| `--paper` | `#f6f4ef` | `#edf5fa` | `#06131f` |
| `--paper2` | `#ece9e1` | `#e1eef6` | `#0a1c2d` |
| `--card` | `#ffffff` | `#f6fbfe` | `#0d2338` |
| `--sheet` | `#faf8f4` | `#fbfdff` | `#112b44` |
| `--ink` | `#1b1a18` | `#0a2033` | `#e8f6ff` |
| `--ink2` | `#4c4943` | `#244763` | `#b4d8ee` |
| `--mute` | `#77736a` | `#466882` | `#749fb9` |
| `--hair` | `rgba(27,26,24,0.10)` | `rgba(13,56,89,0.12)` | `rgba(124,216,255,0.16)` |
| `--hair2` | `rgba(27,26,24,0.055)` | `rgba(13,56,89,0.065)` | `rgba(124,216,255,0.08)` |
| `--accent` | `#5c8d20` | `#0e86d4` | `#42ecff` |
| `--accent-soft` | `rgba(92,141,32,0.13)` | `rgba(14,134,212,0.13)` | `rgba(66,236,255,0.15)` |
| `--good` | `#2e9e5b` | `#137a63` | `#4ce8ba` |
| `--warn` | `#c57f0a` | `#9e6508` | `#ffd166` |
| `--signal` | `#dc3838` | `#c93845` | `#ff6b7a` |

## 3. Typography & Rhythm
- UI Sans: `system-ui, -apple-system, "PingFang SC", "Microsoft YaHei UI", "Segoe UI", sans-serif`
- Monospace (IPs, latencies, ASN, YAML, URIs, ports): `ui-monospace, "Cascadia Mono", "JetBrains Mono", Consolas, monospace` with `font-variant-numeric: tabular-nums`
- Spacing scale: `4 / 8 / 12 / 16 / 24px`
- Corner radii: cards `14px`, inner blocks `10px`, controls `8px`, pills `999px`
- Motion: FishLine spring curve `cubic-bezier(0.32, 0.86, 0.22, 1)` (`220ms–360ms`), respecting `prefers-reduced-motion`

## 4. Layout & Responsive Rules
- Desktop (`>= 900px`): sticky frosted top navigation pill bar (`总控`, `节点`, `配置`, `工具箱`, `设置`) + right status pill & quick skin toggle; full viewport `min-height: 100dvh`.
- Mobile (`< 900px`): compact header + edge-to-edge fixed bottom navigation bar (`padding-bottom: env(safe-area-inset-bottom)`) with 5 equal tabs, zero horizontal overflow.
- Embedded LuCI mode (`?embed=1`): collapses outer padding slightly so it blends natively inside Argon/OpenWrt LuCI frames.

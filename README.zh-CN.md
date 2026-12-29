<p align="center">
  <img src="site/icon.png" width="112" alt="FishLine">
</p>

<h1 align="center">FishLine</h1>

<p align="center">
  基于 Go 原生 GPU 渲染的轻量跨平台 <a href="https://github.com/MetaCubeX/mihomo">Mihomo（Clash Meta）</a> 客户端 —— 非 Electron、非 WebView、无广告、零遥测。
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md"><b>简体中文</b></a> ·
  <a href="#openwrt--istoreos-旁路由插件luci-app-fishline">旁路由插件</a> ·
  <a href="router/README.md">软路由文档</a> ·
  <a href="docs/architecture.md">架构文档</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="https://github.com/FFreshFish/FishLine">GitHub</a>
</p>

<p align="center">
  <sub>
    基于 <a href="https://github.com/21stware/bowel">21stware/bowel</a>（上游提交 <code>d25e1800</code>）修改 ·
    工具箱、Age 加密、真连接与节点交互参考 <a href="https://github.com/appshubcc/Bettbox">appshubcc/Bettbox</a> ·
    旁路由宽带护栏与智能调度参考 <a href="https://github.com/kiddin9/openwrt-kwall">kiddin9/openwrt-kwall</a> ·
    遵循原项目 <a href="LICENSE">PolyForm Noncommercial 1.0.0</a> 许可证（Copyright (c) 2026 Willingforce LLC）
  </sub>
</p>

<p align="center">
  <img src="docs/images/showcase-zh.jpg" width="100%" alt="FishLine 全平台界面展示（桌面端、Android 与 iOS）">
</p>

---

## 直链下载（Direct Downloads）

以下安装包由 GitHub Actions 自动构建并内置 Mihomo 内核与 GeoIP / GeoSite 规则库，支持点击直链下载：

| 平台 | 文件名 | 直链下载 |
| --- | --- | --- |
| **Windows（x64 安装版）** | `fishline-windows-amd64-setup.exe` | [直链下载 EXE](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-windows-amd64-setup.exe) |
| **Windows（x64 绿色便携版）** | `fishline-windows-amd64-portable.zip` | [直链下载 ZIP](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-windows-amd64-portable.zip) |
| **Windows（ARM64 安装版）** | `fishline-windows-arm64-setup.exe` | [直链下载 EXE](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-windows-arm64-setup.exe) |
| **Android（ARM64 主流手机）** | `fishline-android-arm64.apk` | [直链下载 APK](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-android-arm64.apk) |
| **Android（ARMv7 / 电视盒子）** | `fishline-android-armv7.apk` | [直链下载 APK](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-android-armv7.apk) |
| **iOS（未签名 IPA · 巨魔/自签）** | `fishline-ios-unsigned.ipa` | [直链下载 IPA](https://github.com/FFreshFish/FishLine/releases/latest/download/fishline-ios-unsigned.ipa) |
| **OpenWrt / iStoreOS（x86_64 软路由）** | `luci-app-fishline-x86_64.ipk` | [直链下载 IPK](https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-x86_64.ipk) |
| **OpenWrt / iStoreOS（ARM64 / aarch64）** | `luci-app-fishline-aarch64_generic.ipk` | [直链下载 IPK](https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-aarch64_generic.ipk) |

> **Android 覆盖升级说明**：自 `v0.1.3` 起，Android 安装包统一采用 FishLine 永久正式签名密钥构建（SHA-256：`49:1B:A8:B6:17:2B:97:FD:8D:D0:69:06:82:86:04:17:04:65:C1:30:20:35:23:B9:DF:7D:E3:C6:72:BB:7B:DB`）并严格递增 `versionCode`。如果你此前装过 `v0.1.0`–`v0.1.2`，首次升级到 `v0.1.3` 请先备份配置后卸载旧版安装一次；**从 `v0.1.3` 往后所有版本全部支持直接点击安装包覆盖升级，零「软件包冲突」并自动保留订阅、规则与设置。**
>
> **iOS 安装说明**：`fishline-ios-unsigned.ipa` 为未签名完整包，已打包 `PacketTunnel.appex`（Mihomo VPN 隧道扩展）与 `FishLineWidget.appex`（桌面/控制中心小组件）。**巨魔商店（TrollStore）** 用户可直接安装并开启 VPN；普通未越狱设备需使用具备 `Network Extension (Packet Tunnel)` 与 `App Groups` 权限的**付费 Apple 开发者证书**重签（免费 Apple ID 的 7 天自签无法授予 VPN 扩展权限）。
>
> **OpenWrt / iStoreOS 旁路由安装**：上传 `.ipk` 后执行 `opkg install --force-reinstall luci-app-fishline-*.ipk` 即可在 LuCI「**服务 → FishLine**」或 `http://<旁路由IP>:9098` 打开控制台，默认安全附着已有 OpenClash / Mihomo 零中断共存。查看全部历史版本：[Releases](https://github.com/FFreshFish/FishLine/releases)。

## 核心特性

### 1. 内核紧跟 Mihomo 主线 · Age 加密配置保护 · 最小权限零遥测
- **Mihomo 主线内核直连**：通过 Windows 命名管道 / Unix 域套接字（过长时自动回退本地密钥 TCP）驱动 Mihomo 侧车进程，热重载不中断已有连接。
- **Age 加密配置保护（`internal/agecrypt`）**：内置标准 `filippo.io/age` 加密引擎，支持 X25519 公私钥（`age1...` / `AGE-SECRET-KEY-1...`）与口令加密，兼容二进制与 ASCII Armor 文本格式；导入或刷新加密订阅时自动透明解密，私钥仅存于本机且永不随配置导出。
- **全平台最小权限与隐私承诺**：无广告、零后台数据收集、零隐蔽遥测；Android 端移除多余高危权限（已剔除 `REQUEST_INSTALL_PACKAGES`）。
- **桌面端 TUN 稳定性与托管分流模式**：内置 Windows/macOS/Linux 预置权限与 TUN 稳定性保障，默认启用托管分流模式（AI、流媒体、开发、直连、其他流量），安装后开箱即用。

### 2. 深度内存与功耗优化 · 真连接测速默认对齐 Bettbox
- **原生 Go + GPU 界面（MyGo）**：无 Chromium / WebView 内存膨胀，跨 Windows、macOS、Linux、Android 一套代码。
- **桌面端常驻低占用（`memlimit.go`、`memtrim_windows.go`）**：支持深度低内存常驻模式（`64 MB` 软堆上限、`GOGC=30`）与隐藏托盘后调用 Windows `K32EmptyWorkingSet` 主动回收工作集。
- **移动端 Doze 休眠与智能自动启停（`PowerGuard.kt`）**：监听 Android Doze 休眠状态与息屏空闲计时器，长时间无代理流量自动降载省电。
- **真连接测速地址**：默认切换为 Bettbox 同款 `https://www.gstatic.com/generate_204`，设置页内置 5 组常用真连接地址预设（`gstatic 204`、`apple 204`、`google 204`、`cloudflare 204`、`apple html`）一键切换。

### 3. 非阻塞双重校验与极端网络边界容错
- **配置解析与校验直通内核（`internal/core/dual_validate.go`）**：
  1. **第一重（毫秒级纯 Go 静态预检）**：在触碰磁盘与内核前拦截空配置、YAML 语法错误及非法代理模式，不阻塞 UI 主线程。
  2. **第二重（直通 Mihomo 内核校验）**：后台异步通过 `mihomo -t` 与运行中内核热重载校验。
- **最近可用配置快照回滚（`config.lastgood.yaml`）**：每次成功加载均原子持久化最近可用配置，便于极端异常下安全回滚。
- **弱网/极端网络容错（`internal/provider/store.go`）**：订阅拉取支持 3 次指数退避重试（瞬时超时 / TLS / 5xx 自动重试），失败时保留上次可用订阅不破坏当前运行态。

### 4. 卡片样式节点显示 & 右键导出单个节点到剪贴板
- **列表 / 卡片双视图切换（`ui_node_export.go`）**：在总控「节点抽屉」与「提供商节点列表」中均可一键切换紧凑多列卡片视图，完全沿用当前皮肤配色与圆角规范。
- **右键导出单个节点到剪贴板（`internal/provider/share.go`）**：右键任意节点（列表行或卡片）可直接执行：
  - **导出节点链接（URI）**：支持 `ss://`、`ssr://`、`vmess://`、`vless://`、`trojan://`、`hysteria://`、`hysteria2://`、`tuic://`、`anytls://`、`socks5://`、`http://`、`wireguard://`
  - **导出节点 YAML**：输出干净的单节点 Mihomo YAML 配置片段
  - **快捷操作**：复制节点名称、单节点延迟测速、直达工具箱检测出口 IP 或流媒体解锁。

### 5. 主页实时 IP「网络检测」卡片 · 全端 1:1 Bettbox 视觉工具箱 · 全栏丝滑动效 & 27 套内置皮肤
- **主页实时「网络检测」IP 卡片（`ui_ip_detect.go`）**：桌面端与移动端主页同步新增类 Bettbox 实时出口 IP 卡片（国旗徽章 + 实时 IP + 隐私遮罩开关 + 机房风险警告 + 手动刷新 + 一键查看完整 IP 详情），切换接管、模式或出口节点时自动刷新。
- **全量 1:1 Bettbox Bento 网格与 12 项独立视觉工具页（`ui_toolbox.go`、`ui_toolbox_views.go`、`ui_toolbox_charts.go`）**：桌面与移动端共用 Bento 网格（支持宽/高/标准卡片自定义与重置）和 12 项独立全页工作台——内置 GPU 绘制 **240° 半圆网速仪表盘**（延迟/抖动/下载/上传三阶段进度 + 出站节点/路由规则/测速服务器信息卡 + 历史记录）、**三模式路由追踪**（快速 / 标准 / 持续 + 逐跳耗时卡片）、**流量统计环形图（Donut Ring）**、**流媒体解锁卡片墙**、**Ping 延迟柱状图** 等全量视觉组件。
- **全栏统一主页级丝滑切换动画（`ui_motion.go`）**：顶部标签栏滑块采用共享元素匹配几何滑动（Matched Geometry），桌面/移动端全部页面切换、设置分组切换、分段胶囊与工具箱详情进退全部对齐主页卡片同款缓动曲线（完整遵循静默皮肤设置）。
- **27 套内置本地皮肤（含原创「深海游鱼」）**：内置原项目 `21stware/bowel` 全部 26 套皮肤 + FishLine 原创 **「深海游鱼 (Fish Ocean)」** 海洋主题，免联网即点即换，并适配全机型 Android 全面屏边缘到底栏自适应。

| 标签 | 功能栏目 | 核心能力 |
| --- | --- | --- |
| `NET` | **网速测试** | 240° 半圆 GPU 仪表盘，三阶段实时测量延迟、抖动、下载与上传速率（支持节点预设与历史记录） |
| `ROUTE` | **路由命中诊断** | 诊断指定域名或 IP 命中的用户规则、模板规则集与出口节点 |
| `IP` | **IP 与风险检测** | 探测当前出口 IP、国家/城市、ASN 归属与机房风险评级 |
| `RULE` | **规则 / MRS 查询** | 全文检索用户规则、内置模板与本地已缓存规则集条目 |
| `DNS` | **DNS 查询** | 通过 UDP / DoH 解析 `A`/`AAAA`/`CNAME`/`TXT`/`MX`/`NS`/`HTTPS` 并展示耗时与 TTL |
| `NAT` | **NAT / STUN 检测** | 基于 RFC 5389 双服务器 STUN 探测公网映射与 NAT 类型 |
| `PING` | **本机 Ping** | 多轮 TCP / HTTP 延迟、抖动与丢包率测试 |
| `HOP` | **路由追踪** | 逐跳追踪网络路径与每跳 RTT（Windows 静默执行不闪黑窗） |
| `BW` | **iPerf3 测速** | 调用 `iperf3` 客户端执行带宽基准（支持 `-R` 反向测试，未安装时自动回退 TCP 连通探测） |
| `AGE` | **Age 加密工具** | 一键生成 X25519 公私钥对、加解密配置文本，并支持一键保存私钥至 FishLine 设置 |
| `MEDIA` | **流媒体解锁检测** | 并发检测 OpenAI、Claude、Gemini、Netflix、Disney+、YouTube、TikTok、GitHub Copilot 解锁状态 |
| `STAT` | **流量统计** | 实时速率、今日/本月流量、分路由统计与热点主机排行 |

### 6. CLI / TUI / 守护进程 / 皮肤系统 / MCP 服务
- **命令行与终端界面**：支持 `fishline` 命令行驱动（`--json` 便于脚本集成）、`fishline tui` 终端界面、`fishline daemon` 无界面守护进程。
- **原版皮肤完整保留**：保留原项目 `skins/` 下所有皮肤主题（纸墨 Paper、报刊、荧光、霓虹、Samaritan、Machine 等），主页工具箱栏与卡片节点均随皮肤实时换色。
- **内置 MCP 服务**：`fishline mcp` 支持向 AI Agent 暴露只读状态诊断与需用户确认的配置变更。

---

## OpenWrt / iStoreOS 旁路由插件（`luci-app-fishline`）

将 FishLine 的**多机场无感聚合**、**分服务路由组与多维地区筛选**、**Bettbox 12 项工具箱**与 **[KWall](https://github.com/kiddin9/openwrt-kwall) 国内宽带静默护栏及智能调度**完整移植到家庭软路由/旁路由。底层采用静态编译的单进程 Go 守护服务 `fishline-routerd`（`GOMEMLIMIT=48MiB`，x86_64 实测常驻约 `19 MB` RSS），原生集成 LuCI「**服务 → FishLine**」，支持附着已有 OpenClash / Mihomo 零中断共存，详细部署指南见 [router/README.md](router/README.md)。

### 1. 多机场无感聚合池（告别单配置切换）
- **多订阅同时生效**：自动扫描 `/etc/openclash/config` 与 `/etc/fishline/profiles` 下全部机场订阅（兼容块式/流式 YAML、纯 JSON、内联 `proxy-providers`、URI/Base64 与 Age 加密配置），通过实时 **ON / OFF** 聚合开关与 `↑`/`↓` 优先级排序随时纳入或移除任意机场，无需手动切换整份配置文件。
- **命名防冲突与容错隔离**：跨机场节点自动按确定性规则标记 `[机场名]` 防止重名冲突；自动剔除过期提示/流量横幅等非代理占位节点；单个订阅损坏时自动隔离报错，不连坐其他机场与全网连通性；修改后经代理专项预检 + Mihomo 热重载约 2 秒无感生效。
- **单节点一键导出**：节点页支持列表/卡片双视图、按地区/机场筛选与单节点右键/按钮复制标准分享 URI 或干净单节点 YAML（自动剥离内部 `[机场名]` 后缀）。

### 2. FishLine 路由组与全模式地区 / 机场筛选
- **分服务精细出口**：内置 `AI 服务`、`流媒体`、`开发`、`直连`、`拦截`、`其他流量` 并支持自定义路由组、自定义规则编辑与 **QUIC（UDP 443）拦截**。
- **五种出口策略全覆盖**：每个路由组均支持 `自动选最快`（`url-test`）、`跨机场顺序备选`（`fallback` 链式主备故障切换）、`固定节点`、`跟随默认` 与 `直连`。
- **全模式多选筛选与一键排序**：`自动选最快`、`顺序备选`、`固定节点` 与「节点」页全部内置 **多选地区标签**（自动识别中英文地名及 `GGYHK128` 等紧凑机场代号）、**多选机场筛选**、**按延迟 / 机场排序** 及顺序备选「**`+ 一键加入当前筛选`**」批量填入队列。

### 3. 国内宽带静默护栏（5 项）与智能调度（3 项）
深度吸收 [kiddin9/openwrt-kwall](https://github.com/kiddin9/openwrt-kwall) 针对国内家庭宽带与软路由痛点的核心机制，全部以可视化开关与实时探针状态呈现在控制台「设置 → 国内宽带静默护栏与智能调度」，默认开启且随时可单独微调：

| 类别 | 能力模块 | 核心机制与实测效果 |
| --- | --- | --- |
| **护栏 1** | **防国内私有 HTTPDNS 穿透** | 独立 `nftables` 表 `table inet fishline_guard` 对 26 个国内大厂私有 HTTPDNS IP（80/443 TCP RST / ICMP reject）+ Mihomo DNS 对 18 个 HTTPDNS 域名返回 `rcode://refused`，彻底杜绝 App 绕过 FakeIP；不伤 `223.5.5.5` 等公共 DoH |
| **护栏 2** | **55 项工业级 FakeIP 白名单** | 自动注入 `fake-ip-filter` 覆盖国内支付/微信/网银、STUN/WebRTC、游戏主机（PSN/Xbox/Nintendo）、校园/企业认证与局域网发现，避免 FakeIP 误伤 |
| **护栏 3** | **无 RTC 冷启动裸 IP NTP 急救** | 绕过死锁域名解析，启动与断电恢复时直接通过裸 IP（`203.107.6.88` / `119.29.29.29`，3 秒超时）校时，配合 UDP 123 与 15 个 NTP 域名 `DIRECT` 及 `/etc/hotplug.d/ntp/30-fishline-resync`，解决无电池软路由重启证书全挂问题 |
| **护栏 4** | **国内双栈保留 + 海外去 AAAA** | 保留国内域名正常 IPv6 双栈访问，同时自动为海外代理 DNS 附加 `#默认&disable-ipv6=true`，防止无 IPv6 出口节点触发 20 秒连接卡顿 |
| **护栏 5** | **动态公网 `/24` 隐私 ECS** | 自动探测宽带真实公网 IPv4 并截断为 `/24` 注入国内 DoH（`#ecs=x.x.x.0/24&ecs-override=true`），严格拒绝 RFC1918 私网与运营商 `100.64.0.0/10` CGNAT 污染，海外 DNS 绝不透传本地 IP |
| **调度 1** | **AI 粘性防风控池** | 为 `AI 服务` 路由组自动切换至 `https://chat.openai.com/cdn-cgi/trace` 探活、拉高切换容差 `tolerance: 30000` 并自动排除 `HK/MO/CN/RU/BY/IR/KP` 高风险地区，减少频繁切 IP 导致的降智与封号 |
| **调度 2** | **Hysteria2 端口跳跃自动补全** | 检测到多端口 `ports` 但未声明跳跃间隔的 Hysteria2 节点时，自动注入 `hop-interval: 30`，缓解 UDP QoS 限速 |
| **调度 3** | **BT / Tracker 防封号直连** | 自动在规则前置插入 `DST-PORT,6881-6889` 及 12 个公共 Tracker 域名后缀 `DIRECT`，避免 BT 流量误走机场节点触发封禁 |

### 4. 旁路由内置 12 项 Bettbox 工具箱 & 一键安装
- **完整工具箱上路由**：无需在手机或电脑装客户端，直接在软路由控制台运行真连接网速测试、**Scamalytics 实时 IP 风险与 5 大黑名单检测**、流媒体与 AI 解锁检测、路由命中诊断、DNS/NAT/Ping/路由追踪与 Age 加密工具，内置纸墨 / 深海浅海 / 深海深渊 3 套皮肤并适配手机端全面屏底部导航。
- **一键安装（OpenWrt / iStoreOS SSH）**：

```sh
# x86_64 软路由（N100 / J4125 / 虚拟机等）
wget -O /tmp/luci-app-fishline.ipk https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-x86_64.ipk
opkg install --force-reinstall /tmp/luci-app-fishline.ipk

# ARM64 软路由（NanoPi R2S/R4S/R5S/R6S / MT7981 / MT7986 / 树莓派等）
wget -O /tmp/luci-app-fishline.ipk https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-aarch64_generic.ipk
opkg install --force-reinstall /tmp/luci-app-fishline.ipk
```

---

## 项目分层架构

```text
FishLine/
├── cmd/
│   └── fishline-routerd/ # OpenWrt / iStoreOS 旁路由单进程守护服务入口
├── internal/
│   ├── brand/            # 品牌标识、GitHub 仓库、真连接预设与声明的单一来源
│   │   └── logo/         # 嵌入式像素风 FishLine Logo 与最近邻缩放托盘渲染
│   ├── agecrypt/         # Age v1（X25519 / 口令）配置加解密引擎
│   ├── toolbox/          # 12 项工具箱诊断、加密、解锁与统计后端
│   ├── routerd/          # 旁路由后端（多机场聚合、路由组编译、KWall 宽带护栏/调度、嵌入 Web UI）
│   ├── model/            # 零 UI 依赖的纯视图模型契约
│   ├── core/             # Mihomo 侧车进程管理、双重校验与 config.lastgood.yaml 快照
│   ├── provider/         # 弱网重试拉取、Age 透明解密与单节点 URI/YAML 导出
│   ├── routes/           # 开箱即用托管分流模板与用户规则
│   ├── ruleset/          # 规则集解析与实时匹配器
│   ├── settings/         # 可移植配置与本机私有密钥隔离存储
│   └── droidvpn/         # Android VpnService、快捷开关磁贴与 Doze PowerGuard.kt
├── router/               # OpenWrt LuCI 菜单/ACL、procd init、NTP hotplug 与纯 Python IPK 打包器
├── process/              # 独立 stdlib-only 请求处理子模块
├── skins/                # 原始皮肤资源包（零改动保留）
├── app_*.go              # 模块化拆分的应用生命周期、配置、动作、提供商、工具箱与 MCP
└── ui_*.go               # 模块化拆分的原生 GPU 界面（主页、卡片节点、右键导出、工具箱、设置）
```

详细架构设计请参阅 [docs/architecture.md](docs/architecture.md)。

---

## 本地构建与测试

### 环境要求
- **Go 1.25+**（当前已在 `go1.27.3 windows/amd64` 编译验证）
- 如需本地运行完整代理，请先执行 `scripts/fetch-core.sh` 或将 `mihomo.exe` 放入 `resources/`

### 编译命令

```bash
# 1. 编译 FishLine 主程序（桌面端 + CLI）
go build -o build/fishline.exe .       # Windows
go build -o build/fishline .           # macOS / Linux

# 2. 编译独立 process 子模块
go build -C process ./...

# 3. 交叉编译并打包 OpenWrt / iStoreOS 旁路由插件（x86_64）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/fishline-routerd-amd64 ./cmd/fishline-routerd
python3 router/build_ipk.py --binary build/fishline-routerd-amd64 --rootfs router/openwrt --out build/luci-app-fishline-x86_64.ipk --version 0.1.6 --arch x86_64

# 4. CLI 冒烟验证
./build/fishline.exe --help
./build/fishline.exe version
```

### 运行核心单元测试

```bash
go vet ./...
go test ./internal/brand/... ./internal/agecrypt/... ./internal/model/... \
        ./internal/toolbox/... ./internal/routerd/... ./internal/settings/... \
        ./internal/provider/... ./internal/routes/... ./internal/i18n \
        ./internal/droidvpn ./internal/iosvpn ./internal/nowindow
```

---

## 致谢（Acknowledgements）

- **[Bowel](https://github.com/21stware/bowel)**：向原作者的开创性探索与贡献致敬
- **[Bettbox](https://github.com/appshubcc/Bettbox)**：项目起源于优秀的开源项目 Bettbox，向原作者的开创性探索与贡献致敬
- **[KWall](https://github.com/kiddin9/openwrt-kwall)**：感谢 KWall 对国内宽带静默护栏（防 HTTPDNS 穿透、FakeIP 白名单、无 RTC NTP 急救、国内双栈去 AAAA、隐私 ECS）与 AI 粘性/BT 防封号调度的开创性工程实践
- **[Mihomo](https://github.com/MetaCubeX/mihomo)**：强大灵活的核心驱动
- **[Contributors](https://github.com/FFreshFish/FishLine/graphs/contributors)**：感谢所有为 FishLine 贡献代码、反馈问题与参与社区建设的伙伴们
  - **[FFreshFish](https://github.com/FFreshFish)** — 项目发起人与维护者
  - **Antigravity** — 架构分层优化、Age 加密配置保护、12 项工具箱、卡片节点视图、右键单节点导出、皮肤动效菜单、TUN 共存优先级、OpenWrt 旁路由插件与自动化发布流
  - **Codex** — 联合开发与代码迭代贡献者
- 同时感谢以下开源项目的启发与参考：[FlClash](https://github.com/chen08209/FlClash)、[Zashboard](https://github.com/Zephyruso/zashboard)、[CMFA](https://github.com/MetaCubeX/ClashMetaForAndroid)、[Sparkle](https://github.com/xishang0128/sparkle)、[SFA](https://github.com/SagerNet/sing-box-for-android)、[HUSI](https://github.com/xchacha20-poly1305/husi)、[V2rayN](https://github.com/2dust/v2rayN)、[Bett-rules](https://github.com/appshubcc/bett-rules)

---

## 免责声明（Disclaimer）

> 本软件为开源免费软件，仅供网络技术学习交流、路由调试与个人非商业测试研究使用，请严格遵守您所在国家或地区的法律法规，**严禁将本软件用于任何非法用途**。
>
> 本软件本身不提供任何代理节点、订阅或网络接入服务；任何代理节点、订阅配置及第三方代理服务商的行为与内容均与本软件及开发者无关。使用或继续运行本软件即代表您已完全知晓、理解并自愿承担全部使用风险；如您不同意本声明，请立即停止使用并退出本软件。

---

## 开源协议（License）

- 本项目基于 [21stware/bowel](https://github.com/21stware/bowel)（`d25e1800d72c7246ef4447d8705f613aef939e99`）修改重构，遵循原项目 [PolyForm Noncommercial 1.0.0](LICENSE) 许可证（`Copyright (c) 2026 Willingforce LLC`）；`process/` 模块保持双许可（`GPL-3.0-only OR PolyForm-Noncommercial-1.0.0`），`mihomo` 内核与移动端桥接组件遵循 `GPL-3.0-only`。

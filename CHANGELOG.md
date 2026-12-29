# 更新内容

每个发布的版本都要有一节，标题写成 `## [版本号] - 日期`，内容是 `- ` 开头的条目。
它随 FishLine 应用打包，显示在客户端「更新内容」窗口里；每次发布新版本时同步追加当前版本的更新说明。

## [0.1.6] - 2026-12-29

- **新增 OpenWrt / iStoreOS 旁路由插件板块（`luci-app-fishline` + `fishline-routerd`）**：单进程轻量 Go 守护进程（`GOMEMLIMIT=48MiB`，实测常驻约 `19 MB` RSS）+ 原生 LuCI 菜单（`服务 → FishLine`），支持附着现有 OpenClash / Mihomo 零中断共存或独立托管，并接入 GitHub Actions 自动构建 `x86_64` 与 `aarch64_generic` 双架构 `.ipk` 直链安装包。
- **旁路由多机场无感聚合池（告别单配置切换）**：自动发现 `/etc/openclash/config` 与 `/etc/fishline/profiles` 下全部订阅（支持块式/流式 YAML、纯 JSON、内联 `proxy-providers`、URI/Base64 与 Age 加密配置），提供机场实时 ON/OFF 聚合开关、优先级拖拽排序（`↑`/`↓`）、单机场损坏隔离与自动过滤过期/信息横幅节点、确定性 `[机场名]` 防冲突命名、单节点 URI/YAML 一键导出与代理预检热重载（~2 秒生效）。
- **旁路由 FishLine 路由组与全模式地区/机场筛选**：内置 `AI 服务`、`流媒体`、`开发`、`直连`、`拦截`、`其他流量` 并支持自定义路由组与 QUIC（UDP 443）拦截；完整支持 `自动选最快`、`跨机场顺序备选`、`固定节点`、`跟随默认`、`直连` 五种出口模式，并在全部出口模式与节点页内置多选地区标签（覆盖紧凑代号识别如 `GGYHK128`）、多选机场筛选、按延迟/机场排序及「`+ 一键加入当前筛选`」顺序备选填充。
- **集成 KWall 国内宽带静默护栏（5 项）与智能调度（3 项）**：
  - **5 项宽带静默护栏**：独立 `nftables` 链（`table inet fishline_guard`）+ Mihomo DNS `rcode://refused` 拦截国内 26 个私有 HTTPDNS IP 与 18 个域名（不影响 `223.5.5.5` 等公共 DoH）；内置 55 项工业级 FakeIP 白名单；无 RTC 设备冷启动裸 IP NTP 急救（`203.107.6.88` / `119.29.29.29` + UDP 123 / 15 个 NTP 域名直连 + `/etc/hotplug.d/ntp/30-fishline-resync`）；国内双栈保留 + 海外代理自动去除 `AAAA`（`#默认&disable-ipv6=true`）；动态探测公网 IPv4 并仅向国内 DoH 注入 `/24` 隐私 ECS（自动剔除 RFC1918 与 `100.64.0.0/10` CGNAT 内网地址）。
  - **3 项智能调度策略**：AI 粘性防风控池（`chat.openai.com/cdn-cgi/trace` 探活、`tolerance: 30000`，自动排除 HK/MO/CN/RU/BY/IR/KP 风险区）；Hysteria2 多端口跳跃节点自动补全 `hop-interval: 30`；BitTorrent（`6881-6889`）与 12 个公共 Tracker 域名后缀直连防机场封号。
- **旁路由内置 12 项 Bettbox 工具箱与 Scamalytics IP 风险检测**：直接在软路由 Web 控制台运行真连接网速测试、Scamalytics 风险评分与黑名单检查、流媒体/AI 解锁检测、DNS/NAT/Ping/路由追踪、Age 加密工具与实时流量统计，支持纸墨、深海浅海与深海深渊 3 套皮肤并自适应桌面与手机端。

## [0.1.5] - 2026-12-29

- **IP 详细信息按 Bettbox 多数据源全面升级**：新增 Scamalytics 实时深度风险解析，完整展示 **风险评分进度条**、**机房或代理判定（优质原生 IP / 数据中心 / 住宅代理）**、**5 项外部黑名单标记**（`Firehol`、`IP2ProxyLite`、`IPsum`、`Spamhaus`、`X4Bnet Spambot`）、**6 项代理类型识别**（`匿名 VPN`、`Tor 出口节点`、`服务器`、`公共代理`、`Web 代理`、`搜索引擎爬虫`）、**国家/地区 + 省份/城市 + ASN + 运营商** 双栏详情卡片及底部真实 **数据来源** 标识；同时支持按数据源（`Scamalytics` / `ip-api.com` / `GeoJS` / `IPIP 国内`）切换与任意 IP 手动查询，首页点击「网络检测」卡片可直接进入 Bettbox 风格 IP 详情页。
- **设置页「关于」下方新增「免责声明」栏目**：桌面端与移动端设置列表在「关于」正下方新增独立「免责声明」栏目，完整呈现开源免费与非商业个人测试使用声明，并提供「不同意并退出」入口。
- **客户端「更新内容」全面整理**：移除早期上游 `0.5.x` 历史记录，从 FishLine `0.1.0` 起完整补齐 `0.1.0` 至 `0.1.5` 全版本更新日志。
- **GitHub 仓库文档完善**：在中英文 `README` 中补充 [Bowel](https://github.com/21stware/bowel)、[Bettbox](https://github.com/appshubcc/Bettbox)、[Mihomo](https://github.com/MetaCubeX/mihomo) 与社区生态致谢，以及完整免责声明。

## [0.1.4] - 2026-12-29

- **全应用菜单、子菜单与可展开栏目同步皮肤样式与动效**：将 `测速`、`更多`、`＋ 筛选 → 地区` 等全部下拉/级联菜单及节点右键菜单切换为 GPU 绘制的皮肤浮层菜单，实时同步当前皮肤底色、边框、圆角、阴影、危险色与弹入/淡出动效，按钮箭头支持打开态平滑翻转。
- **二级栏与折叠区丝滑过渡**：路由组「`出口` / `规则`」新增共享元素滑动下划线与内容渐显过渡；提供商与路由组详情切换、分组卡片展开及首页「`开发者配置`」折叠区全部接入平滑展开/收起动画（自动尊重静态皮肤开关）。
- **TUN 与系统代理共存防冲突与优先接管**：
  - 混合端口（`7899`）或 TUN 本地 DNS 端口（`1053`）被 v2rayN / Bettbox 等软件占用时，FishLine 自动切换至空闲共存端口，告别端口冲突启动失败；
  - Windows TUN 独立使用 `"FishLine"` 虚拟网卡名与 `198.19.248.1/30` 专属网段，并通过提权 `iphlpapi` 将网卡跃点数锁定为 **`1`**，确保多代理并存时路由优先级由 FishLine 接管；
  - 当其他代理软件清除系统代理或退出遗留失效回环代理时，FishLine 自动优先重新接管系统代理；仅开 TUN 时自动清理残留的失效回环代理。

## [0.1.3] - 2026-12-28

- **Android 永久正式签名升级**：启用独立永久发布证书签名并严格递增 `versionCode`，自 `v0.1.3` 起所有后续版本均可直接覆盖安装升级，不再出现「软件包冲突」且完整保留订阅与配置。
- **网速测试 1:1 对齐 Bettbox 引擎与仪表盘修复**：修复桌面端与手机端点击「开始测速」无响应/无动画问题；采用真实延迟/抖动/下载/上传三阶段测速流程与多测速节点预设（Cloudflare、Apple、CF 25MB、自定义），修复空闲状态仪表盘居中向量破折号偏移问题。
- **手机端 IP 检测修复**：修复 Android 端内部自连代理 HTTP 407 鉴权缺失导致的 IP 检测超时问题，并接入 7 源并发竞速（国际 + 国内回退），点击刷新即刻响应。

## [0.1.2] - 2026-12-28

- **主页实时「网络检测」IP 卡片**：桌面端与移动端主页同步新增类 Bettbox 实时出口 IP 卡片（国旗徽章、实时 IP、隐私遮罩、风险提醒与手动刷新），切换模式或节点自动刷新。
- **1:1 Bettbox Bento 网格与 12 项独立视觉工具页**：全端同步 Bento 网格自定义布局与 12 项独立全页工具，内置 240° 半圆 GPU 网速仪表盘、三模式路由追踪、流量统计环形图、流媒体解锁卡片墙与 Ping 延迟柱状图。
- **全栏统一主页级丝滑切换动画**：顶部标签栏共享元素滑块与桌面/移动端全部页面、设置分组、分段控件及工具箱进退过渡全部对齐主页卡片缓动曲线。
- **GitHub 中英文展示图更新**：更新 `README.md` 与 `README.zh-CN.md` 跨平台界面横幅。

## [0.1.1] - 2026-12-28

- **Android 底部导航栏全机型自适应优化**：底部栏全面铺满屏幕底边并自动适配全面屏手势条与三键导航栏。
- **移动端新增完整工具箱栏目**：对齐 Bettbox 移动端工具箱布局与全量工具页。
- **内置 27 套本地皮肤 & 全新「深海游鱼」海洋主题**：将原项目全部 26 套皮肤与原创 **深海游鱼（Fish Ocean）** 主题直接打包进「我的皮肤」，取消联网皮肤库，免联网即点即换。
- **iOS 未签名 IPA 自动构建**：完善 macOS Runner 打包流，内置 `PacketTunnel.appex` VPN 扩展与小组件。

## [0.1.0] - 2026-12-28

- FishLine 初始独立发布版本，基于 [21stware/bowel](https://github.com/21stware/bowel)（`d25e1800`）修改，并参考 [appshubcc/Bettbox](https://github.com/appshubcc/Bettbox) 重塑工具箱、加密配置与节点交互体验。
- 全仓库品牌重命名为 **FishLine**（Go 模块路径 `github.com/FFreshFish/FishLine`、Bundle ID `dev.fishline.app` / `com.fishline.app`、URL Scheme `fishline://`、环境变量 `FISHLINE_*`、关于页开源仓库信息与中英文 README）。
- 更换为新的像素风 **FishLine** Logo（桌面图标、托盘图标、应用内 Logo、Android 自适应图标与 TV Banner、iOS Widget Symbol），并完整保留原项目全部皮肤主题（`skins/` 零改动）。
- 新增 **Age 加密配置保护**（`internal/agecrypt`）：支持 X25519 公私钥与口令加解密，导入/刷新加密订阅自动透明解密，私钥仅存于本机。
- 强化 **最小权限、无广告、零遥测** 与 **内存/功耗优化**：移除 Android 多余权限；桌面端新增低内存常驻模式（`64 MB` / `GOGC=30`）与 Windows 工作集回收（`K32EmptyWorkingSet`）；Android 端新增 Doze 休眠与空闲自动启停守卫（`PowerGuard.kt`）；默认真连接测速地址改为 `https://www.gstatic.com/generate_204` 并内置 5 组预设。
- 新增 **配置双重校验与弱网容错**：纯 Go 静态预检 + 直通 Mihomo 内核校验、原子化 `config.lastgood.yaml` 回滚快照、订阅拉取指数退避重试。
- 新增 **卡片样式节点显示** 与 **右键导出单个节点到剪贴板**（支持标准分享 URI 与干净 Mihomo YAML，覆盖节点抽屉与提供商页面）。
- 新增 **12 项 Bettbox 工具箱**（网络测速、路由命中诊断、IP 与风险检测、规则/MRS 查询、DNS 查询、NAT/STUN 检测、本机 Ping、路由追踪、iPerf3 测速、Age 加密工具、流媒体解锁检测、流量统计），同时接入主页模板底栏与独立「工具箱」标签页。
- 架构优化：抽离 `internal/brand`、`internal/brand/logo`、`internal/model`、`internal/agecrypt`、`internal/toolbox`，并按职责拆解根目录超大文件。

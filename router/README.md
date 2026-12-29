# FishLine OpenWrt / iStoreOS 旁路由插件（`luci-app-fishline`）

将 **FishLine** 的多机场无感聚合、分服务路由组与多维地区筛选、**Bettbox 12 项工具箱** 以及 **[KWall](https://github.com/kiddin9/openwrt-kwall) 国内宽带静默护栏与智能调度** 带到 OpenWrt / iStoreOS 软路由。

- **单进程极简架构**：静态编译 Go 守护服务 `fishline-routerd`（内置 Web 静态资源，零外部运行时依赖，`GOMEMLIMIT=48MiB`，x86_64 实测常驻约 `19 MB` RSS）。
- **零中断共存**：默认附着已运行的 OpenClash / Mihomo 控制器与 TUN/TPROXY 链路，不破坏原有宽带/局域网拓扑；也支持纯独立托管模式。
- **原生 LuCI 集成**：安装后自动出现在 LuCI「**服务 → FishLine**」，同时提供独立响应式的 `http://<旁路由IP>:9098` 控制台（桌面/手机端自适应）。

---

## 一键安装

从 [GitHub Releases](https://github.com/FFreshFish/FishLine/releases/latest) 下载对应架构的 `.ipk`：

```sh
# x86_64 软路由（N100 / J4125 / VMware / PVE / iStoreOS x86）
wget -O /tmp/luci-app-fishline.ipk \
  https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-x86_64.ipk
opkg install --force-reinstall /tmp/luci-app-fishline.ipk

# ARM64 软路由（NanoPi R2S/R4S/R5S/R6S / MT7981 / MT7986 / 树莓派）
wget -O /tmp/luci-app-fishline.ipk \
  https://github.com/FFreshFish/FishLine/releases/latest/download/luci-app-fishline-aarch64_generic.ipk
opkg install --force-reinstall /tmp/luci-app-fishline.ipk
```

安装完成后服务会自动启用并启动（`/etc/init.d/fishline`）：

- **LuCI 入口**：登录 OpenWrt / iStoreOS 管理后台 → **服务 → FishLine**
- **独立入口**：浏览器访问 `http://<旁路由IP>:9098`

---

## 核心功能模块

### 1. 多机场无感聚合池（`提供商`）
- 自动发现 `/etc/openclash/config` 与 `/etc/fishline/profiles` 下全部配置与订阅文件（兼容块式/流式 YAML、纯 JSON、内联 `proxy-providers`、节点分享 URI/Base64 与 Age 加密文件）。
- 随时点击 **ON / OFF** 启用或停用任意机场、使用 `↑`/`↓` 调整机场优先级，所有已启用机场的节点自动汇总至路由组，**彻底告别单配置文件切换**。
- 自动为节点附加确定性 `[机场名]` 防冲突标识，自动过滤过期/剩余流量等非代理占位横幅，单个订阅解析失败自动隔离不影响全网，热重载前执行快速代理预检（约 2 秒无感生效）。

### 2. FishLine 路由组与多维地区 / 机场筛选（`路由组`）
- 内置 `AI 服务`、`流媒体`、`开发`、`直连`、`拦截`、`其他流量` 与自定义路由组，支持单组 **QUIC（UDP 443）拦截**。
- 支持 5 种出口模式：`自动选最快`、`顺序备选`（跨机场主备故障自动转移）、`固定节点`、`跟随默认`、`直连`。
- 全部出口模式与节点页均支持 **多选地区标签**（自动识别中英文地名及 `GGYHK128` 等紧凑机场代号）、**多选机场筛选**、**延迟/机场排序** 与顺序备选「`+ 一键加入当前筛选`」。

### 3. 国内宽带静默护栏（5 项）与智能调度（3 项）（`设置`）
参考 [kiddin9/openwrt-kwall](https://github.com/kiddin9/openwrt-kwall) 实现，可在控制台随时单项开关并实时查看生效状态与拦截计数：

1. **防国内私有 HTTPDNS 穿透**：独立 `nftables` 链 `table inet fishline_guard` 拦截 26 个国内大厂私有 HTTPDNS IP（80/443 TCP RST / ICMP reject）+ Mihomo DNS 对 18 个 HTTPDNS 域名返回 `rcode://refused`（不误伤 `223.5.5.5` 等公共 DoH）。
2. **55 项工业级 FakeIP 白名单**：自动注入 `fake-ip-filter` 覆盖支付/网银、STUN/WebRTC、游戏主机与局域网服务。
3. **无 RTC 冷启动裸 IP NTP 急救**：冷启动直接请求裸 IP 授时（`203.107.6.88` / `119.29.29.29`，3 秒超时），同时放行 UDP 123 与 15 个 NTP 域名直连，并注册 `/etc/hotplug.d/ntp/30-fishline-resync`。
4. **国内双栈保留 + 海外去 AAAA**：保留国内 IPv6 访问，自动给海外代理 DNS 注入 `#默认&disable-ipv6=true` 避免 IPv6 握手卡顿。
5. **动态公网 `/24` 隐私 ECS**：实时获取真实公网 IPv4（严格剔除 RFC1918 与 `100.64.0.0/10` CGNAT），仅向国内 DoH 注入 `/24` 截断 ECS。
6. **AI 粘性防风控池**：`AI 服务` 组探活切换至 `https://chat.openai.com/cdn-cgi/trace`，容差拉高至 `tolerance: 30000`，自动排除 `HK/MO/CN/RU/BY/IR/KP`。
7. **Hysteria2 多端口跳跃补全**：自动为带 `ports` 的 Hysteria2 节点补全 `hop-interval: 30`。
8. **BT / Tracker 防封号直连**：前置 `DST-PORT,6881-6889` 与 12 个公共 Tracker 后缀 `DIRECT`。

### 4. 12 项 Bettbox 工具箱 & Scamalytics IP 风险检测（`工具箱`）
内置网速测试、Scamalytics 实时 IP 风险与 5 大黑名单检查、流媒体/AI 解锁检测、路由命中诊断、规则查询、DNS 查询、NAT/STUN 检测、本机 Ping、路由追踪、iPerf3、Age 加密工具与实时流量统计。

---

## 目录与打包结构

```text
cmd/fishline-routerd/                                    # 守护进程主入口
internal/routerd/                                        # 后端逻辑与嵌入 Web UI
├── config.go                                            # UCI/JSON 配置与 OpenClash 自动发现
├── profiles.go                                          # 多机场扫描、聚合编译、地区识别与单节点导出
├── routes_mgr.go                                        # FishLine 路由组管理与代理预检热重载
├── guardrail.go                                         # KWall 5 项宽带护栏 + 3 项智能调度 + nftables 控制
├── mihomo.go                                            # Mihomo External Controller 客户端
├── server.go                                            # HTTP/SSE API 与静态资源服务
└── web/                                                 # 单页响应式控制台（纸墨/深海浅海/深海深渊）
router/
├── build_ipk.py                                         # 零依赖纯 Python OpenWrt .ipk 打包脚本
├── DESIGN.md                                            # 旁路由架构设计说明
└── openwrt/
    ├── etc/config/fishline                              # UCI 默认配置
    ├── etc/init.d/fishline                              # procd 守护脚本（含冷启动裸 IP NTP 急救）
    ├── etc/hotplug.d/ntp/30-fishline-resync             # NTP 校时后自动触发护栏/ECS 同步
    ├── usr/share/luci/menu.d/luci-app-fishline.json     # LuCI 菜单注册（服务 → FishLine）
    ├── usr/share/rpcd/acl.d/luci-app-fishline.json      # LuCI RPCD 权限声明
    └── www/luci-static/resources/view/fishline/main.js  # LuCI 嵌入式控制台视图
```

---

## 本地交叉编译与打包 `.ipk`

```bash
# 1. 编译 x86_64 静态二进制并打包
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" \
  -o build/fishline-routerd-amd64 ./cmd/fishline-routerd
python3 router/build_ipk.py \
  --binary build/fishline-routerd-amd64 \
  --rootfs router/openwrt \
  --out build/luci-app-fishline-x86_64.ipk \
  --version 0.1.6 --arch x86_64

# 2. 编译 aarch64_generic 静态二进制并打包
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" \
  -o build/fishline-routerd-arm64 ./cmd/fishline-routerd
python3 router/build_ipk.py \
  --binary build/fishline-routerd-arm64 \
  --rootfs router/openwrt \
  --out build/luci-app-fishline-aarch64_generic.ipk \
  --version 0.1.6 --arch aarch64_generic
```

---

## 常用运维与核验命令（路由器 SSH）

```sh
# 查看服务状态与常驻内存
/etc/init.d/fishline status
grep -E 'Name|VmRSS' /proc/$(pidof fishline-routerd)/status

# 查看实时护栏与智能调度状态
wget -qO- http://127.0.0.1:9098/api/guardrails

# 查看独立 nftables HTTPDNS 拦截表与命中计数
nft list table inet fishline_guard

# 卸载（自动清理服务与 nftables 表）
opkg remove luci-app-fishline
```

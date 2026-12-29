'use strict';

const state = {
  tab: 'home',
  skin: localStorage.getItem('fishline_skin') || 'ocean-light',
  overview: null,
  routesData: null,
  activeRouteId: 'ai',
  routeSubTab: 'exit', // 'exit' | 'rules'
  routeNodeFilter: '',
  routeProvFilter: '', // optional provider quick filter in order/fixed views
  routeRegFilter: [],  // multi-select region filter in order/fixed views
  routeNodeSort: 'provider', // 'provider' | 'delay'
  nodeProvFilter: '',
  nodeRegFilter: [],
  guardrails: null,
  guardBusy: false,
  proxies: null,
  activeGroup: '',
  nodeListMode: false,
  providers: [],
  providerBusy: {},
  ipMasked: false,
  ipData: null,
  ipDirectData: null,
  ipSource: 'scamalytics',
  activeTool: '',
  speedSource: null,
  speedState: { phase: 'idle', live: 0, down: 0, up: 0, ping: 0, jitter: 0, server: 'apple', customUrl: '' },
  downHistory: new Array(36).fill(0),
  upHistory: new Array(36).fill(0),
  ctxNode: null,
};

const TOOLS = [
  { id: 'speedtest', name: '网速测试', desc: '延迟 / 抖动 / 下行 / 上行三阶段测速仪表盘', icon: '⚡', color: '#0e86d4', wide: true },
  { id: 'ip_lookup', name: 'IP 与风险检测', desc: 'Bettbox Scamalytics 评分、5项黑名单与6项代理类型', icon: '🌐', color: '#137a63', wide: true },
  { id: 'media_unlock', name: '流媒体与 AI 解锁', desc: 'OpenAI / Claude / Gemini / Netflix / YouTube / TikTok', icon: '🎬', color: '#be336a', wide: false },
  { id: 'route_trace', name: '路由命中诊断', desc: '实时分析域名或 IP 命中的 Mihomo 规则与出站节点', icon: '🧭', color: '#6649bf', wide: false },
  { id: 'dns_query', name: 'DNS 查询', desc: 'UDP 与 DoH 加密解析，查看记录值与 TTL', icon: '🔎', color: '#0d7c7a', wide: false },
  { id: 'nat_test', name: 'NAT / STUN 检测', desc: 'RFC 5389 双 STUN 节点判定 Cone / Symmetric NAT', icon: '🛡', color: '#c57f0a', wide: false },
  { id: 'local_ping', name: '本机 Ping 统计', desc: '多次 HTTP 204 / TCP 握手延迟柱状图与抖动', icon: '📶', color: '#2e9e5b', wide: false },
  { id: 'traceroute', name: '路由追踪', desc: '从旁路由直发探测包，逐跳追踪真实路径', icon: '🛰', color: '#2f80ed', wide: false },
  { id: 'iperf', name: 'iPerf3 测速', desc: '调用旁路由内置 iperf3 执行精确 TCP 带宽基准', icon: '🚀', color: '#d9534f', wide: false },
  { id: 'mrs_lookup', name: '规则 / MRS 检索', desc: '检索当前 Mihomo 内存中的全量分流规则条目', icon: '📚', color: '#7b61ff', wide: false },
  { id: 'age_tool', name: 'Age 加密配置', desc: '生成 X25519 公私钥、加解密订阅配置与私钥托管', icon: '🔐', color: '#5c8d20', wide: true },
  { id: 'traffic_stats', name: '实时流量统计', desc: '局域网客户端排行、热点主机与上下行环形统计', icon: '📊', color: '#0e86d4', wide: true },
];

const PROXY_TYPE_ZH = {
  'Anonymizing VPN': '匿名 VPN',
  'Tor Exit Node': 'Tor 出口节点',
  'Server': '服务器',
  'Public Proxy': '公共代理',
  'Web Proxy': 'Web 代理',
  'Search Engine Robot': '搜索引擎爬虫',
  'Datacenter': '数据中心 IP',
  'Proxy / VPN': '代理 / VPN',
};

function $(id) { return document.getElementById(id); }

function esc(s) {
  return String(s == null ? '' : s)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;')
    .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function toast(msg) {
  const el = document.createElement('div');
  el.className = 'toast';
  el.textContent = msg;
  $('toast-wrap').appendChild(el);
  setTimeout(() => el.remove(), 2800);
}

async function api(path, opts = {}) {
  const init = {
    method: opts.method || 'GET',
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
  };
  if (opts.body !== undefined) init.body = JSON.stringify(opts.body);
  const resp = await fetch(path, init);
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`);
  return data;
}

function fmtBytes(n) {
  n = Number(n) || 0;
  if (n < 1024) return `${n} B`;
  const u = ['KB', 'MB', 'GB', 'TB'];
  let v = n / 1024, i = 0;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return `${v.toFixed(v >= 100 ? 0 : 1)} ${u[i]}`;
}

function copyText(text, label) {
  if (!text) return toast('没有可复制的内容');
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(text).then(() => toast(`已复制${label}`)).catch(() => fallbackCopy(text, label));
  } else {
    fallbackCopy(text, label);
  }
}

function fallbackCopy(text, label) {
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  try { document.execCommand('copy'); toast(`已复制${label}`); } catch { toast('复制失败，请手动复制'); }
  ta.remove();
}

/* ---- Skin Management ---- */
function applySkin(skin, persist = false) {
  if (!['paper', 'ocean-light', 'ocean-dark'].includes(skin)) skin = 'ocean-light';
  state.skin = skin;
  document.documentElement.setAttribute('data-skin', skin);
  localStorage.setItem('fishline_skin', skin);
  document.querySelectorAll('.skin-card').forEach(b => b.classList.toggle('active', b.dataset.skin === skin));
  drawSparkline();
  if (state.activeTool === 'speedtest') drawSpeedGauge();
  if (persist) {
    api('/api/config', { method: 'POST', body: { defaultSkin: skin } }).catch(() => {});
    toast(`已切换皮肤：${skin === 'paper' ? '纸墨' : skin === 'ocean-dark' ? '深海游鱼 · 深渊' : '深海游鱼 · 浅海'}`);
  }
}

function cycleSkin() {
  const order = ['paper', 'ocean-light', 'ocean-dark'];
  applySkin(order[(order.indexOf(state.skin) + 1) % order.length], true);
}

/* ---- Navigation ---- */
function switchTab(tab) {
  state.tab = tab;
  document.querySelectorAll('.page').forEach(p => p.classList.toggle('active', p.id === 'page-' + tab));
  document.querySelectorAll('.nav-pill, .bn-item').forEach(b => b.classList.toggle('active', b.dataset.tab === tab));
  if (tab === 'routes') loadRoutes(true);
  if (tab === 'nodes') loadProxies();
  if (tab === 'profiles') loadProviders();
  if (tab === 'settings') { loadSettingsForm(); loadGuardrails(); }
  if (tab === 'toolbox' && !state.activeTool) renderBento();
}

/* ---- Overview & Sparkline ---- */
async function loadOverview() {
  try {
    const ov = await api('/api/overview');
    state.overview = ov;
    if (!localStorage.getItem('fishline_skin') && ov.config?.defaultSkin) {
      applySkin(ov.config.defaultSkin, false);
    }
    $('hdr-ver').textContent = 'v' + (ov.brand?.version || '0.1.6');
    $('hdr-sub').textContent = `${ov.system?.hostname || '旁路由'} · ${ov.system?.lanIp || location.hostname}`;
    const ok = !!ov.core?.connected;
    $('core-dot').className = 'dot ' + (ok ? 'ok' : 'err');
    $('core-state-text').textContent = ok ? 'Mihomo 正常' : '内核未连接';
    $('home-core-ver').textContent = ok ? `Mihomo ${ov.core.version || ''}` : 'Mihomo 未连接';
    const enCnt = ov.core?.enabledProviderCount || 0;
    const aggNodes = ov.core?.aggregatedNodes || 0;
    const profNames = (ov.core?.enabledProviders || []).join(' · ');
    $('home-profile-line').innerHTML = enCnt > 0
      ? `已聚合 <strong style="color:var(--ink)">${enCnt}</strong> 个机场（${esc(profNames)}）· 共 ${aggNodes} 节点 · <button class="btn-link" onclick="switchTab('profiles')">管理聚合池</button>`
      : `当前提供商：${esc(ov.core?.activeProfile || '未检测到')} · 共 ${ov.core?.profileCount || 0} 个`;
    $('home-coexist-chip').textContent = ov.config?.mode === 'standalone' ? 'FishLine 独立托管' : '附着 OpenClash 共存';

    const mode = ov.core?.routingMode || 'rule';
    document.querySelectorAll('#mode-seg .seg-btn').forEach(b => b.classList.toggle('active', b.dataset.mode === mode));

    const downRate = ov.core?.downRate || 0;
    const upRate = ov.core?.upRate || 0;
    $('home-down-rate').textContent = fmtBytes(downRate) + '/s';
    $('home-up-rate').textContent = fmtBytes(upRate) + '/s';
    $('home-conns').textContent = ov.core?.activeConns ?? 0;
    $('home-core-mem').textContent = ov.core?.memory ? fmtBytes(ov.core.memory) : '—';

    state.downHistory.push(downRate); state.downHistory.shift();
    state.upHistory.push(upRate); state.upHistory.shift();
    drawSparkline();

    // System card
    const sys = ov.system || {};
    $('sys-os-chip').textContent = sys.osName || 'OpenWrt';
    $('sys-lan').textContent = sys.lanIp || '—';
    $('sys-gw').textContent = sys.gateway || '—';
    $('sys-tun').textContent = sys.tunIface || '未启用';
    $('sys-mem').textContent = sys.memTotalMB ? `${sys.memUsedMB} / ${sys.memTotalMB} MB` : '—';
    $('sys-rss').textContent = sys.daemonRssMB ? `${sys.daemonRssMB.toFixed(1)} MB` : '—';
    $('sys-load').textContent = sys.loadAvg || '—';
    $('coexist-badges').innerHTML = (sys.coexistApps || []).map(a => `<span class="chip chip-muted">${esc(a)}</span>`).join('');

    if (ov.guardrails) {
      state.guardrails = ov.guardrails;
      const gs = ov.guardrails;
      const strip = $('home-guardrail-strip');
      if (strip) {
        const ecsTxt = gs.directEcs24 ? ` · ECS ${gs.directEcs24}` : '';
        const nftTxt = gs.nftActive ? ` · HTTPDNS 拦截 ${gs.httpdnsPackets} 包` : '';
        strip.innerHTML = `<span>🛡 宽带静默护栏 ${gs.activeCount}/${gs.totalCount} 生效中${esc(ecsTxt)}${esc(nftTxt)}</span><span class="muted small">管理 →</span>`;
      }
    }

    // Route Groups Quick Exit Matrix on Dashboard
    const rs = ov.routeSummary;
    if (rs) {
      state.routesData = rs;
      const hint = $('home-routes-hint');
      if (hint) {
        hint.textContent = rs.liveApplied
          ? `FishLine 托管路由组生效中 · ${rs.groups.length} 组独立出口`
          : '未启用托管分流 · 点击任意路由组配置按服务独立出口';
      }
      const displayGroups = (rs.groups || []).filter(g => !g.reject).slice(0, 6);
      $('quick-groups').innerHTML = displayGroups.length ? displayGroups.map(g => `
        <button class="qg-item" onclick="jumpRouteGroup('${esc(g.id)}')">
          <div class="qg-name">
            <span class="row-gap-sm"><span class="route-dot" style="background:${routeColorHex(g.id)}"></span>${esc(g.name)}</span>
            <span class="mono ${g.liveDelay > 0 ? (g.liveDelay < 180 ? 'good' : 'warn') : 'muted'}">${g.liveDelay > 0 ? g.liveDelay + ' ms' : routeStrategyShort(g)}</span>
          </div>
          <div class="qg-now">${esc(g.liveExitNode || g.liveNow || routeStrategyShort(g))}</div>
        </button>`).join('') : '<div class="muted small">暂无路由组</div>';
    }

    if (ov.brand?.disclaimerZh) $('disclaimer-text').textContent = ov.brand.disclaimerZh;
    if (ov.cachedIP && !state.ipData) {
      state.ipData = ov.cachedIP;
      renderHomeIP();
    }
  } catch (e) {
    $('core-dot').className = 'dot err';
    $('core-state-text').textContent = '接口异常';
  }
}

function drawSparkline() {
  const cv = $('traffic-canvas');
  if (!cv) return;
  const ctx = cv.getContext('2d');
  const w = cv.width, h = cv.height;
  ctx.clearRect(0, 0, w, h);
  const style = getComputedStyle(document.documentElement);
  const accent = style.getPropertyValue('--accent').trim() || '#0e86d4';
  const good = style.getPropertyValue('--good').trim() || '#2e9e5b';
  const maxVal = Math.max(10240, ...state.downHistory, ...state.upHistory) * 1.15;

  const drawSeries = (arr, color, fillAlpha) => {
    ctx.beginPath();
    arr.forEach((v, i) => {
      const x = (i / (arr.length - 1)) * w;
      const y = h - 4 - (v / maxVal) * (h - 10);
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.strokeStyle = color;
    ctx.lineWidth = 2;
    ctx.stroke();
    ctx.lineTo(w, h);
    ctx.lineTo(0, h);
    ctx.closePath();
    ctx.globalAlpha = fillAlpha;
    ctx.fillStyle = color;
    ctx.fill();
    ctx.globalAlpha = 1;
  };
  drawSeries(state.upHistory, good, 0.10);
  drawSeries(state.downHistory, accent, 0.18);
}

async function setRoutingMode(mode) {
  try {
    await api('/api/mode', { method: 'POST', body: { mode } });
    toast(`已切换至${mode === 'rule' ? '规则模式' : mode === 'global' ? '全局代理' : '直连模式'}`);
    loadOverview();
  } catch (e) {
    toast('切换失败：' + e.message);
  }
}

/* ---- Home Real-Time IP Card ---- */
function toggleIPMask() {
  state.ipMasked = !state.ipMasked;
  renderHomeIP();
  if (state.activeTool === 'ip_lookup') renderToolIP();
}

function renderHomeIP() {
  const d = state.ipData;
  if (!d) return;
  $('home-ip-flag').textContent = (d.country || '🌐').toUpperCase();
  $('home-ip-val').textContent = state.ipMasked ? '•••.•••.•••.•••' : (d.ip || '—');
  const loc = [d.countryName || d.country, d.region, d.city].filter(Boolean).join(' · ');
  $('home-ip-meta').textContent = `${loc || '实时出口'}${d.rttMs ? ' · ' + d.rttMs + ' ms' : ''}${d.source ? ' · ' + d.source : ''}`;
  $('home-ip-asn').textContent = d.asn || '—';
  $('home-ip-isp').textContent = d.org || '—';

  const chip = $('home-ip-risk');
  if (d.scoreKnown) {
    if (d.fraudScore >= 50) { chip.className = 'chip chip-signal'; chip.textContent = `高风险 · ${d.fraudScore}/100`; }
    else if (d.fraudScore >= 25 || !d.nativeIP) { chip.className = 'chip chip-warn'; chip.textContent = `机房/中风险 · ${d.fraudScore}/100`; }
    else { chip.className = 'chip chip-good'; chip.textContent = `✓ 优质原生 IP · ${d.fraudScore}/100`; }
  } else if (d.nativeIP) {
    chip.className = 'chip chip-good'; chip.textContent = '✓ 低风险 · 住宅/ISP';
  } else {
    chip.className = 'chip chip-warn'; chip.textContent = d.riskLevel || '机房 ASN';
  }
}

async function refreshHomeIP(withScam = true) {
  $('home-ip-val').textContent = '正在检测…';
  try {
    const fast = await api('/api/toolbox/ip', { method: 'POST', body: { useProxy: true, fast: true } });
    state.ipData = fast;
    renderHomeIP();
    if (withScam && fast.ip) {
      api('/api/toolbox/ip', { method: 'POST', body: { target: fast.ip, source: 'scamalytics', useProxy: true } })
        .then(full => {
          state.ipData = full;
          renderHomeIP();
          if (state.activeTool === 'ip_lookup') renderToolIP();
        }).catch(() => {});
    }
  } catch (e) {
    $('home-ip-val').textContent = '检测超时 · 点击重试';
    $('home-ip-risk').className = 'chip chip-signal';
    $('home-ip-risk').textContent = e.message;
  }
}

/* ---- FishLine Route Groups & Per-Service Exits ---- */
const ROUTE_COLORS = {
  ai: '#7c5dfa',
  media: '#d63f7b',
  dev: '#0d9488',
  default: '#0e86d4',
  direct: '#64748b',
  reject: '#dc3838',
};

function routeColorHex(id) {
  if (ROUTE_COLORS[id]) return ROUTE_COLORS[id];
  const palette = ['#0e86d4', '#5c8d20', '#c57f0a', '#8e5bd0', '#0d9488', '#be336a'];
  let h = 0;
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0;
  return palette[h % palette.length];
}

function routeStrategyShort(g) {
  if (g.reject) return '拦截 REJECT';
  if (g.direct || g.policy?.direct) return '直连 DIRECT';
  if (g.policy?.follow) return '跟随默认';
  const m = g.policy?.mode || 'auto';
  if (m === 'fixed') return '固定节点';
  if (m === 'order') return `顺序备选 (${(g.policy?.order || []).length})`;
  const provs = g.policy?.providers || [];
  const regs = g.policy?.regions || [];
  const parts = [];
  if (provs.length) parts.push(provs.join('+'));
  if (regs.length) parts.push(regs.join('/'));
  return parts.length ? `自动 · ${parts.join(' · ')}` : '自动最快（全机场）';
}

function jumpRouteGroup(id) {
  state.activeRouteId = id;
  switchTab('routes');
}

async function loadRoutes(force = false) {
  if (state.routesData && !force) { renderRoutesPage(); return; }
  try {
    state.routesData = await api('/api/routes');
    renderRoutesPage();
  } catch (e) {
    $('route-detail-panel').innerHTML = `<div class="empty-card">加载路由组失败：${esc(e.message)}</div>`;
  }
}

function renderRoutesPage() {
  const rs = state.routesData;
  if (!rs) return;
  const groups = rs.groups || [];
  if (!groups.some(g => g.id === state.activeRouteId)) {
    state.activeRouteId = (groups.find(g => g.id === 'ai') || groups[0] || {}).id || '';
  }

  const badge = $('rt-live-badge');
  if (rs.liveApplied && !rs.dirty) {
    badge.className = 'chip chip-good';
    badge.textContent = `✓ 托管分流生效中 (${rs.appliedAt || '已应用'})`;
  } else if (rs.liveApplied && rs.dirty) {
    badge.className = 'chip chip-warn';
    badge.textContent = '● 有未应用的路由组修改';
  } else {
    badge.className = 'chip chip-muted';
    badge.textContent = '未启用托管分流（当前为原订阅规则）';
  }
  $('rt-base-name').textContent = rs.baseConfig ? `基底：${rs.baseConfig}` : '';

  $('route-group-list').innerHTML = groups.map(g => {
    const exitSummary = g.liveExitNode || g.liveNow || routeStrategyShort(g);
    const delayTxt = g.liveDelay > 0 ? `${g.liveDelay} ms` : '';
    return `
      <div class="route-item ${g.id === state.activeRouteId ? 'active' : ''}" onclick="selectRouteGroup('${esc(g.id)}')">
        <div class="row-between">
          <span class="row-gap-sm">
            <span class="route-dot" style="background:${routeColorHex(g.id)}"></span>
            <strong style="font-size:13.5px">${esc(g.name)}</strong>
            ${g.locked ? '<span title="已锁定出口">🔒</span>' : ''}
          </span>
          <span class="row-gap-sm">
            ${g.movable ? `<button class="mini-btn" title="上移优先级" onclick="event.stopPropagation(); moveRouteGroup('${esc(g.id)}','up')">↑</button><button class="mini-btn" title="下移优先级" onclick="event.stopPropagation(); moveRouteGroup('${esc(g.id)}','down')">↓</button>` : ''}
          </span>
        </div>
        <div class="row-between small">
          <span class="muted" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:170px">${esc(exitSummary)}</span>
          <span class="mono ${g.liveDelay > 0 ? (g.liveDelay < 180 ? 'good' : 'warn') : 'muted'}">${delayTxt || esc(routeStrategyShort(g))}</span>
        </div>
      </div>`;
  }).join('');

  const cur = groups.find(g => g.id === state.activeRouteId);
  if (!cur) {
    $('route-detail-panel').innerHTML = '<div class="empty-card">未找到路由组</div>';
    return;
  }
  renderRouteDetail(cur, rs);
}

function selectRouteGroup(id) {
  state.activeRouteId = id;
  renderRoutesPage();
}

function setRouteSubTab(tab) {
  state.routeSubTab = tab;
  renderRoutesPage();
}

function renderRouteDetail(g, rs) {
  const panel = $('route-detail-panel');
  const pol = g.policy || { mode: 'auto' };
  const mode = pol.direct ? 'direct' : pol.follow ? 'follow' : (pol.mode || 'auto');
  const totalRules = g.ruleCount + (g.userRules || []).length;

  const headerHTML = `
    <div class="row-between wrap-row">
      <div class="row-gap">
        <span class="route-dot" style="width:12px;height:12px;background:${routeColorHex(g.id)}"></span>
        <div>
          <h3 style="margin:0;font-size:19px">${esc(g.name)}</h3>
          <div class="muted small">${esc(g.summary || '自定义服务路由组')} · Mihomo 策略组 <span class="mono">${esc(g.coreName)}</span></div>
        </div>
      </div>
      <div class="row-gap-sm wrap-row">
        ${g.lockable ? `<button class="btn btn-sm ${g.locked ? 'btn-primary' : ''}" onclick="toggleRouteLock('${esc(g.id)}')">${g.locked ? '🔒 已锁定出口' : '🔓 锁定出口'}</button>` : ''}
        ${!g.fixedGroup ? `<button class="btn btn-sm" onclick="promptRenameRouteGroup('${esc(g.id)}','${esc(g.name)}')">重命名</button><button class="btn btn-sm btn-danger" onclick="deleteRouteGroup('${esc(g.id)}','${esc(g.name)}')">删除</button>` : ''}
      </div>
    </div>

    <div class="exit-hero mt-12">
      <div>
        <div class="muted small">当前生效出口 · ${esc(routeStrategyShort(g))}${g.id === 'ai' && state.guardrails?.config?.aiStickyPool ? ' · 🛡 AI 粘性防风控 (30s 容差 · 自动剔除受限地区)' : ''}</div>
        <div style="font-size:16px;font-weight:700;margin-top:2px">${esc(g.liveExitNode || g.liveNow || (rs.liveApplied ? '—' : '点击右上角「热应用全部路由组」立即生效'))}</div>
      </div>
      <div class="row-gap-sm">
        ${g.liveDelay > 0 ? `<span class="chip chip-good mono">${g.liveDelay} ms</span>` : ''}
        ${rs.liveApplied && g.choosesExit && !g.direct && !pol.direct ? `<button class="btn btn-sm" onclick="testRouteGroupDelay('${esc(g.coreName)}')">测速</button>` : ''}
      </div>
    </div>

    <div class="route-subtabs">
      <button class="route-subtab ${state.routeSubTab === 'exit' ? 'active' : ''}" onclick="setRouteSubTab('exit')">出口分组</button>
      <button class="route-subtab ${state.routeSubTab === 'rules' ? 'active' : ''}" onclick="setRouteSubTab('rules')">规则与服务 (${totalRules})</button>
    </div>`;

  let bodyHTML = '';
  if (state.routeSubTab === 'exit') {
    bodyHTML = renderRouteExitTab(g, rs, pol, mode);
  } else {
    bodyHTML = renderRouteRulesTab(g, rs);
  }
  panel.innerHTML = headerHTML + bodyHTML;
}

function renderRouteExitTab(g, rs, pol, mode) {
  if (!g.choosesExit) {
    return `<div class="empty-card">${g.reject ? '「拦截」组命中的所有流量将直接被 Mihomo 拒绝 (REJECT)，无需分配节点。' : '「直连」组命中的所有流量将直接从旁路由本地宽带发出 (DIRECT)，不经过代理节点。'}</div>`;
  }
  const strategies = [
    { id: 'auto', label: '自动选最快' },
    { id: 'order', label: '顺序备选' },
    { id: 'fixed', label: '固定节点' },
    ...(g.canFollow ? [{ id: 'follow', label: '跟随默认' }] : []),
    { id: 'direct', label: '直连' },
  ];

  const nodes = rs.nodes || [];
  const providers = rs.providers || [];
  const regions = rs.regions || [];
  const selProvs = pol.providers || [];
  const selRegs = pol.regions || [];
  const selNodes = pol.nodes || [];
  const ordNodes = pol.order || [];
  const q = (state.routeNodeFilter || '').trim().toLowerCase();
  const pf = state.routeProvFilter || '';
  const rf = state.routeRegFilter || [];

  const sortNodes = list => {
    if (state.routeNodeSort !== 'delay') return list;
    return [...list].sort((a, b) => {
      const da = a.delay > 0 ? a.delay : 999999;
      const db = b.delay > 0 ? b.delay : 999999;
      return da - db;
    });
  };

  const nodeDisplayHTML = (n, prefix = '') => `
    <div class="node-name">${prefix}${esc(n.flag ? n.flag + ' ' : '')}${esc(n.rawName || n.name)}</div>
    <div class="node-foot">
      <div class="row-gap-sm">
        ${n.provider ? `<span class="prov-badge">${esc(n.provider)}</span>` : ''}
        <span class="node-type">${esc(n.type)}</span>
      </div>
      <span class="mono ${n.delay > 0 ? 'good' : 'muted'}">${n.delay > 0 ? n.delay + ' ms' : '—'}</span>
    </div>`;

  const matchesSearch = n => !q || n.name.toLowerCase().includes(q) || (n.provider || '').toLowerCase().includes(q) || (n.country || '').toLowerCase().includes(q) || (n.city || '').toLowerCase().includes(q) || (n.type || '').toLowerCase().includes(q);

  const countByRegion = (pool) => {
    const m = {};
    let unk = 0;
    pool.forEach(n => { if (n.country) m[n.country] = (m[n.country] || 0) + 1; else unk++; });
    return { map: m, unk };
  };

  const renderQuickFilterBars = (poolForCounts) => {
    const provMatched = poolForCounts.filter(n => !pf || n.provider === pf);
    const { map: regCnt, unk } = countByRegion(provMatched);
    const provBar = providers.length > 1 ? `
      <div class="mt-12">
        <div class="row-between mb-8">
          <strong style="font-size:12.5px">按机场筛选</strong>
          ${pf ? `<button class="btn-link" onclick="state.routeProvFilter=''; renderRoutesPage()">显示全部机场</button>` : ''}
        </div>
        <div class="pill-wrap">
          <button class="region-pill ${!pf ? 'active' : ''}" onclick="state.routeProvFilter=''; renderRoutesPage()">全部机场 <span class="muted small">${poolForCounts.length}</span></button>
          ${providers.map(p => {
            const cnt = poolForCounts.filter(n => n.provider === p.key).length;
            return `<button class="region-pill ${pf === p.key ? 'active' : ''}" onclick="state.routeProvFilter='${esc(p.key)}'; renderRoutesPage()">${esc(p.name)} <span class="muted small">${cnt}</span></button>`;
          }).join('')}
        </div>
      </div>` : '';

    const regBar = `
      <div class="mt-12">
        <div class="row-between mb-8">
          <strong style="font-size:12.5px">按地区筛选节点（支持多选）</strong>
          ${rf.length ? `<button class="btn-link" onclick="clearQuickRouteRegions()">清空地区</button>` : ''}
        </div>
        <div class="pill-wrap">
          <button class="region-pill ${rf.length === 0 ? 'active' : ''}" onclick="clearQuickRouteRegions()">全部地区 <span class="muted small">${provMatched.length}</span></button>
          ${regions.map(r => {
            const cnt = regCnt[r.code] || 0;
            const active = rf.includes(r.code);
            if (cnt === 0 && !active) return '';
            return `
              <button class="region-pill ${active ? 'active' : ''}" onclick="toggleQuickRouteRegion('${esc(r.code)}')">
                <span>${esc(r.flag || r.code)}</span>
                <span>${esc(r.name)}</span>
                <span class="muted small">${cnt}</span>
              </button>`;
          }).join('')}
          ${unk > 0 || rf.includes('__UNK__') ? `
            <button class="region-pill ${rf.includes('__UNK__') ? 'active' : ''}" onclick="toggleQuickRouteRegion('__UNK__')">
              <span>🌐</span><span>其他地区</span><span class="muted small">${unk}</span>
            </button>` : ''}
        </div>
      </div>`;
    return provBar + regBar;
  };

  const matchQuickRegion = n => {
    if (!rf.length) return true;
    if (n.country) return rf.includes(n.country);
    return rf.includes('__UNK__');
  };

  const sortBtnHTML = `<button class="mini-btn" onclick="toggleRouteNodeSort()">${state.routeNodeSort === 'delay' ? '排序：延迟优先' : '排序：机场优先'}</button>`;

  let detailHTML = '';
  if (mode === 'auto') {
    const provScoped = nodes.filter(n => !selProvs.length || selProvs.includes(n.provider));
    const { map: autoRegCnt } = countByRegion(provScoped);
    const filteredNodes = sortNodes(provScoped.filter(n =>
      (!selRegs.length || selRegs.includes(n.country)) && matchesSearch(n)
    ));
    detailHTML = `
      ${providers.length ? `
      <div class="mt-12">
        <div class="row-between mb-8">
          <strong style="font-size:13px">提供商 / 机场筛选（多选；不选则自动聚合全部已启用机场优选最快）</strong>
          ${selProvs.length ? `<button class="btn-link" onclick="clearRouteProviders()">清空机场</button>` : `<button class="btn-link" onclick="switchTab('profiles')">+ 开启更多机场</button>`}
        </div>
        <div class="pill-wrap">
          <button class="region-pill ${selProvs.length === 0 ? 'active' : ''}" onclick="clearRouteProviders()">全部机场 <span class="muted small">${nodes.length}</span></button>
          ${providers.map(p => `
            <button class="region-pill ${selProvs.includes(p.key) ? 'active' : ''}" onclick="toggleRouteProvider('${esc(p.key)}')">
              <span>${esc(p.name)}</span>
              <span class="muted small">${p.count}</span>
            </button>`).join('')}
        </div>
      </div>` : ''}

      <div class="mt-12">
        <div class="row-between mb-8">
          <strong style="font-size:13px">按地区筛选节点（多选；不选则覆盖全部地区）</strong>
          ${selRegs.length ? `<button class="btn-link" onclick="clearRouteRegions()">清空地区</button>` : ''}
        </div>
        <div class="pill-wrap">
          <button class="region-pill ${selRegs.length === 0 ? 'active' : ''}" onclick="clearRouteRegions()">全部地区 <span class="muted small">${provScoped.length}</span></button>
          ${regions.map(r => {
            const cnt = autoRegCnt[r.code] || 0;
            const active = selRegs.includes(r.code);
            return `
              <button class="region-pill ${active ? 'active' : ''}" style="${cnt === 0 && !active ? 'opacity:0.45' : ''}" onclick="toggleRouteRegion('${esc(r.code)}')">
                <span>${esc(r.flag || r.code)}</span>
                <span>${esc(r.name)}</span>
                <span class="muted small">${cnt}</span>
              </button>`;
          }).join('') || '<span class="muted small">未识别到地区标签</span>'}
        </div>
      </div>

      <div class="mt-16">
        <div class="row-between wrap-row mb-8">
          <strong style="font-size:13px">限定候选节点（已选 ${selNodes.length ? selNodes.length : '全部匹配 ' + filteredNodes.length} 个）</strong>
          <div class="row-gap-sm wrap-row">
            ${selNodes.length ? `<button class="mini-btn" onclick="clearAutoScopeNodes()">恢复全部匹配</button>` : ''}
            ${sortBtnHTML}
            <input class="input" style="max-width:220px;padding:5px 10px" placeholder="搜索节点、地区或机场…" value="${esc(state.routeNodeFilter)}" oninput="state.routeNodeFilter=this.value; renderRoutesPage()" />
          </div>
        </div>
        <div class="nodes-grid">
          ${filteredNodes.map(n => {
            const picked = selNodes.includes(n.name);
            return `
              <div class="node-card ${picked ? 'active' : ''}" onclick="toggleAutoScopeNode('${esc(n.name)}')">
                ${nodeDisplayHTML(n, picked ? '✓ ' : '')}
              </div>`;
          }).join('') || '<div class="empty-card">当前地区/机场筛选条件下无匹配节点</div>'}
        </div>
      </div>`;
  } else if (mode === 'order') {
    const unpicked = nodes.filter(n => !ordNodes.includes(n.name));
    const avail = sortNodes(unpicked.filter(n =>
      (!pf || n.provider === pf) && matchQuickRegion(n) && matchesSearch(n)
    ));
    detailHTML = `
      <div class="mt-12">
        <div class="row-between wrap-row mb-8">
          <span class="muted small">支持跨机场、跨地区自由排序：一直使用第 1 位，不通自动顺延下一位，恢复后切回第 1 位。</span>
          <div class="row-gap-sm wrap-row">
            ${ordNodes.length ? `<button class="mini-btn" onclick="clearOrderNodes()">清空队列</button>` : ''}
            <button class="mini-btn" onclick="fillOrderByCurrentFilter()">按当前筛选一键填入 (${Math.min(avail.length, 20)})</button>
          </div>
        </div>
        <div class="form-stack">
          ${ordNodes.map((n, idx) => {
            const meta = nodes.find(x => x.name === n);
            return `
            <div class="order-row">
              <span class="chip chip-accent mono">#${idx + 1}</span>
              ${meta?.provider ? `<span class="prov-badge">${esc(meta.provider)}</span>` : ''}
              <strong class="grow" style="font-size:13px">${esc(meta?.flag ? meta.flag + ' ' : '')}${esc(meta?.rawName || n)}</strong>
              <button class="mini-btn" onclick="shiftOrderNode(${idx},-1)">↑</button>
              <button class="mini-btn" onclick="shiftOrderNode(${idx},1)">↓</button>
              <button class="mini-btn" onclick="removeOrderNode('${esc(n)}')">移除</button>
            </div>`;
          }).join('') || '<div class="empty-card">尚未添加备选节点：下方可按地区与机场筛选后逐个点击，或点「按当前筛选一键填入」</div>'}
        </div>
        ${renderQuickFilterBars(unpicked)}
        <div class="row-between wrap-row mt-12 mb-8">
          <strong style="font-size:13px">可选节点（匹配 ${avail.length} 个 · 点击加入备选队列）</strong>
          <div class="row-gap-sm wrap-row">
            ${avail.length ? `<button class="btn btn-sm" onclick="fillOrderByCurrentFilter()">+ 一键加入当前筛选 (${Math.min(avail.length, 20)})</button>` : ''}
            ${sortBtnHTML}
            <input class="input" style="max-width:220px;padding:5px 10px" placeholder="搜索节点、地区或机场…" value="${esc(state.routeNodeFilter)}" oninput="state.routeNodeFilter=this.value; renderRoutesPage()" />
          </div>
        </div>
        <div class="nodes-grid">
          ${avail.map(n => `
            <div class="node-card" onclick="addOrderNode('${esc(n.name)}')">
              ${nodeDisplayHTML(n, '+ ')}
            </div>`).join('') || '<div class="empty-card">当前筛选条件下已无更多可选节点</div>'}
        </div>
      </div>`;
  } else if (mode === 'fixed') {
    const filtered = sortNodes(nodes.filter(n =>
      (!pf || n.provider === pf) && matchQuickRegion(n) && matchesSearch(n)
    ));
    detailHTML = `
      <div class="mt-12">
        ${renderQuickFilterBars(nodes)}
        <div class="row-between wrap-row mt-12 mb-8">
          <strong style="font-size:13px">点击任意节点设为本路由组固定出口（匹配 ${filtered.length} 个 · 点击即热应用）</strong>
          <div class="row-gap-sm wrap-row">
            ${sortBtnHTML}
            <input class="input" style="max-width:220px;padding:5px 10px" placeholder="搜索节点、地区或机场…" value="${esc(state.routeNodeFilter)}" oninput="state.routeNodeFilter=this.value; renderRoutesPage()" />
          </div>
        </div>
        <div class="nodes-grid">
          ${filtered.map(n => `
            <div class="node-card ${pol.fixed === n.name ? 'active' : ''}" onclick="pickFixedRouteNode('${esc(n.name)}')">
              ${nodeDisplayHTML(n, pol.fixed === n.name ? '● ' : '')}
            </div>`).join('') || '<div class="empty-card">当前地区/机场筛选条件下无匹配节点</div>'}
        </div>
      </div>`;
  } else if (mode === 'follow') {
    detailHTML = `<div class="empty-card mt-12">本路由组将自动跟随「其他流量 (默认)」当前所用的出口节点。</div>`;
  } else if (mode === 'direct') {
    detailHTML = `<div class="empty-card mt-12">本路由组将直接从旁路由本地宽带直连出站 (DIRECT)，不消耗代理节点流量。</div>`;
  }

  return `
    <div class="seg-control" style="grid-template-columns:repeat(${strategies.length}, 1fr)">
      ${strategies.map(s => `<button class="seg-btn ${mode === s.id ? 'active' : ''}" onclick="setRouteExitMode('${s.id}')">${s.label}</button>`).join('')}
    </div>
    <div class="row-between wrap-row mt-12" style="padding:10px 12px;border-radius:10px;background:var(--sheet);border:1px solid var(--hair2)">
      <label class="check-row">
        <input type="checkbox" ${pol.blockQuic ? 'checked' : ''} onchange="toggleRouteQuic(this.checked)" />
        <span><strong>拦下 QUIC (UDP 443)</strong> <span class="muted small">· 强制回落 TCP 走本组节点，避免流媒体/AI 断流</span></span>
      </label>
      <button class="btn btn-sm btn-primary" onclick="saveCurrentRoutePolicy(true)">保存并热应用此出口分组</button>
    </div>
    ${detailHTML}`;
}

function renderRouteRulesTab(g, rs) {
  const allGroups = rs.groups || [];
  const svcs = (g.services || []).filter(s => !s.mine);
  const rules = g.userRules || [];

  const svcHTML = svcs.length ? svcs.map(sv => `
    <div class="service-card ${sv.off ? 'off' : ''}">
      <div style="min-width:180px;flex:1">
        <div class="row-gap-sm">
          <label class="check-row">
            <input type="checkbox" ${sv.off ? '' : 'checked'} onchange="mutateRouteService('toggle','${esc(sv.id)}','')" />
            <strong>${esc(sv.name)}</strong>
          </label>
          <span class="chip chip-muted">${sv.ruleCount} 条</span>
        </div>
        <div class="muted small mono mt-8">${esc((sv.sampleRules || []).join(' · '))}</div>
      </div>
      <div class="row-gap-sm wrap-row">
        <select class="input" style="width:auto;padding:4px 8px;font-size:12px" onchange="if(this.value) mutateRouteService('move','${esc(sv.id)}',this.value)">
          <option value="">移动至路由组…</option>
          ${allGroups.filter(x => x.id !== g.id).map(x => `<option value="${esc(x.id)}">→ ${esc(x.name)}</option>`).join('')}
        </select>
        <button class="mini-btn" title="为该服务单独拆分一个独立路由组" onclick="mutateRouteService('split','${esc(sv.id)}','')">独立为路由组</button>
      </div>
    </div>`).join('') : '<div class="muted small">本路由组暂无内置服务，可在下方添加自定义规则或从其他组移入服务。</div>';

  const ruleRows = rules.length ? rules.map(u => `
    <div class="table-row">
      <span class="chip chip-accent mono">${esc(u.kind)}</span>
      <strong class="mono grow">${esc(u.value)}</strong>
      <button class="mini-btn" onclick="mutateRouteRule('remove','${esc(g.id)}','${esc(u.kind)}','${esc(u.value)}')">删除</button>
    </div>`).join('') : '<div class="muted small">暂无自定义规则</div>';

  return `
    <div class="form-stack">
      <div class="card-title">自定义分流规则</div>
      <div class="row-gap-sm wrap-row">
        <select class="input" id="rr-kind" style="width:145px">
          <option value="suffix">域名后缀 (suffix)</option>
          <option value="domain">完整域名 (domain)</option>
          <option value="keyword">域名关键词</option>
          <option value="ip">IP / CIDR</option>
          <option value="geo">GeoSite 集合</option>
          <option value="geoip">GeoIP 国家</option>
          <option value="port">目标端口</option>
        </select>
        <input class="input mono grow" id="rr-val" placeholder="例如 openai.com / 1.1.1.1/32 / google" />
        <button class="btn btn-primary" onclick="addCustomRouteRule('${esc(g.id)}')">添加规则</button>
      </div>
      <div class="table-list">${ruleRows}</div>

      <hr class="divider" />
      <div class="row-between">
        <div class="card-title">包含的服务 (${svcs.length})</div>
        <span class="muted small">支持一键开关、跨路由组移动或独立拆分出口</span>
      </div>
      <div class="form-stack">${svcHTML}</div>
    </div>`;
}

function activeRouteObj() {
  return (state.routesData?.groups || []).find(g => g.id === state.activeRouteId);
}

function setRouteExitMode(mode) {
  const g = activeRouteObj();
  if (!g) return;
  g.policy = g.policy || {};
  g.policy.direct = mode === 'direct';
  g.policy.follow = mode === 'follow';
  if (mode === 'auto' || mode === 'order' || mode === 'fixed') g.policy.mode = mode;
  renderRoutesPage();
}

function toggleRouteProvider(key) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.providers = g.policy.providers || [];
  const i = g.policy.providers.indexOf(key);
  if (i >= 0) g.policy.providers.splice(i, 1); else g.policy.providers.push(key);
  renderRoutesPage();
}

function clearRouteProviders() {
  const g = activeRouteObj(); if (!g) return;
  g.policy.providers = [];
  renderRoutesPage();
}

function toggleRouteRegion(code) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.regions = g.policy.regions || [];
  const i = g.policy.regions.indexOf(code);
  if (i >= 0) g.policy.regions.splice(i, 1); else g.policy.regions.push(code);
  renderRoutesPage();
}

function clearRouteRegions() {
  const g = activeRouteObj(); if (!g) return;
  g.policy.regions = [];
  renderRoutesPage();
}

function clearOrderNodes() {
  const g = activeRouteObj(); if (!g) return;
  g.policy.order = [];
  renderRoutesPage();
}

function clearAutoScopeNodes() {
  const g = activeRouteObj(); if (!g) return;
  g.policy.nodes = [];
  renderRoutesPage();
}

function toggleQuickRouteRegion(code) {
  const arr = state.routeRegFilter || [];
  const i = arr.indexOf(code);
  if (i >= 0) arr.splice(i, 1); else arr.push(code);
  state.routeRegFilter = arr;
  renderRoutesPage();
}

function clearQuickRouteRegions() {
  state.routeRegFilter = [];
  renderRoutesPage();
}

function toggleRouteNodeSort() {
  state.routeNodeSort = state.routeNodeSort === 'delay' ? 'provider' : 'delay';
  renderRoutesPage();
}

function fillOrderByCurrentFilter() {
  const g = activeRouteObj(); if (!g) return;
  const nodes = state.routesData?.nodes || [];
  const ordNodes = g.policy.order || [];
  const q = (state.routeNodeFilter || '').trim().toLowerCase();
  const pf = state.routeProvFilter || '';
  const rf = state.routeRegFilter || [];
  let matched = nodes.filter(n =>
    !ordNodes.includes(n.name) &&
    (!pf || n.provider === pf) &&
    (!rf.length || (n.country ? rf.includes(n.country) : rf.includes('__UNK__'))) &&
    (!q || n.name.toLowerCase().includes(q) || (n.provider || '').toLowerCase().includes(q) || (n.country || '').toLowerCase().includes(q) || (n.city || '').toLowerCase().includes(q))
  );
  if (state.routeNodeSort === 'delay') {
    matched = [...matched].sort((a, b) => (a.delay > 0 ? a.delay : 999999) - (b.delay > 0 ? b.delay : 999999));
  }
  const picked = matched.slice(0, 20).map(n => n.name);
  g.policy.order = [...ordNodes, ...picked];
  renderRoutesPage();
  toast(`已将当前筛选的 ${picked.length} 个节点加入备选顺序，点击「保存并热应用」生效`);
}

function toggleAutoScopeNode(name) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.nodes = g.policy.nodes || [];
  const i = g.policy.nodes.indexOf(name);
  if (i >= 0) g.policy.nodes.splice(i, 1); else g.policy.nodes.push(name);
  renderRoutesPage();
}

function addOrderNode(name) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.order = g.policy.order || [];
  if (!g.policy.order.includes(name)) g.policy.order.push(name);
  renderRoutesPage();
}

function removeOrderNode(name) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.order = (g.policy.order || []).filter(x => x !== name);
  renderRoutesPage();
}

function shiftOrderNode(idx, delta) {
  const g = activeRouteObj(); if (!g) return;
  const arr = g.policy.order || [];
  const to = idx + delta;
  if (to < 0 || to >= arr.length) return;
  [arr[idx], arr[to]] = [arr[to], arr[idx]];
  renderRoutesPage();
}

function pickFixedRouteNode(name) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.mode = 'fixed';
  g.policy.fixed = name;
  g.policy.direct = false;
  g.policy.follow = false;
  saveCurrentRoutePolicy(true);
}

function toggleRouteQuic(on) {
  const g = activeRouteObj(); if (!g) return;
  g.policy.blockQuic = on;
  saveCurrentRoutePolicy(!!state.routesData?.enabled);
}

function toggleRouteLock(id) {
  const g = activeRouteObj(); if (!g) return;
  g.locked = !g.locked;
  if (g.locked) { g.policy.direct = false; g.policy.follow = false; }
  saveCurrentRoutePolicy(!!state.routesData?.enabled);
}

async function saveCurrentRoutePolicy(applyNow) {
  const g = activeRouteObj(); if (!g) return;
  const p = g.policy || {};
  try {
    const res = await api('/api/routes/policy', {
      method: 'POST',
      body: {
        id: g.id,
        mode: p.mode || 'auto',
        providers: p.providers || [],
        exceptProviders: !!p.exceptProviders,
        regions: p.regions || [],
        nodes: p.nodes || [],
        exceptNodes: !!p.exceptNodes,
        order: p.order || [],
        fixed: p.fixed || '',
        direct: !!p.direct,
        follow: !!p.follow,
        locked: !!g.locked,
        blockQuic: !!p.blockQuic,
        applyNow: !!applyNow,
      },
    });
    state.routesData = res.snapshot;
    renderRoutesPage();
    loadOverview();
    toast(applyNow ? '出口分组已校验并热应用生效' : '已保存出口分组配置');
  } catch (e) { toast('保存/应用失败：' + e.message); }
}

async function applyFishLineRoutes() {
  const b = $('btn-routes-apply'); b.disabled = true; b.textContent = '热应用中…';
  try {
    const r = await api('/api/routes/apply', { method: 'POST' });
    state.routesData = r.snapshot;
    renderRoutesPage();
    loadOverview();
    loadProxies(true);
    toast(r.message || 'FishLine 路由组已热应用');
  } catch (e) { toast('应用失败（未影响现有网络）：' + e.message); }
  finally { b.disabled = false; b.textContent = '热应用全部路由组'; }
}

async function restoreBaseRules() {
  if (!confirm('确认恢复为 OpenClash 原订阅规则？你配置的 FishLine 路由组会保留在磁盘，随时可重新应用。')) return;
  try {
    const r = await api('/api/routes/restore', { method: 'POST' });
    state.routesData = r.snapshot;
    renderRoutesPage();
    loadOverview();
    loadProxies(true);
    toast(r.message || '已恢复原订阅规则');
  } catch (e) { toast('恢复失败：' + e.message); }
}

async function promptAddRouteGroup() {
  const name = prompt('输入新路由组名称（例如：游戏加速、社交、广电专线）：');
  if (!name || !name.trim()) return;
  try {
    const r = await api('/api/routes/group', { method: 'POST', body: { action: 'add', name: name.trim() } });
    state.routesData = r.snapshot;
    if (r.id) state.activeRouteId = r.id;
    renderRoutesPage();
    toast(`已创建路由组「${name.trim()}」，配置出口后点击热应用生效`);
  } catch (e) { toast(e.message); }
}

async function promptRenameRouteGroup(id, curName) {
  const name = prompt('输入新的路由组名称：', curName);
  if (!name || !name.trim() || name.trim() === curName) return;
  try {
    const r = await api('/api/routes/group', { method: 'POST', body: { action: 'rename', id, name: name.trim() } });
    state.routesData = r.snapshot;
    renderRoutesPage();
    toast('已重命名');
  } catch (e) { toast(e.message); }
}

async function deleteRouteGroup(id, name) {
  if (!confirm(`确认删除路由组「${name}」？组内服务将自动移至「其他流量」。`)) return;
  try {
    const r = await api('/api/routes/group', { method: 'POST', body: { action: 'delete', id, moveTo: 'default' } });
    state.routesData = r.snapshot;
    state.activeRouteId = 'default';
    renderRoutesPage();
    toast(`已删除路由组「${name}」`);
  } catch (e) { toast(e.message); }
}

async function moveRouteGroup(id, direction) {
  try {
    const r = await api('/api/routes/group', { method: 'POST', body: { action: 'move', id, direction } });
    state.routesData = r.snapshot;
    renderRoutesPage();
  } catch (e) { toast(e.message); }
}

async function mutateRouteService(action, id, group) {
  try {
    const r = await api('/api/routes/service', { method: 'POST', body: { action, id, group } });
    state.routesData = r.snapshot;
    if (r.splitId) state.activeRouteId = r.splitId;
    renderRoutesPage();
    toast(action === 'split' ? '已为该服务拆分独立路由组，可分配专属出口' : '已更新服务归属，点击热应用生效');
  } catch (e) { toast(e.message); }
}

async function addCustomRouteRule(routeId) {
  const kind = $('rr-kind').value;
  const value = $('rr-val').value.trim();
  if (!value) return toast('请输入规则值');
  await mutateRouteRule('add', routeId, kind, value);
}

async function mutateRouteRule(action, route, kind, value) {
  try {
    const r = await api('/api/routes/rule', { method: 'POST', body: { action, route, kind, value } });
    state.routesData = r.snapshot;
    renderRoutesPage();
    toast(action === 'add' ? '已添加规则，点击热应用生效' : '已删除规则');
  } catch (e) { toast(e.message); }
}

async function testRouteGroupDelay(coreGroup) {
  toast(`正在测速 [${coreGroup}]…`);
  try {
    await api('/api/proxies/delay', { method: 'POST', body: { group: coreGroup } });
    await loadRoutes(true);
    toast('测速完成');
  } catch (e) { toast('测速失败：' + e.message); }
}

/* ---- Nodes & Single-Node Export ---- */
function jumpGroup(name) {
  state.activeGroup = name;
  switchTab('nodes');
}

async function loadProxies(force = false) {
  if (state.proxies && !force) { renderGroupTabs(); renderNodes(); return; }
  try {
    const data = await api('/api/proxies');
    state.proxies = data;
    if (!state.activeGroup || !data.groups.some(g => g.name === state.activeGroup)) {
      state.activeGroup = data.groups[0]?.name || '';
    }
    renderGroupTabs();
    renderNodes();
  } catch (e) {
    $('nodes-container').innerHTML = `<div class="empty-card">读取节点失败：${esc(e.message)}</div>`;
  }
}

function renderGroupTabs() {
  const groups = state.proxies?.groups || [];
  $('group-tabs').innerHTML = groups.map(g => `
    <button class="group-tab ${g.name === state.activeGroup ? 'active' : ''}" onclick="selectGroupTab('${esc(g.name)}')">
      <span>${esc(g.name)}</span>
      <span class="muted small">${g.all.length}</span>
    </button>`).join('');
}

function selectGroupTab(name) {
  state.activeGroup = name;
  renderGroupTabs();
  renderNodes();
}

function toggleNodeLayout() {
  state.nodeListMode = !state.nodeListMode;
  $('btn-node-layout').textContent = state.nodeListMode ? '切换卡片视图' : '切换列表视图';
  renderNodes();
}

function toggleNodeRegFilter(code) {
  const arr = state.nodeRegFilter || [];
  const i = arr.indexOf(code);
  if (i >= 0) arr.splice(i, 1); else arr.push(code);
  state.nodeRegFilter = arr;
  renderNodes();
}

function renderNodes() {
  const box = $('nodes-container');
  box.className = 'nodes-grid mt-12' + (state.nodeListMode ? ' list-mode' : '');
  const group = (state.proxies?.groups || []).find(g => g.name === state.activeGroup);
  if (!group) { box.innerHTML = '<div class="empty-card">暂无可用策略组</div>'; return; }
  const q = ($('node-search').value || '').trim().toLowerCase();
  const nodesMap = state.proxies.nodes || {};
  const metaByName = {};
  (state.routesData?.nodes || []).forEach(n => { metaByName[n.name] = n; });
  const regions = state.routesData?.regions || [];
  const providers = state.routesData?.providers || [];
  const npf = state.nodeProvFilter || '';
  const nrf = state.nodeRegFilter || [];

  // Render quick airport + region filter pills on Nodes tab
  const bar = $('node-filter-bars');
  if (bar) {
    const provPills = providers.length > 1 ? `
      <div class="pill-wrap mb-8">
        <button class="region-pill ${!npf ? 'active' : ''}" onclick="state.nodeProvFilter=''; renderNodes()">全部机场</button>
        ${providers.map(p => `<button class="region-pill ${npf === p.key ? 'active' : ''}" onclick="state.nodeProvFilter='${esc(p.key)}'; renderNodes()">${esc(p.name)}</button>`).join('')}
      </div>` : '';
    const regPills = regions.length ? `
      <div class="pill-wrap">
        <button class="region-pill ${nrf.length === 0 ? 'active' : ''}" onclick="state.nodeRegFilter=[]; renderNodes()">全部地区</button>
        ${regions.map(r => `<button class="region-pill ${nrf.includes(r.code) ? 'active' : ''}" onclick="toggleNodeRegFilter('${esc(r.code)}')"><span>${esc(r.flag || r.code)}</span><span>${esc(r.name)}</span></button>`).join('')}
      </div>` : '';
    bar.innerHTML = provPills + regPills;
  }

  const list = group.all.filter(n => {
    const meta = metaByName[n];
    if (npf && (!meta || meta.provider !== npf)) return false;
    if (nrf.length && (!meta || !nrf.includes(meta.country))) return false;
    if (!q) return true;
    return n.toLowerCase().includes(q) ||
      (nodesMap[n]?.type || '').toLowerCase().includes(q) ||
      (meta?.country || '').toLowerCase().includes(q) ||
      (meta?.city || '').toLowerCase().includes(q) ||
      (meta?.provider || '').toLowerCase().includes(q);
  });
  $('node-count-info').textContent = `${group.type} · 当前：${group.now || '—'} · 显示 ${list.length}/${group.all.length}`;

  box.innerHTML = list.map(name => {
    const info = nodesMap[name] || { name, type: 'Node' };
    const lastDelay = info.history?.length ? info.history[info.history.length - 1].delay : 0;
    const delayCls = lastDelay <= 0 ? 'muted' : lastDelay < 150 ? 'good' : lastDelay < 350 ? 'warn' : 'signal';
    const isNow = group.now === name;
    let dispName = name, provTag = '';
    const m = name.match(/^(.*)\s+\[([^\[\]]+)\]$/);
    if (m) { dispName = m[1]; provTag = m[2]; }
    return `
      <div class="node-card ${isNow ? 'active' : ''}" data-node="${esc(name)}"
           onclick="selectNode('${esc(group.name)}','${esc(name)}')"
           oncontextmenu="openNodeMenu(event, '${esc(group.name)}', '${esc(name)}')">
        <div class="node-name">${isNow ? '● ' : ''}${esc(dispName)}</div>
        <div class="node-foot">
          <div class="row-gap-sm">
            ${provTag ? `<span class="prov-badge">${esc(provTag)}</span>` : ''}
            <span class="node-type">${esc(info.type || 'PROXY')}</span>
          </div>
          <div class="node-actions">
            <span class="mono ${delayCls}">${lastDelay > 0 ? lastDelay + ' ms' : '—'}</span>
            <button class="node-exp-btn" title="右键或点击导出节点到剪贴板" onclick="event.stopPropagation(); openNodeMenu(event, '${esc(group.name)}', '${esc(name)}')">导出 ▾</button>
          </div>
        </div>
      </div>`;
  }).join('');
}

async function selectNode(group, node) {
  try {
    await api('/api/proxies/select', { method: 'POST', body: { group, node } });
    toast(`已切换 [${group}] → ${node}`);
    await loadProxies(true);
    loadOverview();
  } catch (e) {
    toast('切换失败：' + e.message);
  }
}

async function testActiveGroupDelay() {
  if (!state.activeGroup) return;
  const btn = $('btn-test-group');
  btn.disabled = true; btn.textContent = '测速中…';
  try {
    const res = await api('/api/proxies/delay', { method: 'POST', body: { group: state.activeGroup } });
    const count = Object.keys(res.delays || {}).length;
    toast(`测速完成：${count} 个节点响应`);
    await loadProxies(true);
  } catch (e) {
    toast('测速失败：' + e.message);
  } finally {
    btn.disabled = false; btn.textContent = '批量测真连接';
  }
}

function openNodeMenu(ev, group, node) {
  ev.preventDefault();
  state.ctxNode = { group, node };
  const menu = $('node-ctx-menu');
  menu.classList.remove('hidden');
  const x = Math.min(ev.clientX, window.innerWidth - 225);
  const y = Math.min(ev.clientY, window.innerHeight - 175);
  menu.style.left = Math.max(8, x) + 'px';
  menu.style.top = Math.max(8, y) + 'px';
}

document.addEventListener('click', () => $('node-ctx-menu').classList.add('hidden'));
$('ctx-select').onclick = () => state.ctxNode && selectNode(state.ctxNode.group, state.ctxNode.node);
$('ctx-delay').onclick = async () => {
  if (!state.ctxNode) return;
  try {
    const r = await api('/api/proxies/delay', { method: 'POST', body: { node: state.ctxNode.node } });
    toast(`${state.ctxNode.node}: ${r.delay} ms`);
    loadProxies(true);
  } catch (e) { toast('测速超时：' + e.message); }
};
$('ctx-export-uri').onclick = async () => {
  if (!state.ctxNode) return;
  try {
    const exp = await api('/api/proxies/export?name=' + encodeURIComponent(state.ctxNode.node));
    if (!exp.uri) return toast('该节点协议不支持标准分享链接，请改用 YAML 导出');
    copyText(exp.uri, '节点分享链接');
  } catch (e) { toast(e.message); }
};
$('ctx-export-yaml').onclick = async () => {
  if (!state.ctxNode) return;
  try {
    const exp = await api('/api/proxies/export?name=' + encodeURIComponent(state.ctxNode.node));
    copyText(exp.yaml, '单节点 Mihomo YAML');
  } catch (e) { toast(e.message); }
};

/* ---- Multi-Provider Aggregation Pool & Age ---- */
async function loadProviders() {
  try {
    const [pData, kData] = await Promise.all([api('/api/providers'), api('/api/profiles/age-keys')]);
    renderProvidersList(pData);
    $('age-key-count').textContent = `${kData.count || 0} 把`;
    $('age-key-list').textContent = (kData.keys || []).length ? kData.keys.join('   ') : '暂未保存 Age 私钥';
  } catch (e) {
    toast('加载提供商失败：' + e.message);
  }
}

function renderProvidersList(pData) {
  const list = pData.providers || pData.profiles || [];
  state.providers = list;
  const enabledCount = pData.enabledCount ?? list.filter(p => p.enabled).length;
  const totalNodes = pData.totalNodes ?? list.filter(p => p.enabled).reduce((s, p) => s + (p.nodeCount || 0), 0);

  $('profiles-count').textContent = `${list.length} 个`;
  const badge = $('providers-pool-badge');
  if (badge) {
    badge.className = enabledCount > 0 ? 'chip chip-good' : 'chip chip-warn';
    badge.textContent = `已启用 ${enabledCount} 个机场 · 聚合 ${totalNodes} 个节点`;
  }

  let enabledRank = 0;
  $('profile-list').innerHTML = list.length ? list.map(p => {
    const rank = p.enabled ? ++enabledRank : 0;
    const busy = !!state.providerBusy[p.id];
    const flags = (p.regions || []).join(' ');
    const fmtTag = p.encrypted ? '<span class="chip chip-warn">Age 密文</span>'
      : p.format === 'uri' ? '<span class="chip chip-muted">URI 列表</span>' : '';
    return `
      <div class="provider-card ${p.enabled ? 'enabled' : ''} ${p.lastError ? 'has-err' : ''}">
        <div class="grow" style="min-width:210px">
          <div class="row-gap-sm wrap-row">
            ${rank ? `<span class="chip chip-accent mono">#${rank}</span>` : ''}
            <strong style="font-size:14px">${esc(p.name)}</strong>
            <span class="chip chip-muted">${p.sourceDir === 'openclash' ? 'OpenClash' : 'FishLine'}</span>
            ${fmtTag}
            ${p.url ? '<span class="chip chip-accent">订阅链接</span>' : ''}
          </div>
          <div class="muted small mono mt-8">
            ${p.nodeCount} 节点 · ${fmtBytes(p.size)} · ${esc(p.updatedAt || p.modTime)}
            ${flags ? ` · <span class="region-flags">${esc(flags)}</span>` : ''}
          </div>
          ${p.lastError ? `<div class="warn small mt-8">⚠ ${esc(p.lastError)}</div>` : ''}
        </div>
        <div class="row-gap-sm wrap-row">
          ${p.enabled ? `
            <button class="mini-btn" title="提升机场排序优先级" ${busy ? 'disabled' : ''} onclick="moveProvider('${esc(p.id)}','up')">↑</button>
            <button class="mini-btn" title="降低机场排序优先级" ${busy ? 'disabled' : ''} onclick="moveProvider('${esc(p.id)}','down')">↓</button>
          ` : ''}
          ${p.url ? `<button class="mini-btn" ${busy ? 'disabled' : ''} onclick="refreshProvider('${esc(p.id)}')">更新</button>` : ''}
          ${p.removable ? `<button class="mini-btn" style="color:var(--signal)" ${busy ? 'disabled' : ''} onclick="deleteProvider('${esc(p.id)}','${esc(p.name)}')">删除</button>` : ''}
          <label class="switch" title="${p.enabled ? '关闭此机场（移出实时聚合池）' : '开启此机场（立即并入实时聚合池与全部路由组）'}">
            <input type="checkbox" ${p.enabled ? 'checked' : ''} ${busy ? 'disabled' : ''} onchange="toggleProvider('${esc(p.id)}', this.checked)" />
            <span class="slider"></span>
          </label>
        </div>
      </div>`;
  }).join('') : '<div class="empty-card">未发现任何订阅或机场配置文件，可在右侧直接添加</div>';
}

async function toggleProvider(id, enabled) {
  state.providerBusy[id] = true;
  renderProvidersList({ providers: state.providers });
  toast(enabled ? '正在将该机场并入实时聚合池…' : '正在将该机场移出聚合池…');
  try {
    const res = await api('/api/providers/toggle', { method: 'POST', body: { id, enabled } });
    delete state.providerBusy[id];
    renderProvidersList(res);
    if (res.routes) state.routesData = res.routes;
    loadOverview();
    loadProxies(true);
    toast(enabled ? '已并入聚合池，所有路由组立即生效' : '已停用并重新聚合节点池');
  } catch (e) {
    delete state.providerBusy[id];
    toast('操作未生效（已保护原网络）：' + e.message);
    loadProviders();
  }
}

async function moveProvider(id, direction) {
  state.providerBusy[id] = true;
  try {
    const res = await api('/api/providers/move', { method: 'POST', body: { id, direction } });
    delete state.providerBusy[id];
    renderProvidersList(res);
    if (res.routes) state.routesData = res.routes;
    loadOverview();
    toast('已更新机场优先排序并实时生效');
  } catch (e) {
    delete state.providerBusy[id];
    toast('排序失败：' + e.message);
    loadProviders();
  }
}

async function addProvider() {
  const btn = $('btn-import');
  const box = $('imp-result');
  btn.disabled = true; btn.textContent = '拉取并实时聚合中…';
  box.classList.add('hidden');
  try {
    const res = await api('/api/providers/add', {
      method: 'POST',
      body: {
        name: $('imp-name').value.trim(),
        url: $('imp-url').value.trim(),
        content: $('imp-content').value,
        targetDir: 'fishline',
        useProxy: $('imp-proxy').checked,
        ageKey: $('imp-age-key').value.trim(),
      },
    });
    box.classList.remove('hidden');
    const p = res.provider || res.profile || {};
    box.textContent = `✓ 已添加并立即并入聚合池：${p.name || ''}（${p.nodeCount || 0} 节点）${res.decryptedAge ? ' · 已自动解密 Age' : ''}\n现在即可在「路由组」和「节点」中直接使用`;
    $('imp-name').value = '';
    $('imp-url').value = '';
    $('imp-content').value = '';
    renderProvidersList(res);
    if (res.routes) state.routesData = res.routes;
    loadOverview();
    loadProxies(true);
    toast('新订阅已自动聚合生效');
  } catch (e) {
    box.classList.remove('hidden');
    box.textContent = '✗ ' + e.message;
    toast('添加失败：' + e.message);
    loadProviders();
  } finally {
    btn.disabled = false; btn.textContent = '添加并立即聚合生效';
  }
}

async function refreshProvider(id) {
  state.providerBusy[id] = true;
  renderProvidersList({ providers: state.providers });
  toast('正在拉取最新订阅并重新聚合…');
  try {
    const res = await api('/api/providers/refresh', { method: 'POST', body: { id } });
    delete state.providerBusy[id];
    renderProvidersList(res);
    if (res.routes) state.routesData = res.routes;
    loadOverview();
    loadProxies(true);
    toast('订阅已更新并热聚合生效');
  } catch (e) {
    delete state.providerBusy[id];
    toast('更新失败：' + e.message);
    loadProviders();
  }
}

async function refreshAllProviders() {
  const b = $('btn-refresh-all-prov');
  if (b) { b.disabled = true; b.textContent = '全部更新中…'; }
  try {
    const res = await api('/api/providers/refresh', { method: 'POST', body: { all: true } });
    renderProvidersList(res);
    if (res.routes) state.routesData = res.routes;
    loadOverview();
    loadProxies(true);
    toast(res.refreshed > 0 ? `已更新 ${res.refreshed} 个链接订阅并重新聚合` : '当前已同步全部本地订阅并重新聚合');
  } catch (e) {
    toast('更新失败：' + e.message);
  } finally {
    if (b) { b.disabled = false; b.textContent = '全部更新订阅'; }
  }
}

async function deleteProvider(id, name) {
  if (!confirm(`确认删除 FishLine 订阅「${name}」？删除后将自动重新聚合剩余机场。`)) return;
  try {
    const res = await api('/api/providers/delete', { method: 'POST', body: { id } });
    renderProvidersList(res);
    if (res.routes) state.routesData = res.routes;
    loadOverview();
    loadProxies(true);
    toast(`已删除「${name}」`);
  } catch (e) {
    toast('删除失败：' + e.message);
  }
}

async function saveRouterAgeKey() {
  const secret = $('new-age-key').value.trim();
  if (!secret) return toast('请输入 Age 私钥');
  try {
    await api('/api/profiles/age-keys', { method: 'POST', body: { secret } });
    $('new-age-key').value = '';
    toast('Age 私钥已安全保存（权限 0600）');
    loadProviders();
  } catch (e) { toast(e.message); }
}

/* ---- Bettbox 12-Module Toolbox ---- */
function renderQuickTools() {
  $('home-quick-tools').innerHTML = TOOLS.slice(0, 6).map(t => `
    <button class="qt-btn" onclick="openTool('${t.id}')">
      <span class="qt-ico" style="background:${t.color}22;color:${t.color}">${t.icon}</span>
      <div><div style="font-weight:700;font-size:13px">${t.name}</div><div class="muted small">${t.desc.slice(0, 14)}…</div></div>
    </button>`).join('');
}

function renderBento() {
  $('tb-grid-view').classList.remove('hidden');
  $('tb-detail-view').classList.add('hidden');
  $('bento-grid').innerHTML = TOOLS.map(t => `
    <button class="bento-card ${t.wide ? 'wide' : ''}" onclick="openTool('${t.id}')">
      <div class="row-between">
        <span class="bento-ico" style="background:${t.color}22;color:${t.color}">${t.icon}</span>
        <span class="muted small">→</span>
      </div>
      <div>
        <div class="bento-title">${t.name}</div>
        <div class="bento-desc">${t.desc}</div>
      </div>
    </button>`).join('');
}

function syncToolboxProxy(val) {
  $('tb-use-proxy').checked = val;
  $('tb-detail-proxy').checked = val;
}

function openTool(id) {
  if (state.tab !== 'toolbox') switchTab('toolbox');
  state.activeTool = id;
  const meta = TOOLS.find(t => t.id === id) || TOOLS[0];
  $('tb-detail-title').textContent = meta.name;
  $('tb-detail-proxy').checked = $('tb-use-proxy').checked;
  $('tb-grid-view').classList.add('hidden');
  $('tb-detail-view').classList.remove('hidden');
  const body = $('tb-detail-body');

  if (id === 'speedtest') renderToolSpeedTest(body);
  else if (id === 'ip_lookup') renderToolIP(body);
  else if (id === 'media_unlock') renderToolUnlock(body);
  else if (id === 'route_trace') renderToolRouteTrace(body);
  else if (id === 'dns_query') renderToolDNS(body);
  else if (id === 'nat_test') renderToolNAT(body);
  else if (id === 'local_ping') renderToolPing(body);
  else if (id === 'traceroute') renderToolTraceroute(body);
  else if (id === 'iperf') renderToolIPerf(body);
  else if (id === 'mrs_lookup') renderToolMRS(body);
  else if (id === 'age_tool') renderToolAge(body);
  else if (id === 'traffic_stats') renderToolTraffic(body);
}

function closeTool() {
  if (state.speedSource) { state.speedSource.close(); state.speedSource = null; }
  state.activeTool = '';
  renderBento();
}

/* Tool 1: Bettbox 270° Speed Test */
function renderToolSpeedTest(body) {
  const servers = state.overview?.speedServers || [
    { id: 'cloudflare', name: 'Global · Cloudflare' },
    { id: 'apple', name: 'China · Apple' },
    { id: 'cf25', name: 'Cloudflare 25MB' },
  ];
  const st = state.speedState;
  body.innerHTML = `
    <div class="speed-layout">
      <div class="card gauge-box">
        <canvas id="speed-gauge" width="280" height="240"></canvas>
        <button class="btn btn-primary" id="st-btn" style="min-width:168px;border-radius:999px" onclick="toggleSpeedTest()">▶ 开始测速</button>
        <div class="speed-tiles">
          <div class="metric-tile"><span class="muted small">下载速度</span><strong class="mono accent" id="st-down">—</strong></div>
          <div class="metric-tile"><span class="muted small">上传速度</span><strong class="mono" id="st-up">—</strong></div>
          <div class="metric-tile"><span class="muted small">延迟</span><strong class="mono good" id="st-ping">—</strong></div>
          <div class="metric-tile"><span class="muted small">抖动</span><strong class="mono" id="st-jitter">—</strong></div>
        </div>
      </div>
      <div class="card form-stack">
        <div class="card-title">测速服务器节点</div>
        <div class="pill-wrap">
          ${servers.map(s => `<button class="group-tab ${st.server === s.id ? 'active' : ''}" onclick="pickSpeedSrv('${s.id}', this)">${esc(s.name)}</button>`).join('')}
        </div>
        <label class="field">
          <span>自定义下载测速 URL（可选）</span>
          <input class="input mono" id="st-custom" value="${esc(st.customUrl)}" placeholder="https://speed.cloudflare.com/__down?bytes=10000000" />
        </label>
        <div class="muted small">测速直接从旁路由发起，完整衡量旁路由代理或宽带出口的真实吞吐与抖动。</div>
      </div>
    </div>`;
  drawSpeedGauge();
}

function pickSpeedSrv(id, el) {
  state.speedState.server = id;
  el.parentElement.querySelectorAll('.group-tab').forEach(b => b.classList.remove('active'));
  el.classList.add('active');
}

function gaugeFraction(mbps) {
  const ticks = [0, 5, 10, 50, 100, 250, 500, 750, 1000];
  if (mbps <= 0) return 0;
  if (mbps >= 1000) return 1;
  for (let i = 1; i < ticks.length; i++) {
    if (mbps <= ticks[i]) {
      return ((i - 1) + (mbps - ticks[i - 1]) / (ticks[i] - ticks[i - 1])) / (ticks.length - 1);
    }
  }
  return 1;
}

function drawSpeedGauge() {
  const cv = $('speed-gauge');
  if (!cv) return;
  const ctx = cv.getContext('2d');
  const w = cv.width, h = cv.height, cx = w / 2, cy = h * 0.54, r = 94;
  ctx.clearRect(0, 0, w, h);
  const style = getComputedStyle(document.documentElement);
  const trackCol = style.getPropertyValue('--hair').trim();
  const accent = state.speedState.phase === 'upload' ? '#8e5bd0' : style.getPropertyValue('--accent').trim();
  const ink = style.getPropertyValue('--ink').trim();
  const mute = style.getPropertyValue('--mute').trim();

  const start = Math.PI * 0.75, sweep = Math.PI * 1.5;
  ctx.lineWidth = 14; ctx.lineCap = 'round';
  ctx.beginPath(); ctx.arc(cx, cy, r, start, start + sweep); ctx.strokeStyle = trackCol; ctx.stroke();

  const frac = gaugeFraction(state.speedState.live);
  if (frac > 0.005) {
    ctx.beginPath(); ctx.arc(cx, cy, r, start, start + sweep * frac); ctx.strokeStyle = accent; ctx.stroke();
  }
  const labels = ['0', '5', '10', '50', '100', '250', '500', '750', '1G+'];
  ctx.font = '600 11px ui-monospace, monospace'; ctx.fillStyle = mute; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
  labels.forEach((lbl, i) => {
    const ang = start + sweep * (i / (labels.length - 1));
    ctx.fillText(lbl, cx + Math.cos(ang) * (r - 24), cy + Math.sin(ang) * (r - 24));
  });

  const phaseMap = { idle: '准备就绪', connecting: '正在连接节点…', latency: '正在测试延迟…', download: '下载测速中', upload: '上传测速中', done: '测速完成' };
  ctx.fillStyle = mute; ctx.font = '600 12px system-ui, sans-serif';
  ctx.fillText(phaseMap[state.speedState.phase] || '准备就绪', cx, cy - 8);
  ctx.fillStyle = ink; ctx.font = '700 30px ui-monospace, monospace';
  const valTxt = state.speedState.live > 0.01 ? state.speedState.live.toFixed(1) : '—';
  ctx.fillText(valTxt, cx, cy + 26);
  ctx.fillStyle = accent; ctx.font = '600 12px ui-monospace, monospace';
  ctx.fillText('Mbps', cx, cy + 52);
}

function toggleSpeedTest() {
  if (state.speedSource) {
    state.speedSource.close(); state.speedSource = null;
    $('st-btn').textContent = '▶ 开始测速';
    return;
  }
  const custom = ($('st-custom')?.value || '').trim();
  state.speedState = { ...state.speedState, phase: 'connecting', live: 0, down: 0, up: 0, ping: 0, jitter: 0, customUrl: custom };
  drawSpeedGauge();
  $('st-btn').textContent = '■ 停止测速';
  const q = new URLSearchParams({ server: state.speedState.server, useProxy: $('tb-detail-proxy').checked ? '1' : '0' });
  if (custom) q.set('customUrl', custom);
  const es = new EventSource('/api/toolbox/speedtest/stream?' + q.toString());
  state.speedSource = es;
  es.addEventListener('progress', ev => {
    const p = JSON.parse(ev.data);
    state.speedState.phase = p.phase;
    state.speedState.live = p.liveMbps || 0;
    if (p.downloadMbps > 0) { state.speedState.down = p.downloadMbps; $('st-down').textContent = p.downloadMbps.toFixed(1) + ' Mbps'; }
    if (p.uploadMbps > 0) { state.speedState.up = p.uploadMbps; $('st-up').textContent = p.uploadMbps.toFixed(1) + ' Mbps'; }
    if (p.latencyMs > 0) { state.speedState.ping = p.latencyMs; $('st-ping').textContent = p.latencyMs.toFixed(1) + ' ms'; }
    if (p.jitterMs > 0) { state.speedState.jitter = p.jitterMs; $('st-jitter').textContent = p.jitterMs.toFixed(1) + ' ms'; }
    drawSpeedGauge();
  });
  es.addEventListener('done', ev => {
    const r = JSON.parse(ev.data);
    state.speedState.phase = 'done';
    state.speedState.live = r.downloadMbps || r.mbps || 0;
    if (r.downloadMbps > 0) $('st-down').textContent = r.downloadMbps.toFixed(1) + ' Mbps';
    if (r.uploadMbps > 0) $('st-up').textContent = r.uploadMbps.toFixed(1) + ' Mbps';
    if (r.latencyMs > 0) $('st-ping').textContent = r.latencyMs.toFixed(1) + ' ms';
    if (r.jitterMs > 0) $('st-jitter').textContent = r.jitterMs.toFixed(1) + ' ms';
    drawSpeedGauge();
    es.close(); state.speedSource = null;
    $('st-btn').textContent = '▶ 开始测速';
    toast('测速完成');
  });
  es.addEventListener('error', ev => {
    let msg = '测速中断';
    try { msg = JSON.parse(ev.data).error || msg; } catch {}
    toast(msg);
    es.close(); state.speedSource = null;
    $('st-btn').textContent = '▶ 开始测速';
  });
}

/* Tool 2: Bettbox 1:1 Scamalytics IP & Risk Details */
function renderToolIP(body = $('tb-detail-body')) {
  const sources = [
    { id: 'scamalytics', label: 'Scamalytics' },
    { id: 'ip-api', label: 'ip-api.com' },
    { id: 'geojs', label: 'GeoJS' },
    { id: 'ipip', label: 'IPIP 国内' },
  ];
  const d = state.ipData;
  const dir = state.ipDirectData;
  let resultHTML = '<div class="empty-card">点击「立即检测出口 IP」或输入任意 IP，按 Bettbox 数据源获取完整风险评分、5 项黑名单标记与 6 项代理类型。</div>';

  if (d) {
    const ipShow = state.ipMasked ? '•••.•••.•••.•••' : d.ip;
    const score = d.fraudScore || 0;
    let riskLabel = '低风险', riskCls = 'chip-good', thumbCol = '#2e9e5b';
    if (d.scoreKnown) {
      if (score >= 75) { riskLabel = '极高风险'; riskCls = 'chip-signal'; thumbCol = '#dc3838'; }
      else if (score >= 50) { riskLabel = '高风险'; riskCls = 'chip-signal'; thumbCol = '#dc3838'; }
      else if (score >= 25) { riskLabel = '中风险'; riskCls = 'chip-warn'; thumbCol = '#c57f0a'; }
    } else if (!d.nativeIP) {
      riskLabel = d.riskLevel || '中风险 · 机房 ASN'; riskCls = 'chip-warn'; thumbCol = '#c57f0a';
    }

    const flagged = [];
    (d.datacenter || []).forEach(c => { if (c.hit) flagged.push(PROXY_TYPE_ZH[c.name] || c.name); });
    (d.proxyTypes || []).forEach(c => { const n = PROXY_TYPE_ZH[c.name] || c.name; if (c.hit && !flagged.includes(n)) flagged.push(n); });

    const hostingHTML = (d.nativeIP && flagged.length === 0)
      ? `<span class="native-badge">✓ 优质原生 IP</span>`
      : flagged.length
        ? flagged.map(f => `<span class="risk-pill hit-warn">! ${esc(f)}</span>`).join('')
        : `<span class="muted small">当前数据源未返回机房/代理标记，可切换 Scamalytics 查看完整风控</span>`;

    const blHTML = (d.blacklists || []).length ? `
      <div class="mt-12">
        <div class="muted small">黑名单标记</div>
        <div class="pill-wrap">
          ${d.blacklists.map(b => `<span class="risk-pill ${b.hit ? 'hit-red' : ''}">${b.hit ? '!' : '○'} ${esc(b.name)}</span>`).join('')}
        </div>
      </div>` : '';

    const ptHTML = (d.proxyTypes || []).length ? `
      <div class="mt-12">
        <div class="muted small">代理类型</div>
        <div class="pill-wrap">
          ${d.proxyTypes.map(p => `<span class="risk-pill ${p.hit ? 'hit-warn' : ''}">${p.hit ? '!' : '○'} ${esc(PROXY_TYPE_ZH[p.name] || p.name)}</span>`).join('')}
        </div>
      </div>` : '';

    const provCity = [d.region, d.city && d.city !== d.region ? d.city : ''].filter(Boolean).join(' · ') || '—';

    resultHTML = `
      <div class="card">
        <div class="row-between wrap-row">
          <div class="row-gap">
            <span class="flag-badge">${esc((d.country || '🌐').toUpperCase())}</span>
            <div>
              <div class="mono" style="font-size:22px;font-weight:700">${esc(ipShow)}</div>
              <div class="muted small">${esc(d.riskReason || '')}</div>
            </div>
          </div>
          <div class="row-gap-sm">
            <span class="chip ${riskCls}">${esc(riskLabel)}</span>
            ${d.rttMs ? `<span class="chip chip-accent mono">${d.rttMs} ms</span>` : ''}
          </div>
        </div>
        ${d.scoreKnown ? `
          <div class="ip-score-bar-wrap">
            <div class="row-between small mb-8">
              <span><span class="muted">风控评分</span> <strong class="mono" style="color:${thumbCol}">${score} / 100</strong></span>
              <span class="muted">0 为极净，100 为极高风险</span>
            </div>
            <div class="ip-score-track"><div class="ip-score-thumb" style="left:${Math.max(0, Math.min(100, score))}%;border-color:${thumbCol}"></div></div>
          </div>` : ''}
      </div>

      <div class="card mt-12">
        <div class="muted small">机房或代理</div>
        <div class="pill-wrap">${hostingHTML}</div>
        ${blHTML}
        ${ptHTML}
      </div>

      <div class="card mt-12">
        <div class="geo-grid">
          <div><div class="muted small">国家 / 地区</div><div class="geo-val">${esc(d.country ? '[' + d.country + '] ' : '')}${esc(d.countryName || d.country || '—')}</div></div>
          <div><div class="muted small">省份 / 城市</div><div class="geo-val">${esc(provCity)}</div></div>
          <div><div class="muted small">归属 / ASN</div><div class="geo-val mono">${esc(d.asn || '—')}</div></div>
          <div><div class="muted small">运营商</div><div class="geo-val">${esc(d.org || '—')}</div></div>
        </div>
      </div>
      <div class="source-footer">数据来源 ${esc(d.source || 'Multi-Source')}</div>`;
  }

  const directHTML = dir ? `
    <div class="card mt-12">
      <div class="row-between wrap-row">
        <div>
          <div class="muted small">本机直连对照 IP</div>
          <div class="mono" style="font-size:16px;font-weight:700">${esc(state.ipMasked ? '•••.•••.•••.•••' : dir.ip)}</div>
        </div>
        <div class="muted small">${esc([dir.countryName || dir.country, dir.city, dir.org, dir.source].filter(Boolean).join(' · '))}</div>
      </div>
    </div>` : '';

  body.innerHTML = `
    <div class="col-stack">
      <div class="row-gap-sm wrap-row">
        <input class="input mono grow" id="ip-target-input" placeholder="输入任意 IP 查询（留空自动检测当前出口 IP）" />
        <button class="btn btn-primary" onclick="runToolIP(false)">查询检测</button>
        <button class="btn" onclick="runToolIP(true)">检测当前出口</button>
        <button class="btn" onclick="toggleIPMask()">隐藏/显示 IP</button>
        <button class="btn" onclick="runDirectIP()">对比直连 IP</button>
      </div>
      <div class="seg-control" style="grid-template-columns:repeat(4,1fr)">
        ${sources.map(s => `<button class="seg-btn ${state.ipSource === s.id ? 'active' : ''}" onclick="setIPSource('${s.id}')">${s.label}</button>`).join('')}
      </div>
      <div>${resultHTML}${directHTML}</div>
    </div>`;
}

function setIPSource(src) {
  state.ipSource = src;
  runToolIP(false);
}

async function runToolIP(clearTarget) {
  if (clearTarget && $('ip-target-input')) $('ip-target-input').value = '';
  const target = ($('ip-target-input')?.value || '').trim();
  toast(`正在从 ${state.ipSource} 查询 IP 风险详情…`);
  try {
    const res = await api('/api/toolbox/ip', {
      method: 'POST',
      body: { target, source: state.ipSource, useProxy: $('tb-detail-proxy').checked },
    });
    state.ipData = res;
    renderHomeIP();
    renderToolIP();
  } catch (e) { toast('查询失败：' + e.message); }
}

async function runDirectIP() {
  toast('正在检测旁路由直连出口 IP…');
  try {
    state.ipDirectData = await api('/api/toolbox/ip', {
      method: 'POST',
      body: { target: '', source: state.ipSource, useProxy: false },
    });
    renderToolIP();
  } catch (e) { toast('直连检测失败：' + e.message); }
}

/* Tool 3: Media & AI Unlock */
function renderToolUnlock(body) {
  body.innerHTML = `
    <div class="card">
      <div class="row-between wrap-row mb-12">
        <div class="muted small">并发探测 OpenAI、Claude、Gemini、Netflix、Disney+、YouTube、TikTok 与 GitHub Copilot</div>
        <button class="btn btn-primary" id="btn-unlock" onclick="runToolUnlock()">开始全面检测</button>
      </div>
      <div class="unlock-grid" id="unlock-out"><div class="empty-card" style="grid-column:1/-1">点击「开始全面检测」开始探测</div></div>
    </div>`;
}
async function runToolUnlock() {
  const btn = $('btn-unlock'); btn.disabled = true; btn.textContent = '并发检测中…';
  try {
    const r = await api('/api/toolbox/unlock', { method: 'POST', body: { useProxy: $('tb-detail-proxy').checked } });
    $('unlock-out').innerHTML = (r.items || []).map(it => {
      const cls = it.status === 'unlocked' ? 'chip-good' : it.status === 'originals' ? 'chip-warn' : 'chip-signal';
      const txt = it.status === 'unlocked' ? '已解锁' : it.status === 'originals' ? '仅自制剧' : it.status === 'blocked' ? '区域受限' : it.status;
      return `<div class="metric-tile"><div class="row-between"><strong>${esc(it.service)}</strong><span class="chip ${cls}">${esc(txt)}</span></div><div class="muted small">${esc(it.detail || '')} ${it.rttMs ? '· ' + it.rttMs + 'ms' : ''}</div></div>`;
    }).join('');
  } catch (e) { toast(e.message); } finally { btn.disabled = false; btn.textContent = '开始全面检测'; }
}

/* Tool 4: Route Trace */
function renderToolRouteTrace(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm">
        <input class="input mono grow" id="rt-in" placeholder="输入域名、URL 或 IP（如 api.openai.com）" />
        <button class="btn btn-primary" onclick="runToolRouteTrace()">诊断命中</button>
      </div>
      <div id="rt-out"><div class="empty-card">输入目标域名或 IP，实时分析命中的 Mihomo 规则、策略组与当前出站节点。</div></div>
    </div>`;
}
async function runToolRouteTrace() {
  try {
    const r = await api('/api/toolbox/route-trace', { method: 'POST', body: { target: $('rt-in').value } });
    $('rt-out').innerHTML = `
      <div class="speed-tiles">
        <div class="metric-tile"><span class="muted small">命中规则</span><strong class="mono">${esc(r.rule)}</strong></div>
        <div class="metric-tile"><span class="muted small">目标路由组</span><strong class="accent">${esc(r.route)}</strong></div>
        <div class="metric-tile"><span class="muted small">当前出站节点</span><strong class="good">${esc(r.node)}</strong></div>
        <div class="metric-tile"><span class="muted small">扫描规则总数</span><strong class="mono">${r.total}</strong></div>
      </div>`;
  } catch (e) { toast(e.message); }
}

/* Tool 5: DNS Query */
function renderToolDNS(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm wrap-row">
        <input class="input mono grow" id="dns-dom" value="www.gstatic.com" placeholder="输入域名" />
        <select class="input" id="dns-type" style="width:100px"><option>A</option><option>AAAA</option><option>CNAME</option><option>TXT</option><option>MX</option><option>NS</option></select>
        <select class="input" id="dns-srv" style="width:210px">
          <option value="https://cloudflare-dns.com/dns-query">Cloudflare DoH</option>
          <option value="https://dns.google/dns-query">Google DoH</option>
          <option value="223.5.5.5:53">阿里 223.5.5.5</option>
          <option value="119.29.29.29:53">腾讯 119.29.29.29</option>
          <option value="127.0.0.1:53">旁路由本机 Dnsmasq</option>
        </select>
        <button class="btn btn-primary" onclick="runToolDNS()">查询</button>
      </div>
      <div id="dns-out" class="table-list"></div>
    </div>`;
}
async function runToolDNS() {
  try {
    const r = await api('/api/toolbox/dns', { method: 'POST', body: { domain: $('dns-dom').value, qtype: $('dns-type').value, server: $('dns-srv').value, useProxy: $('tb-detail-proxy').checked } });
    const recs = r.records || [];
    $('dns-out').innerHTML = recs.length ? recs.map(x => `<div class="table-row"><span class="chip chip-accent mono">${esc(x.type)}</span><strong class="mono grow">${esc(x.value)}</strong><span class="muted mono">TTL ${x.ttl}s</span></div>`).join('') : '<div class="empty-card">未返回记录</div>';
  } catch (e) { toast(e.message); }
}

/* Tool 6: NAT / STUN */
function renderToolNAT(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm">
        <input class="input mono grow" id="nat-srv" value="stun.miwifi.com:3478" />
        <button class="btn btn-primary" onclick="runToolNAT()">检测 NAT 类型</button>
      </div>
      <div id="nat-out"><div class="empty-card">通过 RFC 5389 双 STUN 探测旁路由公网 UDP 映射行为。</div></div>
    </div>`;
}
async function runToolNAT() {
  try {
    const r = await api('/api/toolbox/nat', { method: 'POST', body: { server: $('nat-srv').value } });
    $('nat-out').innerHTML = `<div class="speed-tiles">
      <div class="metric-tile"><span class="muted small">NAT 类型</span><strong class="accent">${esc(r.natType)}</strong></div>
      <div class="metric-tile"><span class="muted small">本机 UDP 端口</span><strong class="mono">${esc(r.localAddr)}</strong></div>
      <div class="metric-tile"><span class="muted small">主 STUN 映射</span><strong class="mono">${esc(r.mapped1 || '—')}</strong></div>
      <div class="metric-tile"><span class="muted small">副 STUN 映射</span><strong class="mono">${esc(r.mapped2 || '—')}</strong></div>
    </div>`;
  } catch (e) { toast(e.message); }
}

/* Tool 7: Local Ping */
function renderToolPing(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm wrap-row">
        <input class="input mono grow" id="ping-tgt" value="https://www.gstatic.com/generate_204" />
        <select class="input" id="ping-cnt" style="width:110px"><option value="4">4 次探测</option><option value="8">8 次探测</option><option value="12">12 次探测</option></select>
        <button class="btn btn-primary" onclick="runToolPing()">开始 Ping</button>
      </div>
      <div id="ping-out"></div>
    </div>`;
}
async function runToolPing() {
  try {
    const r = await api('/api/toolbox/ping', { method: 'POST', body: { target: $('ping-tgt').value, count: Number($('ping-cnt').value), useProxy: $('tb-detail-proxy').checked } });
    const ms = d => (d / 1e6).toFixed(1) + ' ms';
    $('ping-out').innerHTML = `
      <div class="speed-tiles">
        <div class="metric-tile"><span class="muted small">最小延迟</span><strong class="mono good">${ms(r.min)}</strong></div>
        <div class="metric-tile"><span class="muted small">平均延迟</span><strong class="mono accent">${ms(r.avg)}</strong></div>
        <div class="metric-tile"><span class="muted small">最大延迟</span><strong class="mono warn">${ms(r.max)}</strong></div>
        <div class="metric-tile"><span class="muted small">丢包率</span><strong class="mono">${(r.lossRate * 100).toFixed(0)}%</strong></div>
      </div>
      <div class="table-list mt-12">${(r.samples || []).map((s, i) => `<div class="table-row"><span class="mono muted">#${i + 1}</span><strong class="mono">${ms(s)}</strong></div>`).join('')}</div>`;
  } catch (e) { toast(e.message); }
}

/* Tool 8: Traceroute */
function renderToolTraceroute(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm wrap-row">
        <input class="input mono grow" id="tr-tgt" value="1.1.1.1" placeholder="域名或 IP 地址" />
        <select class="input" id="tr-mode" style="width:120px"><option value="fast">快速</option><option value="standard" selected>标准</option><option value="continuous">持续</option></select>
        <button class="btn btn-primary" id="tr-btn" onclick="runToolTraceroute()">开始追踪</button>
      </div>
      <div id="tr-out" class="table-list"><div class="empty-card">路由追踪直接从旁路由网卡发出探测，显示局域网出口到目标的真实跳数路径。</div></div>
    </div>`;
}
async function runToolTraceroute() {
  const b = $('tr-btn'); b.disabled = true; b.textContent = '追踪中…';
  try {
    const r = await api('/api/toolbox/traceroute', { method: 'POST', body: { target: $('tr-tgt').value, mode: $('tr-mode').value } });
    const hops = r.hops || [];
    $('tr-out').innerHTML = hops.length ? hops.map(h => `<div class="table-row"><span class="chip chip-muted mono">#${h.hop}</span><strong class="mono grow">${esc(h.host || '*')}</strong><span class="mono muted">${esc(h.rtt || '请求超时')}</span></div>`).join('') : `<pre class="status-box mono">${esc(r.raw || '无输出')}</pre>`;
  } catch (e) { toast(e.message); } finally { b.disabled = false; b.textContent = '开始追踪'; }
}

/* Tool 9: iPerf3 */
function renderToolIPerf(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm wrap-row">
        <input class="input mono grow" id="ipf-host" placeholder="iPerf3 服务器主机（如 iperf.he.net 或内网主机）" />
        <input class="input mono" id="ipf-port" type="number" value="5201" style="width:95px" />
        <label class="check-row"><input type="checkbox" id="ipf-rev" checked /> 下行 (-R)</label>
        <button class="btn btn-primary" id="ipf-btn" onclick="runToolIPerf()">开始基准</button>
      </div>
      <div id="ipf-out"><div class="empty-card">直接调用旁路由本机已安装的 iperf3 执行精确 TCP 吞吐测试。</div></div>
    </div>`;
}
async function runToolIPerf() {
  const b = $('ipf-btn'); b.disabled = true; b.textContent = '测试中…';
  try {
    const r = await api('/api/toolbox/iperf', { method: 'POST', body: { host: $('ipf-host').value, port: Number($('ipf-port').value), duration: 5, reverse: $('ipf-rev').checked } });
    $('ipf-out').innerHTML = `<div class="speed-tiles">
      <div class="metric-tile"><span class="muted small">上传吞吐</span><strong class="mono">${(r.sendMbps || 0).toFixed(1)} Mbps</strong></div>
      <div class="metric-tile"><span class="muted small">下载吞吐</span><strong class="mono accent">${(r.recvMbps || 0).toFixed(1)} Mbps</strong></div>
    </div><pre class="status-box mono mt-12">${esc(r.summary || '')}</pre>`;
  } catch (e) { toast(e.message); } finally { b.disabled = false; b.textContent = '开始基准'; }
}

/* Tool 10: MRS / Rules Search */
function renderToolMRS(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm">
        <input class="input mono grow" id="mrs-q" placeholder="搜索域名、CIDR 或策略关键词（如 openai / google / CN）" />
        <button class="btn btn-primary" onclick="runToolMRS()">搜索规则</button>
      </div>
      <div id="mrs-out" class="table-list"></div>
    </div>`;
}
async function runToolMRS() {
  try {
    const r = await api('/api/toolbox/mrs-lookup', { method: 'POST', body: { query: $('mrs-q').value } });
    const hits = r.hits || [];
    $('mrs-out').innerHTML = hits.length ? hits.map(h => `<div class="table-row"><strong class="mono grow">${esc(h.rule)}</strong><span class="chip chip-accent">${esc(h.route)}</span></div>`).join('') : '<div class="empty-card">未找到匹配规则</div>';
  } catch (e) { toast(e.message); }
}

/* Tool 11: Age Encryption */
function renderToolAge(body) {
  body.innerHTML = `
    <div class="card form-stack">
      <div class="row-gap-sm wrap-row">
        <button class="btn btn-primary" onclick="runAge('keygen')">生成全新 X25519 公私钥</button>
        <button class="btn" onclick="runAge('encrypt')">加密明文</button>
        <button class="btn" onclick="runAge('decrypt')">解密密文</button>
      </div>
      <label class="field"><span>公钥 / 私钥 / 口令</span><input class="input mono" id="age-keys" placeholder="age1... 或 AGE-SECRET-KEY-1... 或口令" /></label>
      <label class="field"><span>输入内容（YAML 明文或 Age 密文）</span><textarea class="input mono" id="age-data" rows="6"></textarea></label>
      <div id="age-out" class="status-box mono hidden"></div>
    </div>`;
}
async function runAge(mode) {
  try {
    const r = await api('/api/toolbox/age', { method: 'POST', body: { mode, keys: $('age-keys').value, data: $('age-data').value } });
    const box = $('age-out'); box.classList.remove('hidden');
    if (mode === 'keygen') {
      box.textContent = `Public Key (Recipient):\n${r.publicKey}\n\nSecret Key (请妥善保存):\n${r.secretKey}`;
      $('age-keys').value = r.publicKey;
    } else {
      box.textContent = r.output || '';
    }
    toast('Age 操作完成');
  } catch (e) { toast(e.message); }
}

/* Tool 12: Live Traffic Stats */
async function renderToolTraffic(body) {
  body.innerHTML = '<div class="empty-card">正在读取旁路由实时流量统计…</div>';
  try {
    const t = await api('/api/toolbox/traffic');
    body.innerHTML = `
      <div class="col-stack">
        <div class="speed-tiles">
          <div class="metric-tile"><span class="muted small">实时下行</span><strong class="mono accent">${fmtBytes(t.downRate)}/s</strong></div>
          <div class="metric-tile"><span class="muted small">实时上行</span><strong class="mono">${fmtBytes(t.upRate)}/s</strong></div>
          <div class="metric-tile"><span class="muted small">累计下行</span><strong class="mono good">${fmtBytes(t.downTotal)}</strong></div>
          <div class="metric-tile"><span class="muted small">活跃连接</span><strong class="mono">${t.activeConns}</strong></div>
        </div>
        <div class="grid-2">
          <div class="card">
            <div class="row-between mb-12"><div class="card-title">局域网设备活跃排行</div><button class="btn btn-sm btn-danger" onclick="closeAllConns()">断开全部连接</button></div>
            <div class="table-list">${(t.topClients || []).map(c => `<div class="table-row"><strong class="mono">${esc(c.name)}</strong><span class="muted small">${c.conns} 连接</span><span class="mono accent">${fmtBytes(c.bytes)}</span></div>`).join('') || '<div class="empty-card">暂无活跃设备</div>'}</div>
          </div>
          <div class="card">
            <div class="row-between mb-12"><div class="card-title">热点主机排行</div><button class="btn btn-sm" onclick="openTool('traffic_stats')">刷新</button></div>
            <div class="table-list">${(t.topHosts || []).map(h => `<div class="table-row"><strong class="mono grow" style="overflow:hidden;text-overflow:ellipsis">${esc(h.name)}</strong><span class="mono accent">${fmtBytes(h.bytes)}</span></div>`).join('') || '<div class="empty-card">暂无活跃主机</div>'}</div>
          </div>
        </div>
      </div>`;
  } catch (e) { body.innerHTML = `<div class="empty-card">读取失败：${esc(e.message)}</div>`; }
}

async function closeAllConns() {
  try {
    await api('/api/connections', { method: 'DELETE' });
    toast('已断开全部活跃连接');
    openTool('traffic_stats');
  } catch (e) { toast(e.message); }
}

/* ---- KWall Domestic Broadband Silent Guardrails & Smart Scheduling ---- */
const GUARDRAIL_ITEMS = [
  { key: 'httpdnsGuard', tag: '护栏 1', title: '国产 App 私有 HTTPDNS 防绕过', desc: '独立 nftables 表 (inet fishline_guard) 80/443 返回 TCP RST / ICMP Reject + 18 个私有域名 rcode://refused，绝不误伤公共 DoH' },
  { key: 'fakeipWhitelist', tag: '护栏 2', title: '工业级 FakeIP Filter 免污染白名单', desc: '前置系统联网探针、游戏主机 STUN/NAT、局域网/Tailscale、NTP、国内 7 大银行与 B 站 MCDN（55+ 项）' },
  { key: 'ntpDirectRescue', tag: '护栏 3', title: '无 RTC 硬路由冷启动裸 IP NTP 抢救', desc: 'UDP 123 与 15 个主流 NTP 域名强制直连；开机无网时优先用 203.107.6.88 / 119.29.29.29 裸 IP 3 秒极速校时' },
  { key: 'stripOverseasAaaa', tag: '护栏 4', title: '国内双栈宽带海外 AAAA 精细剥离', desc: '国内直连保留原生 A+AAAA 双栈跑满 IPv6；海外代理 DNS 自动附加 disable-ipv6=true 并修正群组指向，消除首屏卡顿' },
  { key: 'directDnsEcs', tag: '护栏 5', title: '直连加密 DNS 动态公网 /24 隐私 ECS', desc: '自动探测真实公网 IPv4（严格排除 RFC1918 与 100.64/10 CGNAT）截断为 /24 仅注入国内 DoH，命中省内就近 CDN' },
  { key: 'aiStickyPool', tag: '调度 6', title: 'AI 服务粘性防风控优选池 (_ai_sticky)', desc: 'AI 服务独立使用 chat.openai.com/cdn-cgi/trace 探针 + 30000ms 粘性容差防跳 IP，并自动剔除 HK/MO/CN/RU/BY/IR/KP' },
  { key: 'hysteria2Optimize', tag: '调度 7', title: 'Hysteria2 跳频与拥塞自动补全', desc: '自动为多端口 Hysteria2 节点补齐 hop-interval: 30s 端口跳跃间隔并配合内核 BBR 拥塞控制' },
  { key: 'bittorrentDirect', tag: '调度 8', title: 'BitTorrent / 公共 Tracker 直连防封', desc: '6881-6889 P2P 端口与 12 个公共 Tracker 域名后缀底层直连保护，防止 BT 流量误走机场触发封号' },
];

function openGuardrailsPanel() {
  switchTab('settings');
  setTimeout(() => $('guardrail-card')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 60);
}

async function loadGuardrails() {
  try {
    state.guardrails = await api('/api/guardrails');
    renderGuardrails();
  } catch (e) {
    toast('加载宽带护栏状态失败：' + e.message);
  }
}

function renderGuardrails() {
  const gs = state.guardrails;
  if (!gs || !$('gr-telemetry')) return;
  const chip = $('gr-active-chip');
  if (chip) {
    chip.className = gs.activeCount > 0 ? 'chip chip-good' : 'chip chip-muted';
    chip.textContent = `${gs.activeCount}/${gs.totalCount} 项护栏与调度生效中`;
  }

  $('gr-telemetry').innerHTML = `
    <div class="sys-item">
      <span class="muted">HTTPDNS 防火墙 (${esc(gs.nftTable || 'nft')})</span>
      <strong class="mono ${gs.nftActive ? 'good' : 'warn'}">${gs.nftActive ? `运行中 · ${gs.httpdnsPackets} 包 / ${fmtBytes(gs.httpdnsBytes)}` : '未启用或非 nftables 主机'}</strong>
    </div>
    <div class="sys-item">
      <span class="muted">直连隐私 ECS (/24)</span>
      <strong class="mono accent">${esc(gs.directEcs24 || '未检出公网 IPv4 (CGNAT)')}</strong>
    </div>
    <div class="sys-item">
      <span class="muted">系统时钟与 NTP 抢救</span>
      <strong class="mono ${gs.clockHealthy ? 'good' : 'signal'}">${gs.clockHealthy ? '✓ 正常' : '! 需校时'} · ${esc((gs.systemTime || '').slice(5))}</strong>
    </div>
    <div class="sys-item">
      <span class="muted">白名单 / AI 粘性容差</span>
      <strong class="mono">${gs.fakeipWhitelistCount} 项 FakeIP · ${gs.aiStickyToleranceMs}ms</strong>
    </div>`;

  const cfg = gs.config || {};
  $('gr-toggles').innerHTML = GUARDRAIL_ITEMS.map(it => {
    const on = !!cfg[it.key];
    return `
      <div class="guard-item ${on ? 'on' : ''}">
        <div class="grow" style="min-width:0">
          <div class="row-gap-sm wrap-row">
            <span class="chip ${it.tag.startsWith('护栏') ? 'chip-good' : 'chip-accent'}">${it.tag}</span>
            <strong style="font-size:13.5px">${it.title}</strong>
          </div>
          <div class="muted small mt-4">${it.desc}</div>
        </div>
        <label class="switch">
          <input type="checkbox" ${on ? 'checked' : ''} ${state.guardBusy ? 'disabled' : ''} onchange="toggleGuardrail('${it.key}', this.checked)" />
          <span class="slider"></span>
        </label>
      </div>`;
  }).join('');
}

async function toggleGuardrail(key, val) {
  if (!state.guardrails) return;
  state.guardBusy = true;
  const next = { ...(state.guardrails.config || {}), [key]: val };
  renderGuardrails();
  toast('正在同步护栏与热应用 Mihomo…');
  try {
    const r = await api('/api/guardrails', { method: 'POST', body: next });
    state.guardrails = r.status;
    if (r.routes) state.routesData = r.routes;
    toast(val ? '护栏已开启并实时生效' : '护栏已关闭并热同步');
    loadOverview();
  } catch (e) {
    toast('更新护栏失败：' + e.message);
  } finally {
    state.guardBusy = false;
    renderGuardrails();
  }
}

async function refreshGuardrailECS() {
  const b = $('btn-gr-ecs');
  if (b) { b.disabled = true; b.textContent = '探测中…'; }
  try {
    const r = await api('/api/guardrails/refresh-ecs', { method: 'POST' });
    state.guardrails = r.status;
    renderGuardrails();
    loadOverview();
    toast(r.ecs24 ? `已更新直连隐私 ECS：${r.ecs24} (${r.source})` : '未检出公网 IPv4（当前宽带可能处于 CGNAT）');
  } catch (e) { toast('ECS 探测失败：' + e.message); }
  finally { if (b) { b.disabled = false; b.textContent = '重新探测公网 /24 ECS'; } }
}

async function triggerGuardrailNTP() {
  const b = $('btn-gr-ntp');
  if (b) { b.disabled = true; b.textContent = '裸 IP 校时中…'; }
  try {
    const r = await api('/api/guardrails/ntp-sync', { method: 'POST' });
    state.guardrails = r.status;
    renderGuardrails();
    toast('裸 IP NTP 校时完成：' + (r.status?.systemTime || ''));
  } catch (e) { toast('校时失败：' + e.message); }
  finally { if (b) { b.disabled = false; b.textContent = '裸 IP 极速校时'; } }
}

/* ---- Settings ---- */
async function loadSettingsForm() {
  try {
    const cfg = await api('/api/config');
    $('cfg-mode').value = cfg.mode || 'coexist';
    $('cfg-api').value = cfg.mihomoApi || '';
    $('cfg-secret').value = '';
    $('cfg-port').value = cfg.proxyPort || 7893;
    $('cfg-testurl').value = cfg.testUrl || 'https://www.gstatic.com/generate_204';
  } catch {}
}

async function saveRouterConfig() {
  try {
    await api('/api/config', {
      method: 'POST',
      body: {
        mode: $('cfg-mode').value,
        mihomoApi: $('cfg-api').value.trim(),
        mihomoSecret: $('cfg-secret').value.trim(),
        proxyPort: Number($('cfg-port').value) || 7893,
        testUrl: $('cfg-testurl').value.trim(),
        defaultSkin: state.skin,
      },
    });
    toast('配置已保存并同步至 OpenWrt UCI');
    loadOverview();
  } catch (e) { toast('保存失败：' + e.message); }
}

/* ---- Boot ---- */
(function init() {
  if (new URLSearchParams(location.search).get('embed') === '1') {
    document.body.classList.add('embed-mode');
  }
  applySkin(state.skin, false);
  renderQuickTools();
  renderBento();
  loadOverview();
  refreshHomeIP(true);
  setInterval(() => {
    if (state.tab === 'home' && !document.hidden) loadOverview();
  }, 3000);
})();

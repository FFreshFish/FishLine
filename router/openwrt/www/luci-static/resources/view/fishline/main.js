'use strict';
'require view';
'require rpc';
'require uci';
'require ui';

var callServiceList = rpc.declare({
	object: 'service',
	method: 'list',
	params: ['name'],
	expect: { '': {} }
});

var callRcInit = rpc.declare({
	object: 'rc',
	method: 'init',
	params: ['name', 'action'],
	expect: { '': {} }
});

function parsePort(listen) {
	if (!listen) return '9098';
	var idx = listen.lastIndexOf(':');
	return idx >= 0 ? listen.slice(idx + 1) : '9098';
}

return view.extend({
	load: function() {
		return Promise.all([
			L.resolveDefault(callServiceList('fishline'), {}),
			uci.load('fishline').catch(function() { return null; })
		]);
	},

	render: function(data) {
		var svc = data[0] || {};
		var instances = (svc.fishline && svc.fishline.instances) || {};
		var running = false;
		Object.keys(instances).forEach(function(k) {
			if (instances[k] && instances[k].running) running = true;
		});

		var listen = uci.get('fishline', 'main', 'listen') || '0.0.0.0:9098';
		var mode = uci.get('fishline', 'main', 'mode') || 'coexist';
		var port = parsePort(listen);
		var panelUrl = window.location.protocol + '//' + window.location.hostname + ':' + port + '/';
		var embedUrl = panelUrl + '?embed=1';

		var iframe = E('iframe', {
			id: 'fishline-embed-frame',
			src: embedUrl,
			style: 'width:100%;height:calc(100vh - 190px);min-height:640px;border:1px solid rgba(128,128,128,0.22);border-radius:14px;background:#edf5fa;display:block;'
		});

		var statusBadge = E('span', {
			style: 'display:inline-flex;align-items:center;gap:6px;padding:3px 10px;border-radius:999px;font-size:12px;font-weight:600;' +
				(running ? 'background:rgba(46,158,91,0.16);color:#1f8a4c;' : 'background:rgba(220,56,56,0.15);color:#c93845;')
		}, [ running ? '● 运行中 (:' + port + ')' : '● 未运行' ]);

		var modeBadge = E('span', {
			style: 'display:inline-flex;align-items:center;padding:3px 10px;border-radius:999px;font-size:12px;font-weight:600;background:rgba(14,134,212,0.14);color:#0e86d4;'
		}, [ mode === 'standalone' ? 'FishLine 独立托管' : '附着 OpenClash 共存（安全无断网）' ]);

		var restartBtn = E('button', {
			'class': 'cbi-button cbi-button-apply',
			click: function() {
				ui.showModal(_('重启 FishLine'), [
					E('p', { 'class': 'spinning' }, _('正在重启 fishline-routerd 守护服务…'))
				]);
				callRcInit('fishline', 'restart').then(function() {
					setTimeout(function() {
						ui.hideModal();
						iframe.src = embedUrl + '&t=' + Date.now();
					}, 1200);
				}).catch(function(err) {
					ui.hideModal();
					ui.addNotification(null, E('p', _('重启失败: ') + err.message), 'error');
				});
			}
		}, _('重启服务'));

		var openBtn = E('a', {
			'class': 'cbi-button cbi-button-action',
			href: panelUrl,
			target: '_blank',
			rel: 'noreferrer',
			style: 'text-decoration:none;'
		}, _('新标签页全屏打开 ↗'));

		var reloadBtn = E('button', {
			'class': 'cbi-button',
			click: function() { iframe.src = embedUrl + '&t=' + Date.now(); }
		}, _('刷新面板'));

		return E('div', { 'class': 'cbi-map' }, [
			E('div', {
				style: 'display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:10px;margin-bottom:12px;padding:12px 16px;border-radius:12px;background:rgba(128,128,128,0.06);border:1px solid rgba(128,128,128,0.16);'
			}, [
				E('div', { style: 'display:flex;align-items:center;gap:10px;flex-wrap:wrap;' }, [
					E('strong', { style: 'font-size:17px;' }, 'FishLine 旁路由控制台'),
					statusBadge,
					modeBadge
				]),
				E('div', { style: 'display:flex;align-items:center;gap:8px;flex-wrap:wrap;' }, [
					reloadBtn,
					restartBtn,
					openBtn
				])
			]),
			running
				? iframe
				: E('div', { 'class': 'alert-message warning' }, [
					E('p', {}, _('FishLine 守护进程当前未运行，请点击上方「重启服务」或通过 SSH 执行 /etc/init.d/fishline start。'))
				])
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});

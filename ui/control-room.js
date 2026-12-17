'use strict';
'require view';
'require rpc';
'require poll';

function method(name, params) {
	return rpc.declare({ object: 'controlroom', method: name, params: params || [], reject: true });
}

const statusCall = method('status');
const sampleCall = method('refresh');
const selectCall = method('select', ['group', 'member']);
const policyCall = method('policy', ['client', 'group']);

// All controller and DHCP values enter the document as plain text.
function el(tag, cls, ...children) {
	const node = document.createElement(tag);
	if (cls) node.className = cls;
	node.append(...children);
	return node;
}

function svg(tag, attrs) {
	const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
	for (const key in attrs) node.setAttribute(key, attrs[key]);
	return node;
}

function icon(path) {
	const node = svg('svg', { viewBox: '0 0 24 24', width: 18, height: 18,
		fill: 'none', stroke: 'currentColor', 'stroke-width': 1.8,
		'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' });
	node.append(svg('path', { d: path }));
	return node;
}

function button(label, fn, cls) {
	const node = el('button', cls, label);
	node.type = 'button';
	node.onclick = fn;
	return node;
}

function picker(label, options, value, fn) {
	const node = el('select', '');
	node.setAttribute('aria-label', label);
	for (const [id, name] of options) {
		const item = el('option', '', name);
		item.value = id;
		node.append(item);
	}
	node.value = value;
	node.onchange = () => fn(node.value);
	return node;
}

const css = `
.cr {
 --ink:#142e2b; --muted:#546863; --jade:#006e58; --amber:#965100; --line:#dce4df;
 font:14px/1.5 system-ui,sans-serif; color:var(--ink); background:#f4f5f0;
 border:1px solid var(--line); border-radius:16px; overflow:hidden; min-width:0;
 font-variant-numeric:tabular-nums; overflow-wrap:anywhere; color-scheme:light;
 container-type:inline-size;
}
.cr * { box-sizing:border-box; min-width:0 }
.cr div,.cr span { float:none; margin:0; padding:0; background:none; border:none; width:auto; height:auto; text-align:left; white-space:normal }
.cr .mast { padding:24px; background:#103632; color:#fff; gap:20px }
.cr .brand { display:flex; align-items:center; gap:14px }
.cr .mark { display:grid; place-items:center; border:1px solid #47726b; border-radius:14px;
 background:#204843; padding:10px; color:#87ebc0; flex-shrink:0 }
.cr .mark svg { width:27px; height:27px }
.cr .name { font-size:26px; font-weight:650; letter-spacing:-1px; line-height:1.28 }
.cr .meta { font-size:13px; color:#c2d9d3; margin-top:4px }
.cr .bar,.cr .actions,.cr .nav { display:flex; align-items:center; flex-wrap:wrap; gap:10px }
.cr .bar { justify-content:space-between }
.cr .nav { background:white; padding:0 24px; gap:24px; border-bottom:1px solid var(--line) }
.cr button,.cr input,.cr select {
 appearance:auto; cursor:pointer; font:inherit; font-size:13px; line-height:1.4;
 border:1px solid #c8d4cd; border-radius:8px; padding:9px 12px; color:var(--ink); background:white;
 box-shadow:none; text-shadow:none; margin:0; height:auto; width:auto; min-width:0; max-width:100%;
}
.cr select { max-width:min(100%,240px); text-overflow:ellipsis }
.cr input { cursor:text; width:15em }
.cr button { font-weight:600; display:inline-flex; align-items:center; justify-content:center; gap:7px }
.cr button:hover { border-color:var(--jade); color:var(--jade); background:#f0faf5 }
.cr :focus-visible { outline:3px solid #379cbb; outline-offset:2px }
.cr button:disabled { opacity:.5; cursor:default }
.cr .primary { color:white; background:var(--jade); border-color:var(--jade) }
.cr .sample { color:#103632; background:#a1edc7; border-color:#a1edc7 }
.cr .nav button { padding:15px 0 12px; border:0; background:none; border-bottom:3px solid transparent;
 border-radius:0; color:var(--muted); font-size:14px }
.cr .nav button[aria-pressed=true] { border-color:var(--jade); color:var(--jade) }
.cr .body { padding:22px; display:grid; gap:20px; grid-template-columns:minmax(0,1fr) }
.cr .panel { border:1px solid var(--line); background:white; border-radius:13px; padding:18px }
.cr .title { font-size:17px; font-weight:650; letter-spacing:-.4px }
.cr .hint,.cr .axis { color:var(--muted); font-size:12px }
.cr .strip { display:grid; grid-template-columns:repeat(auto-fit,minmax(140px,1fr)); gap:10px }
.cr .check { padding:14px; display:block; text-align:left; font-weight:400; height:100% }
.cr .check[aria-pressed=true] { border-color:var(--jade); box-shadow:inset 0 0 0 1px var(--jade) }
.cr .check strong { color:var(--ink); font-size:13px }
.cr .badge { display:inline-flex; align-items:center; gap:6px; color:var(--muted); font-size:12px; font-weight:600 }
.cr .badge:before { content:''; display:block; width:7px; height:7px; border-radius:50%; background:currentColor }
.cr .ok { color:var(--jade) }
.cr .failed { color:var(--amber) }
.cr .metric { font-size:26px; line-height:1.3; font-weight:600; letter-spacing:-.9px; margin:6px 0 }
.cr small { font-size:13px; font-weight:500; letter-spacing:0 }
.cr .note { border-radius:9px; background:#e4f3e9; padding:11px 15px; color:#165743; font-size:13px }
.cr .warn { color:#804006; background:#fff0d6 }
.cr .notice:empty { display:none }
.cr .notice:not(:empty) { padding:12px 22px 0 }
.cr .charts { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,290px),1fr)); gap:18px 26px; margin:14px 0 }
.cr .chart { border-top:1px solid var(--line); padding-top:14px }
.cr .plot { position:relative; cursor:crosshair; margin:14px 8px 0 42px; height:128px; touch-action:pan-y }
.cr .plot svg { width:100%; height:100%; overflow:visible; display:block }
.cr .tick { color:var(--muted); position:absolute; right:calc(100% + 10px); transform:translateY(-50%); font-size:11px; white-space:nowrap }
.cr .axis { margin:8px 2px 0 42px; font-size:11px }
.cr .row { display:grid; grid-template-columns:1.3fr 1.4fr 1fr 1.25fr; align-items:center; gap:12px;
 border-top:1px solid var(--line); padding:14px 0 }
.cr .event { grid-template-columns:130px 100px 1fr }
.cr .row:last-child { padding-bottom:0 }
.cr .intro { margin-bottom:16px }
.cr .docs { line-height:1.65; display:grid; gap:12px }
.cr .docs b { color:var(--jade) }
.cr .docs code { background:#f1f3ed; color:var(--ink); padding:2px 5px; font-size:13px; white-space:normal }
@container (max-width:740px) {
 .cr .charts { grid-template-columns:minmax(0,1fr); gap:18px }
 .cr .row { grid-template-columns:1fr 1fr }
 .cr .event > :last-child { grid-column:1/-1 }
 .cr .body,.cr .mast,.cr .panel { padding:14px }
 .cr .nav { padding:0 14px; gap:18px }
 .cr .strip { grid-template-columns:repeat(2,minmax(0,1fr)) }
 .cr .check { padding:10px }
 .cr .metric { font-size:22px }
}
`;

const time = (at, day) => at ? new Date(at * 1000).toLocaleString(undefined,
	{ day: day ? 'numeric' : undefined, month: day ? 'short' : undefined,
		hour: '2-digit', minute: '2-digit', hour12: false }) : '—';
const hint = text => el('div', 'hint', text);
const title = text => el('div', 'title', text);
const badge = (text, state) => el('span', 'badge ' + state, text);
const note = (text, warn) => el('div', warn ? 'note warn' : 'note', text);
const field = (label, value) => el('div', '', hint(label), value);
const actions = (...nodes) => el('div', 'actions', ...nodes);
const metric = (n, unit) => el('div', 'metric', n == null ? '—' :
	String(+n.toFixed(2)), el('small', '', ' ' + unit));
const list = values => [...new Set(values)].map(v => [v, v]);
const delay = g => g.delay > 0 ? g.delay : null;
const valid = n => Number.isFinite(n) && n >= 0;

// Missing samples and changes of exit must not imply a continuous series.
function series(points, interval) {
	const max = Math.max(1, ...points.map(p => valid(p.value) ? p.value : 0));
	const step = Math.pow(10, Math.floor(Math.log10(max))) / 2;
	const top = Math.ceil(max / step) * step;
	const first = points[0].at, span = points[points.length - 1].at - first;
	let line = '', fill = '', previous, start;
	const close = () => {
		if (previous) fill += 'L' + previous.x + ' 100L' + start + ' 100Z';
		previous = null;
	};
	const dots = points.map(p => {
		const x = span ? 100 * (p.at - first) / span : 50;
		if (!valid(p.value) || (previous && (previous.key !== p.key ||
			p.at - previous.at > interval * 2))) close();
		if (!valid(p.value)) return { ...p, x };
		const y = 100 - 100 * p.value / top;
		if (!previous) start = x;
		const path = (previous ? 'L' : 'M') + x + ' ' + y;
		line += path;
		fill += path;
		previous = { ...p, x, y };
		return previous;
	});
	close();
	return { top, line, fill, dots };
}

function chart(name, points, unit, interval, color) {
	const card = el('div', 'chart', el('strong', '', name));
	if (!points.some(p => valid(p.value))) {
		card.append(metric(null, unit), hint('No measurements in this window.'));
		return card;
	}
	const { top, line, fill, dots } = series(points, interval);
	const end = dots.length - 1;
	const readings = dots.filter(p => valid(p.value));
	const latest = dots.indexOf(readings[readings.length - 1]);
	const details = el('div', 'bar');
	const plot = el('div', 'plot');
	plot.tabIndex = 0;
	plot.setAttribute('aria-label', name + '. Use left and right arrows to inspect samples.');
	const graph = svg('svg', { viewBox: '0 0 100 100', preserveAspectRatio: 'none' });
	const stroke = { 'vector-effect': 'non-scaling-stroke' };
	for (let i = 0; i <= 4; i++) {
		const y = 25 * i;
		graph.append(svg('path', { d:'M0 ' + y + 'H100', stroke:'#dce4df', ...stroke }));
		if (i % 2 === 0) {
			const tick = el('div', 'tick', String(top * (1 - i / 4)));
			tick.style.top = y + '%';
			plot.append(tick);
		}
	}
	const cursor = svg('path', { stroke:color, 'stroke-dasharray':'3 3', ...stroke });
	graph.append(svg('path', { d:fill, fill:color, opacity:.09 }),
		svg('path', { d:line, fill:'none', stroke:color, 'stroke-width':2, 'stroke-linejoin':'round', ...stroke }),
		cursor);
	// Round caps also show isolated samples without distorting under SVG scaling.
	const dotsPath = dots.filter(p => valid(p.value)).map(p => 'M' + p.x + ' ' + p.y + 'h0').join('');
	const dot = { stroke:color, 'stroke-linecap':'round', ...stroke };
	const marker = svg('path', { ...dot, 'stroke-width':8 });
	graph.append(svg('path', { ...dot, d:dotsPath, 'stroke-width':3 }), marker);
	plot.append(graph);
	let index;
	function inspect(i) {
		if (index === i) return;
		index = i;
		const p = dots[i];
		details.replaceChildren(metric(valid(p.value) ? p.value : null, unit), hint(time(p.at, true)));
		cursor.setAttribute('d', 'M' + p.x + ' 0V100');
		marker.setAttribute('d', valid(p.value) ? 'M' + p.x + ' ' + p.y + 'h0' : '');
	}
	plot.onpointermove = event => {
		const rect = plot.getBoundingClientRect();
		const x = 100 * (event.clientX - rect.left) / rect.width;
		inspect(dots.reduce((a, p, i) => Math.abs(p.x - x) < Math.abs(dots[a].x - x) ? i : a, 0));
	};
	plot.onpointerleave = () => inspect(latest);
	plot.onkeydown = event => {
		if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
			event.preventDefault();
			inspect(Math.max(0, Math.min(end, index + (event.key === 'ArrowRight' ? 1 : -1))));
		}
	};
	inspect(latest);
	const day = dots[end].at - dots[0].at >= 86400;
	const sorted = readings.map(p => p.value).sort((a,b) => a - b);
	const stat = unit === 'ms' ? 'P95 · ' + sorted[Math.ceil(sorted.length * .95) - 1] :
		'Peak · ' + Number(sorted[sorted.length - 1].toFixed(2));
	card.append(details, plot, el('div', 'bar axis', el('span', '', time(dots[0].at, day)), el('span', '', time(dots[end].at, day))),
		el('div', 'bar', hint(readings.length + ' of ' + dots.length + ' readings'), hint(stat + ' ' + unit)));
	return card;
}

function checkCard(c, selected, click) {
	const labels = { ok:'Passed', failed:'Failed', disabled:'Off', unknown:'Unknown' };
	const state = Object.prototype.hasOwnProperty.call(labels, c.status) ? c.status : 'unknown';
	const card = button(el('div', 'bar', el('strong', '', c.name), badge(labels[state], state)),
		click, 'panel check');
	card.setAttribute('aria-pressed', String(selected));
	card.title = 'Show ' + c.name + ' history';
	card.append(metric(state === 'ok' && valid(c.ms) ? c.ms : null, 'ms'),
		hint(c.ttfb > 0 ? 'First byte ' + c.ttfb + ' ms' : c.detail || 'Elapsed time'));
	return card;
}

function explore(data, filters, draw) {
	const history = [...(data.history || [])].sort((a,b) => a.at - b.at);
	const groups = data.groups || [];
	const isps = list([data.isp || '', ...history.map(p => p.isp || '')]);
	const source = picker('ISP', isps.map(([id]) => [id, id || 'Unlabelled ISP']),
		filters.isp, value => { filters.isp = value; filters.group = filters.exit = ''; draw(); });
	const samples = history.filter(p => (p.isp || '') === filters.isp);
	const names = list([...groups.map(g => g.name),
		...samples.flatMap(p => (p.groups || []).map(g => g.name))]);
	if (!names.some(([id]) => id === filters.group)) {
		filters.group = names.length ? names[0][0] : '';
		filters.exit = '';
	}
	const group = picker('Proxy group', names, filters.group, value => {
		filters.group = value; filters.exit = ''; filters.check = ''; draw();
	});
	const rows = samples.map(p => ({ at:p.at, g:(p.groups || []).find(g => g.name === filters.group),
		c:(p.checks || []).find(c => c.name === filters.check) }));
	const servers = list(rows.map(r => r.g && r.g.server).filter(Boolean));
	if (!servers.some(([id]) => id === filters.exit)) filters.exit = '';
	const exit = picker('Exit server', [['','All exits'], ...servers], filters.exit,
		value => { filters.exit = value; draw(); });
	const range = picker('Time window', [['1','1 hour'],['6','6 hours'],['24','24 hours'],['0','All samples']],
		filters.hours, value => { filters.hours = value; draw(); });
	const controls = actions(source);
	if (names.length) controls.append(group, exit);
	controls.append(range);
	const panel = el('div', 'panel', el('div', 'bar intro', title('Performance'), controls));
	const current = groups.find(g => g.name === filters.group);
	if (current && (data.isp || '') === filters.isp) {
		panel.append(el('div', 'bar', actions(badge('Current exit', current.delay === 0 ? 'failed' : ''), el('strong','',current.server || current.current || '—')),
			hint(current.active + ' open · ' + current.previous + ' on other exits')));
	}
	const from = filters.hours === '0' ? 0 : data.at - Number(filters.hours) * 3600;
	const recent = rows.filter(r => r.at >= from);
	const samplesFor = fn => recent.map(({g,at}) => ({
		at, key:g && g.server, value:g && (!filters.exit || g.server === filters.exit) ? fn(g) : null
	}));
	const latency = filters.check ? recent.map(({at,c}) => ({ at, value:c && c.status === 'ok' ? c.ms : null })) :
		samplesFor(delay);
	const hasTtfb = filters.check && recent.some(r => r.c && r.c.ttfb > 0);
	const graphs = el('div', 'charts', chart(filters.check ? filters.check + (hasTtfb ? ' · elapsed' : ' · router check') : 'Exit latency',
		latency, 'ms', data.interval, '#007b64'));
	if (hasTtfb) {
		const ttfb = recent.map(({at,c}) => ({ at, value:c && c.status === 'ok' && c.ttfb > 0 ? c.ttfb : null }));
		graphs.append(chart('Time to first byte', ttfb, 'ms', data.interval, '#387494'));
	}
	graphs.append(chart('Observed download', samplesFor(g => g.mbps), 'Mbit/s', data.interval, '#b66b16'));
	panel.append(graphs,
		hint('Download measures traffic through the selected group’s current exit. Gaps indicate missing or filtered readings.'));
	if (filters.check) {
		const c = (data.checks || []).find(c => c.name === filters.check);
		panel.append(el('div', 'bar', hint((c && c.detail || '') + (c && c.bytes ? ' · ' + c.bytes + ' bytes' : '') +
			' · Router checks are independent of exit filters.'),
			button('Show exit latency', () => { filters.check = ''; draw(); })));
	}
	return panel;
}

function overview(body, data, filters, draw) {
	const checks = data.checks || [];
	if (!data.enabled) body.append(note('External checks are off. Open Setup for probe settings.'));
	if (checks.length) {
		const strip = el('div', 'strip');
		for (const c of checks) strip.append(checkCard(c, filters.check === c.name, () => {
			filters.check = filters.check === c.name ? '' : c.name;
			draw();
		}));
		body.append(strip);
		const issues = checks.filter(c => c.status === 'failed');
		if (issues.length) body.append(note(issues.map(c => c.name + ' · ' + (c.detail || 'Check failed')).join(' / '), true));
	}
	body.append(explore(data, filters, draw));
	const events = data.events || [];
	const feed = el('div', 'panel', el('div', 'bar intro', title('Incidents & changes'), hint(events.length + ' recorded')));
	if (!events.length) feed.append(hint('No events recorded.'));
	for (const e of [...events].sort((a,b) => b.at - a.at).slice(0, filters.limit)) {
		feed.append(el('div', 'row event', hint(time(e.at, true)), el('strong', '', e.kind), e.text));
	}
	if (events.length > filters.limit) feed.append(button('Show more', () => { filters.limit += 10; draw(); }));
	body.append(feed);
}

function routing(body, data, run, inspect, edit) {
	const groups = data.groups || [];
	const panel = el('div', 'panel', el('div', 'bar intro', title('Proxy groups'),
		hint(data.canSelect ? 'Changes affect new connections' : 'Read only · see Setup')));
	if (!groups.length) panel.append(hint('No proxy groups available.'));
	for (const g of groups) {
		const fresh = g.checked > 0 && data.at - g.checked <= 600 && g.checked <= data.at + 30;
		const row = el('div', 'row', el('div', '', el('strong', '', g.name), hint(g.type)),
			el('div', '', g.current || '—', hint('Exit · ' + (g.server || '—'))),
			el('div', '', !fresh ? 'Unknown' : g.delay === 0 ? badge('Failed', 'failed') : delay(g) ? g.delay + ' ms' : 'Unknown',
				hint('Checked ' + time(g.checked, true)), hint(g.active + ' open · ' + g.previous + ' on other exits')));
		const tools = actions(button('History', () => inspect(g.name)));
		if (data.canSelect && g.name !== 'GLOBAL' && g.type === 'Selector' && g.members && g.members.length) {
			const choices = picker('Member for ' + g.name, list(g.members), g.current, value => {
				change.disabled = !value || value === g.current;
				edit();
			});
			const change = button('Switch', () => {
				const member = choices.value;
				if (window.confirm('Switch “' + g.name + '” from “' + g.current + '” to “' + member +
					'” for new connections?')) run(() => selectCall(g.name, member));
			}, 'primary');
			change.disabled = true;
			tools.append(choices, change);
		}
		row.append(tools);
		panel.append(row);
	}
	const devices = new Map((data.devices || []).map(d => [d.ip, d]));
	const rules = new Map((data.policies || []).map(p => [p.client, p.group]));
	const clients = el('div', 'panel', el('div', 'bar intro', title('Device rules'),
		hint(data.canRules ? 'Manual integration' : 'Read only · see Setup')));
	clients.append(note('Edits update /etc/controlroom/rules.yaml only. Review and merge the rules into Mihomo manually. Existing live rules stay in place.'));
	const address = el('input', '');
	address.placeholder = 'Private client IP';
	address.setAttribute('aria-label', address.placeholder);
	const eligible = groups.filter(g => g.name !== 'GLOBAL' && /^[a-zA-Z0-9 ._\u0080-\uFFFF-]+$/.test(g.name)
		&& new TextEncoder().encode(g.name).length <= 128);
	const target = picker('Rule target', [['','Choose a group'], ...list(eligible.map(g => g.name))], '', validate);
	const save = button('Save rule', () => {
		const client = address.value.trim(), group = target.value;
		if (client && group && window.confirm('Save a rule for ' + client + ' via “' + group +
			'” in rules.yaml? Manual integration is required.')) run(() => policyCall(client, group));
	}, 'primary');
	function validate() {
		const client = address.value.trim();
		save.disabled = !client || !target.value || rules.get(client) === target.value;
	}
	address.oninput = target.onchange = () => { validate(); edit(); };
	validate();
	if (data.canRules) clients.append(el('div', 'intro', actions(address, target, save)));
	const ips = new Set([...devices.keys(), ...rules.keys()]);
	if (!ips.size) clients.append(hint('No active clients or saved rules.'));
	for (const ip of ips) {
		const d = devices.get(ip), group = rules.get(ip);
		const tools = actions();
		if (data.canRules) {
			tools.append(button(group ? 'Edit' : 'Add rule', () => {
				address.value = ip; target.value = group || ''; validate(); edit(); target.focus();
			}));
			if (group) tools.append(button('Remove', () => {
				if (window.confirm('Remove the saved rule for ' + ip + ' via “' + group +
					'” from rules.yaml? Live rules stay in place.')) run(() => policyCall(ip, ''));
			}));
		}
		clients.append(el('div', 'row', el('div', '', el('strong', '', d && d.name || ip),
			hint(d ? (d.name ? ip + ' · ' : '') + d.active + ' open' : 'No activity')),
			field('Main route', d && d.group || '—'), field('Saved rule', group || '—'), tools));
	}
	body.append(panel, clients);
}

function setup(data) {
	const code = text => el('code', '', text);
	return el('div', 'panel docs', title('Monitor settings'),
		el('div', '', 'Edit ', code('/etc/config/controlroom'), ' on the router, then restart the controlroom service.'),
		el('div', '', el('b', '', 'Controller · '), 'Set ', code('port'), ' to the local Mihomo API port. Keep the optional API secret in ',
			code('/etc/controlroom/secret'), ' readable only by root.'),
		el('div', '', el('b', '', 'Checks · '), code('probes 1'), ' enables external checks. Set ', code('proxy_port'),
			' to the local HTTP proxy port for the explicit proxy check. Disney+ measures reachability only. Region and playback remain unverified.'),
		el('div', '', el('b', '', 'History · '), 'Set ', code('interval'), ' in seconds and ', code('isp'),
			' to a label for this connection. The current interval is ' + (data.interval || '—') + ' seconds.'),
		el('div', '', el('b', '', 'Routing · '), code('allow_select 1'), ' permits selector changes. ',
			code('allow_rules 1'), ' permits device rule edits. Both require LuCI write access. Rules use private IP addresses and simple group names.'),
		el('div', '', el('b', '', 'Automatic failover · '), data.autopilot || 'Off',
			'. To opt in, enable both ', code('allow_select 1'), ' and ', code('probes 1'),
			'. Set ', code('option autopilot'), ' to the exact name of one Selector containing only individual proxies. Leave it empty to disable automatic switching.'),
		hint('Control Room ' + (data.version || '')));
}

async function readStatus() {
	try {
		const data = await statusCall();
		if (data && typeof data === 'object' && (data.at || data.error || data.version)) return data;
	} catch (_) {
		return { error:'Cannot read Control Room status. Check the service and LuCI permissions.' };
	}
	return { error:'The monitor returned an incomplete sample. Waiting for the next update.' };
}

return view.extend({
	load: readStatus,
	render: function(initial) {
		const root = el('div', 'cr', el('style', '', css));
		const notice = el('div', 'notice');
		notice.setAttribute('role','status');
		const body = el('div', 'body'), nav = el('div', 'nav'), meta = el('div', 'meta');
		const tabs = ['Overview', 'Routing', 'Setup'];
		let data = initial, page = tabs[0], busy = false, editing = false, generation = 0;
		const filters = { isp:data.isp || '', hours:'1', limit:8, group:'', exit:'', check:'' };
		async function run(call) {
			if (busy) return;
			busy = true;
			generation++;
			sample.disabled = true;
			notice.replaceChildren(note('Sending request…'));
			try {
				const result = await call();
				if (!result || (!result.error && !result.message)) throw new Error();
				notice.replaceChildren(note(result.error || result.message, !!result.error));
				if (!result.error) {
					data = await readStatus();
					draw();
				}
			} catch (_) {
				notice.replaceChildren(note('Request could not be verified. Check status and LuCI permissions.', true));
			} finally {
				sample.disabled = busy = false;
				notice.scrollIntoView({ block:'nearest' });
			}
		}
		const sample = button('Sample now', () => run(sampleCall), 'sample');
		sample.prepend(icon('M20 5v6h-6M4 19v-6h6M20 11a8 8 0 0 0-15-3M4 13a8 8 0 0 0 15 3'));
		const mark = icon('M2 12h5l3-9 4 18 3-9h5');
		root.append(el('div', 'bar mast', el('div','brand', el('div','mark', mark),
			el('div', '', el('div','name','Control Room'), meta)), sample), nav, notice, body);
		for (const tab of tabs) nav.append(button(tab, () => { page = tab; draw(); }));
		function draw() {
			editing = false;
			meta.textContent = [data.core ? 'Mihomo ' + data.core : 'Controller unavailable',
				data.isp, data.at ? 'Sampled ' + time(data.at, true) : 'Awaiting sample'].filter(Boolean).join(' · ');
			for (const tab of nav.children) tab.setAttribute('aria-pressed', String(tab.textContent === page));
			body.replaceChildren();
			if (data.error) body.append(note(data.error, true));
			if (data.at && Date.now()/1000 - data.at > Math.max(120, data.interval * 3))
				body.append(note('Samples are overdue. Check the monitor service and router clock.', true));
			if (data.autopilot) body.append(note('Automatic failover configured for ' + data.autopilot + '.', true));
			if (page === 'Setup') body.append(setup(data));
			else if (page === 'Routing') routing(body, data, run, group => {
				Object.assign(filters, { group, isp:data.isp || '', exit:'', check:'' });
				page = 'Overview'; draw(); nav.scrollIntoView({ block:'nearest' });
			}, () => { editing = true; });
			else overview(body, data, filters, draw);
		}
		draw();
		poll.add(async function() {
			if (busy) return;
			const token = generation, next = await readStatus();
			if (token !== generation) return;
			// Preserve in-progress edits and keyboard focus while polling.
			if (editing || body.contains(document.activeElement)) return;
			if (data.at && data.at === next.at && data.error === next.error && page !== 'Routing') return;
			if (next.at && (!data.at || filters.isp === (data.isp || ''))) filters.isp = next.isp || '';
			data = next;
			draw();
		}, 10);
		return root;
	},
	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});

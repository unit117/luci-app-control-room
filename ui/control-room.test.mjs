import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./control-room.js', import.meta.url), 'utf8');

// Model only the DOM operations used by this view. Raw HTML is never permitted.
class Element {
	constructor(tag) {
		this.tag = tag;
		this.value = "";
		this.attrs = {};
		this.children = [];
		this.style = {};
	}
	set innerHTML(_) { throw Error('Unexpected raw HTML'); }
	get textContent() { return this.children.map(n => n.textContent ?? n).join(''); }
	set textContent(text) { this.replaceChildren(text); }
	setAttribute(key, value) { this.attrs[key] = value; }
	append(...nodes) { this.children.push(...nodes); }
	prepend(...nodes) { this.children.unshift(...nodes); }
	replaceChildren(...nodes) { this.children = nodes; }
	focus() {}
	scrollIntoView() {}
	contains(node) { return this.find(n => n === node) != null; }
	find(fn) {
		if (fn(this)) return this;
		for (const c of this.children) {
			const match = c instanceof Element && c.find(fn);
			if (match) return match;
		}
	}
}

function fixture() {
	const at = Math.floor(Date.now()/1000);
	const groups = [{ name:'Media', current:'A', server:'A', type:'Selector', delay:12, mbps:0,
		active:1, previous:0, checked:at, members:['A','B'] }];
	const checks = [{ name:'DNS', status:'ok', ms:3 }];
	return {
		at, interval:60, isp:'Uplink', enabled:true, groups, checks, core:'1.0',
		devices:[{ ip:'10.0.0.2', name:'<svg onload=alert(1)>', group:'Media', active:1 }],
		history:[{ at, groups, checks, isp:'Uplink' }]
	};
}

async function setup(data) {
	const calls = [], view = { extend: v => v };
	const rpc = { declare: spec => async (...args) => {
		assert.equal(spec.object, 'controlroom');
		calls.push([spec.method, ...args]);
		return spec.method === 'status' ? data : { message:'Done' };
	} };
	const poll = { add(fn) { this.tick = fn; } };
	const window = { confirm: () => false };
	const doc = { createElement: tag => new Element(tag), createElementNS: (_,tag) => new Element(tag) };
	const app = new Function('view','rpc','poll','document','window',source)(view,rpc,poll,doc,window);
	const root = app.render(await app.load());
	const button = label => root.find(n => n.tag === 'button' && n.textContent.startsWith(label));
	const input = label => root.find(n => n.attrs['aria-label'] === label);
	return { calls, root, button, input, window, poll };
}

test('chart gaps preserve zero traffic and break at a missing sample, a new exit or a time gap', () => {
	const { series } = new Function('view','rpc', source.replace('return view.extend({','return {series}; return view.extend({'))(
		{}, { declare: () => null });
	const { line, dots } = series([0,2,-1,4,6,9].map((value,i) =>
		({ value, at:i === 5 ? 500 : 60 * i, key:i < 4 ? 'A':'B' })), 60);
	assert.equal(dots[0].y, 100);
	assert.equal(dots[2].y, undefined);
	assert.equal(line.match(/M/g).length, 4);
	assert.equal(line.match(/L/g).length, 1);
});

test('read-only view renders probe history, escaped DHCP names and no write actions', async () => {
	const { root, button, calls } = await setup(fixture());
	assert.match(root.textContent, /0 Mbit\/s/);
	button('DNS').onclick();
	assert.match(root.textContent, /DNS · router check/);
	button('Routing').onclick();
	assert.match(root.textContent, /<svg onload=alert\(1\)>/);
	assert.equal(button('Switch'), undefined);
	assert.equal(button('Save rule'), undefined);
	assert.deepEqual(calls, [['status']]);
});

test('a selector change requires confirmation and only sends group and member', async () => {
	const { button, calls, window, input, poll } = await setup({ ...fixture(), canSelect:true });
	button('Routing').onclick();
	const choice = input('Member for Media');
	choice.value = 'B';
	choice.onchange();
	await poll.tick();
	assert.equal(choice, input('Member for Media'));
	assert.equal(button('Switch').disabled, false);
	button('Switch').onclick();
	assert.deepEqual(calls, [['status'],['status']]);
	window.confirm = () => true;
	button('Switch').onclick();
	assert.deepEqual(calls.at(-1), ['select','Media','B']);
});

test('saving and removing a rule both require explicit confirmation', async () => {
	for (const remove of [false,true]) {
		const client = '10.0.0.2';
		const { button, calls, window, input } = await setup({ ...fixture(), canRules:true,
			policies:remove ? [{ client, group:'Media' }] : [] });
		button('Routing').onclick();
		if (!remove) {
			button('Add rule').onclick();
			const target = input('Rule target');
			target.value = 'Media';
			target.onchange();
			assert.equal(button('Save rule').disabled, false);
		}
		const action = button(remove ? 'Remove' : 'Save rule');
		action.onclick();
		assert.deepEqual(calls, [['status']]);
		window.confirm = () => true;
		action.onclick();
		assert.deepEqual(calls.at(-1), ['policy',client,remove ? '' : 'Media']);
	}
});

test('status failures leave setup and manual refresh available', async () => {
	const { button, calls, root } = await setup({ error:'Monitor offline' });
	assert.match(root.textContent, /Monitor offline/);
	button('Setup').onclick();
	assert.match(root.textContent, /\/etc\/config\/controlroom/);
	await button('Sample now').onclick();
	assert.deepEqual(calls, [['status'],['refresh'],['status']]);
});

test('web drilldown separates elapsed time and time to first byte', async () => {
	const data = fixture();
	data.checks.push({ name:'Routed web', status:'ok', ms:210, ttfb:101 });
	const { button, root } = await setup(data);
	button('Routed web').onclick();
	assert.match(root.textContent, /Routed web · elapsed210 ms/);
	assert.match(root.textContent, /Time to first byte101 ms/);
	button('Show exit latency').onclick();
	assert.doesNotMatch(root.textContent, /Time to first byte/);
});

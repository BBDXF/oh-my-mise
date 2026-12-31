// 屏幕 4：状态与网络。缓存表（单项/全部刷新）、镜像与 hosts 开关、探测、可用镜像列表。

import { el, badge, table, fmtBytes, fmtTime, bus } from '../util.js';
import { api } from '../api.js';
import { jobConsole } from '../console.js';

const body = document.getElementById('status-body');
const refreshBtn = document.getElementById('status-refresh');

const con = jobConsole();

const CACHE_STATE = { fresh: ['新鲜', 'good'], stale: ['已过期', 'warn'], missing: ['缺失', ''] };

let data = null;
let errorText = '';
let busy = false; // 有刷新/网络请求在提交时禁用按钮

async function load() {
  refreshBtn.disabled = true;
  try {
    data = await api('/status');
    errorText = '';
    render();
  } catch (e) {
    errorText = e.message;
    if (!data) body.replaceChildren(el('p', { class: 'state state-error', text: '加载失败：' + e.message }));
    else render();
  } finally {
    refreshBtn.disabled = false;
  }
}

function render() {
  const s = data;
  body.replaceChildren();
  if (errorText) body.append(el('p', { class: 'state state-error', text: errorText }));
  body.append(cachePanel(s), netPanel(s), scoopPanel(s), con.el);
}

/* ---------- 缓存 ---------- */

function cachePanel(s) {
  const head = el('div', { class: 'panel-head' }, [
    el('h3', {}, ['缓存', el('span', { class: 'head-note', text: 'TTL ' + (s.ttl || '0') })]),
    el('span', { class: 'spacer' }),
    el('button', { type: 'button', class: 'btn btn-small', text: '刷新全部', disabled: busy,
      onclick: () => update([]) }),
  ]);
  const tbl = table([
    { label: '项目', cell: c => el('span', { class: 'mono', text: c.item }) },
    { label: '启用', cell: c => c.enabled ? badge('是', '') : badge('否', '') },
    { label: '状态', cell: c => {
        const st = CACHE_STATE[c.state] || [c.state, ''];
        return badge(st[0], st[1]);
      } },
    { label: '更新时间', cell: c => c.updated ? fmtTime(c.updated) : '—' },
    { label: '大小', cell: c => fmtBytes(c.size) },
    { label: '', cls: 'td-actions', cell: c => el('button', { type: 'button', class: 'btn btn-small',
        text: '刷新', disabled: busy, onclick: () => update([c.item]) }) },
  ], s.caches || []);
  return el('div', { class: 'panel' }, [head, el('div', { class: 'table-wrap' }, [tbl])]);
}

async function update(items) {
  if (busy) return;
  busy = true;
  render();
  try {
    const job = await api('/update', { method: 'POST', body: { items } });
    bus.emit('job-started', job);
    con.open(job.id, items.length ? '刷新缓存：' + items.join('、') : '刷新全部缓存');
    con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  } catch (e) {
    errorText = e.message;
    render();
  } finally {
    busy = false;
    render();
  }
}

/* ---------- 网络 ---------- */

function netPanel(s) {
  const net = s.net || {};
  const parts = [
    el('div', { class: 'panel-head' }, [
      el('h3', {}, ['网络']),
      el('span', { class: 'spacer' }),
      el('button', { type: 'button', class: 'btn btn-small', text: '探测镜像', disabled: busy,
        onclick: () => netAction('probe', 'mirrors') }),
    ]),
    netRow('GitHub 镜像加速', '通过探测出的健康镜像前缀改写 mise 的 GitHub 下载（url_replacements）',
      net.mirrors, 'mirrors'),
    netRow('hosts_ip 本地代理', '本地 CONNECT 代理，直接连接已知的 GitHub IP', net.hosts_ip, 'hosts'),
  ];
  if (net.upstream_proxy) {
    parts.push(el('div', { class: 'net-row' }, [
      el('div', { class: 'net-text' }, [
        el('div', { class: 'net-name', text: '上游代理' }),
        el('div', { class: 'net-desc mono', text: net.upstream_proxy }),
      ]),
    ]));
  }
  parts.push(el('p', { class: 'net-note',
    text: '镜像与 hosts 为可选功能，默认关闭，不会替代你自己的代理/VPN。' }));
  if (net.mirrors) {
    const list = net.active_mirrors || [];
    if (list.length) {
      parts.push(el('div', { class: 'table-wrap' }, [mirrorsTable(list)]));
    } else {
      parts.push(el('p', { class: 'net-note', text: '还没有可用镜像，点击「探测镜像」开始测速。' }));
    }
    if (net.attribution) {
      parts.push(el('p', { class: 'net-note hint', text: '镜像列表来源：' + net.attribution }));
    }
  }
  return el('div', { class: 'panel' }, parts);
}

function mirrorsTable(list) {
  return table([
    { label: '节点', cell: m => el('span', { class: 'mono', text: m.url }) },
    { label: '延迟', cell: m => m.latency_ms ? m.latency_ms + ' ms' : '—' },
    { label: '状态', cell: m => el('span', { class: 'badge-row' }, [
        m.verified ? badge('内容已校验', 'good') : null,
        m.release_ok ? badge('Release 可用', 'good') : badge('未验证', ''),
      ]) },
  ], list);
}

function netRow(name, desc, on, what) {
  const sw = el('button', { type: 'button', class: 'switch', role: 'switch',
    'aria-checked': String(!!on), 'aria-label': name });
  sw.addEventListener('click', async () => {
    if (sw.disabled) return;
    sw.disabled = true;
    const target = !(sw.getAttribute('aria-checked') === 'true');
    try { await netAction(target ? 'enable' : 'disable', what); }
    finally { sw.disabled = false; }
  });
  return el('div', { class: 'net-row' }, [
    el('div', { class: 'net-text' }, [
      el('div', { class: 'net-name', text: name }),
      el('div', { class: 'net-desc', text: desc }),
    ]),
    sw,
  ]);
}

async function netAction(action, what) {
  if (busy) return;
  busy = true;
  render();
  const label = what + ' · ' + (action === 'probe' ? '探测镜像' : action === 'enable' ? '启用' : '停用');
  try {
    const job = await api('/net/' + action, { method: 'POST', body: { what } });
    bus.emit('job-started', job);
    con.open(job.id, label);
    con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    if (action !== 'probe') await load(); // 配置已同步保存，拉新状态
  } catch (e) {
    errorText = e.message;
  } finally {
    busy = false;
    render();
  }
}

/* ---------- Scoop ---------- */

function scoopPanel(s) {
  const sc = s.scoop || {};
  return el('div', { class: 'panel' }, [
    el('div', { class: 'panel-head' }, [el('h3', {}, ['Scoop'])]),
    el('div', { class: 'net-row' }, [
      el('div', { class: 'net-text' }, [
        el('div', { class: 'net-name',
          text: (sc.enabled ? '已启用' : '未启用') + ' · hooks ' + (sc.hooks ? '开' : '关') }),
        el('div', { class: 'net-desc', text: 'buckets：' + ((sc.buckets || []).join('、') || '—') }),
      ]),
    ]),
  ]);
}

refreshBtn.addEventListener('click', () => load());
bus.on('job-finished', (job) => {
  if (job.kind === 'update' || job.kind === 'net') load();
});

export default {
  activate() { load(); },
};
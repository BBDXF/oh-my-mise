// 屏幕 1：搜索 / 安装。结果表 + 来源筛选；点击结果在弹窗中查看详情和安装候选。

import { el, badge, table, debounce } from '../util.js';
import { api } from '../api.js';
import { openInfo } from '../info.js';

const input = document.getElementById('search-input');
const chipsEl = document.getElementById('search-chips');
const stateEl = document.getElementById('search-state');
const resultsEl = document.getElementById('search-results');

let rows = [];            // 最近一次完整搜索结果
let active = new Set();   // 来源筛选（空 = 全部）
let seq = 0;              // 请求序号，丢弃过期响应

const debounced = debounce(() => search(), 300);
input.addEventListener('input', debounced);
input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); search(); } });

function setState(text, cls = 'state') {
  stateEl.hidden = !text;
  stateEl.className = cls;
  stateEl.textContent = text || '';
}

async function search() {
  const q = input.value.trim();
  const my = ++seq;
  rows = [];
  active.clear();
  renderChips();
  resultsEl.replaceChildren();
  if (!q) { setState('输入关键词，在 mise 注册表 / Scoop / brew / 系统包管理器中搜索'); return; }
  setState('搜索中…');
  try {
    const data = await api(`/search?q=${encodeURIComponent(q)}&limit=50`);
    if (my !== seq) return;
    rows = data || [];
    renderChips();
    renderResults();
  } catch (e) {
    if (my !== seq) return;
    resultsEl.replaceChildren();
    setState('搜索失败：' + e.message, 'state state-error');
  }
}

function renderChips() {
  const counts = new Map();
  for (const r of rows) counts.set(r.source, (counts.get(r.source) || 0) + 1);
  chipsEl.replaceChildren();
  if (!counts.size) return;
  chipsEl.append(chip('全部', rows.length, active.size === 0, () => {
    active.clear();
    renderChips();
    renderResults();
  }));
  for (const [src, n] of counts) {
    chipsEl.append(chip(src, n, active.has(src), () => {
      if (active.has(src)) active.delete(src); else active.add(src);
      renderChips();
      renderResults();
    }));
  }
}

function chip(label, n, on, onclick) {
  return el('button', { type: 'button', class: 'chip' + (on ? ' is-on' : ''), onclick }, [
    label, el('span', { class: 'chip-n', text: String(n) }),
  ]);
}

function renderResults() {
  const list = active.size ? rows.filter(r => active.has(r.source)) : rows;
  resultsEl.replaceChildren();
  if (!rows.length) { setState('没有匹配的结果'); return; }
  if (!list.length) { setState('所选来源下没有结果'); return; }
  setState('');
  resultsEl.replaceChildren(table([
    { label: '来源', cell: r => badge(r.source, 'src') },
    { label: '名称', cell: r => el('span', { class: 'mono', text: r.name }) },
    { label: '版本', cell: r => r.version || '—' },
    { label: '描述', cell: r => el('span', { class: 'desc', text: r.desc || '', title: r.desc || '' }) },
  ], list, { onRowClick: r => openInfo(r.name) }));
}

export default {
  activate() { input.focus(); },
};

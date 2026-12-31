// 屏幕 1：搜索 / 安装。结果表 + 候选面板 + 安装后的实时日志。

import { el, badge, table, debounce, bus } from '../util.js';
import { api } from '../api.js';
import { jobConsole } from '../console.js';
import { candidateCard } from '../candidates.js';
import { openInfo } from '../info.js';

const input = document.getElementById('search-input');
const chipsEl = document.getElementById('search-chips');
const stateEl = document.getElementById('search-state');
const split = document.getElementById('search-split');
const resultsEl = document.getElementById('search-results');
const panel = document.getElementById('candidate-panel');

const con = jobConsole();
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
  ], list, { onRowClick: r => openCandidate(r.name) }));
}

/* ---------- 候选面板 ---------- */

async function openCandidate(name) {
  split.classList.add('has-side');
  panel.hidden = false;
  panel.replaceChildren();
  panel.append(el('div', { class: 'panel-head' }, [
    el('h3', {}, ['候选方式 · ', el('span', { class: 'mono', text: name })]),
    el('span', { class: 'spacer' }),
    el('button', { type: 'button', class: 'btn btn-small', text: '详情', onclick: () => openInfo(name) }),
    el('button', { type: 'button', class: 'btn btn-small', text: '收起', onclick: closeCandidate }),
  ]));
  const list = el('div', { class: 'candidate-list' }, [el('p', { class: 'state', text: '解析候选中…' })]);
  panel.append(list);
  try {
    const cands = await api(`/candidates?name=${encodeURIComponent(name)}&check=1`);
    list.replaceChildren(...(cands || []).map(c => candidateCard(c, name, showJob)));
    if (!cands?.length) list.replaceChildren(el('p', { class: 'state', text: '没有可用的候选' }));
  } catch (e) {
    list.replaceChildren(el('p', { class: 'state state-error', text: '加载失败：' + e.message }));
  }
}

function showJob(job, title) {
  panel.append(con.el);
  con.open(job.id, title);
  con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
}

function closeCandidate() {
  split.classList.remove('has-side');
  panel.hidden = true;
  panel.replaceChildren();
  con.close();
  con.el.remove();
}

export default {
  activate() { input.focus(); },
};
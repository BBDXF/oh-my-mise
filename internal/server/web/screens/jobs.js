// 屏幕 3：任务。任务列表（有运行中任务时每 3s 轮询）+ 点击流式查看日志。

import { el, badge, table, fmtTime, bus } from '../util.js';
import { api } from '../api.js';
import { jobConsole } from '../console.js';

const stateEl = document.getElementById('jobs-state');
const resultsEl = document.getElementById('jobs-results');
const refreshBtn = document.getElementById('jobs-refresh');
const split = document.getElementById('jobs-split');
const consolePanel = document.getElementById('jobs-console-panel');

const con = jobConsole();
consolePanel.append(con.el);

const KIND = {
  install: '安装', uninstall: '卸载', update: '刷新缓存', net: '网络',
  upgrade: '升级', bucket: '桶', setup: '初始化',
};
const ST = {
  queued: ['排队中', ''],
  running: ['运行中', 'accent is-live'],
  done: ['完成', 'good'],
  failed: ['失败', 'bad'],
};

let jobs = [];
let timer = null;
let visible = false;
let selectedId = null;

function setState(text, cls = 'state') {
  stateEl.hidden = !text;
  stateEl.className = cls;
  stateEl.textContent = text || '';
}

async function load() {
  refreshBtn.disabled = true;
  try {
    jobs = (await api('/jobs')) || [];
    render();
  } catch (e) {
    setState('加载失败：' + e.message, 'state state-error');
  } finally {
    refreshBtn.disabled = false;
  }
  schedule();
}

function schedule() {
  if (timer) { clearInterval(timer); timer = null; }
  const busy = jobs.some(j => j.status === 'queued' || j.status === 'running');
  if (visible && busy) timer = setInterval(load, 3000);
}

function render() {
  if (!jobs.length) {
    resultsEl.replaceChildren();
    setState('还没有任务：安装、卸载、刷新缓存都会出现在这里');
    return;
  }
  setState('');
  resultsEl.replaceChildren(table([
    { label: '#', cell: j => el('span', { class: 'mono dim', text: j.id }) },
    { label: '类型', cell: j => badge(KIND[j.kind] || j.kind, 'src') },
    { label: '标题', cell: j => el('span', { class: 'mono', text: j.title }) },
    { label: '状态', cell: j => {
        const s = ST[j.status] || [j.status, ''];
        return badge(s[0], s[1]);
      } },
    { label: '开始', cell: j => fmtTime(j.started) },
    { label: '错误', cell: j => j.error
        ? el('span', { class: 'desc', text: j.error, title: j.error }) : '—' },
  ], jobs, {
    onRowClick: j => open(j.id, j.title, j),
    rowClass: j => (j.id === selectedId ? 'is-sel' : ''),
  }));
}

function open(id, title, job) {
  selectedId = id;
  consolePanel.hidden = false;
  split.classList.add('has-side');
  con.open(id, title, job);
  render();
}

refreshBtn.addEventListener('click', () => load());
bus.on('job-started', () => { if (visible) load(); });

export default {
  activate() { visible = true; load(); },
  deactivate() { visible = false; schedule(); },
  open,
};
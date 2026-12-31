// 屏幕 2：已安装。/api/tools 表格 + 卸载确认框（保留配置 / 仅当前项目）。

import { el, badge, table, bus, openModal } from '../util.js';
import { api } from '../api.js';

const stateEl = document.getElementById('tools-state');
const resultsEl = document.getElementById('tools-results');
const refreshBtn = document.getElementById('tools-refresh');
const onlyInstalled = document.getElementById('tools-installed-only');

let tools = [];
let loaded = false;

function setState(text, cls = 'state') {
  stateEl.hidden = !text;
  stateEl.className = cls;
  stateEl.textContent = text || '';
}

async function load() {
  refreshBtn.disabled = true;
  if (!loaded) setState('读取工具列表…');
  try {
    tools = (await api('/tools')) || [];
    loaded = true;
    render();
  } catch (e) {
    setState('加载失败：' + e.message, 'state state-error');
  } finally {
    refreshBtn.disabled = false;
  }
}

function render() {
  const list = tools.filter(t => t.installed || !onlyInstalled.checked);
  resultsEl.replaceChildren();
  if (!list.length) {
    setState(tools.length ? '没有已安装的工具' : 'mise 还没有任何工具记录');
    return;
  }
  setState('');
  resultsEl.replaceChildren(table([
    { label: '名称', cell: t => el('span', { class: 'mono', text: t.name }) },
    { label: '版本', cell: t => t.version || '—' },
    { label: '已安装', cell: t => t.installed ? badge('是', 'good') : badge('否', '') },
    { label: '激活', cell: t => t.active ? badge('是', 'accent') : badge('否', '') },
    { label: '配置来源', cell: t => t.config
        ? el('span', { class: 'path-cell mono', text: t.config, title: t.config }) : '—' },
    { label: '', cls: 'td-actions', cell: t => t.installed ? uninstallBtn(t) : null },
  ], list));
}

function uninstallBtn(tool) {
  const b = el('button', { type: 'button', class: 'btn btn-small', text: '卸载' });
  b.addEventListener('click', () => askUninstall(tool));
  return b;
}

function askUninstall(tool) {
  const keepBox = el('input', { type: 'checkbox' });
  const localBox = el('input', { type: 'checkbox' });
  const body = el('div', {}, [
    el('p', { style: 'margin:0' }, ['卸载 ', el('span', { class: 'mono', text: tool.name }),
      tool.version ? el('span', { class: 'dim' }, ['（' + tool.version + '）']) : null]),
    el('label', { class: 'check' }, [keepBox, '仅删除安装、保留配置']),
    el('label', { class: 'check' }, [localBox, '仅当前项目']),
  ]);
  const cancel = el('button', { type: 'button', class: 'btn', text: '取消' });
  const ok = el('button', { type: 'button', class: 'btn btn-danger', text: '卸载' });
  const m = openModal('卸载工具', [body, el('div', { class: 'modal-actions' }, [cancel, ok])]);
  cancel.addEventListener('click', m.close);
  ok.addEventListener('click', async () => {
    ok.disabled = true;
    cancel.disabled = true;
    try {
      const job = await api('/uninstall', { method: 'POST', body: {
        specs: [tool.name], keep_config: keepBox.checked, local: localBox.checked,
      } });
      m.close();
      bus.emit('job-started', job);
      bus.emit('open-job', { id: job.id, title: 'uninstall ' + tool.name });
    } catch (e) {
      ok.disabled = false;
      cancel.disabled = false;
      body.append(el('p', { class: 'state state-error', text: e.message }));
    }
  });
}

refreshBtn.addEventListener('click', () => load());
onlyInstalled.addEventListener('change', () => { if (loaded) render(); });
bus.on('job-finished', (job) => {
  if (job.kind === 'install' || job.kind === 'uninstall') loaded = false; // 下次进入重新拉取
});

export default {
  activate() { load(); },
};
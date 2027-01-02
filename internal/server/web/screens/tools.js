// 屏幕 2：已安装。/api/tools 表格 + 卸载确认框（保留配置 / 仅当前项目）
// + 检查更新（/api/outdated 标记可升级行，单项 / 全部升级）+ 详情弹窗。

import { el, badge, table, bus, openModal, confirmDialog } from '../util.js';
import { api } from '../api.js';
import { openInfo } from '../info.js';
import { projectScope } from '../project.js';

const stateEl = document.getElementById('tools-state');
const resultsEl = document.getElementById('tools-results');
const refreshBtn = document.getElementById('tools-refresh');
const onlyInstalled = document.getElementById('tools-installed-only');
const checkBtn = document.getElementById('tools-check');
const upgradeAllBtn = document.getElementById('tools-upgrade-all');

let tools = [];
let loaded = false;
let outdated = new Map(); // name -> {current, latest}
let checking = false;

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
    { label: '版本', cell: t => {
        const o = outdated.get(t.name);
        return el('span', { class: 'badge-row' }, [
          el('span', { text: t.version || '—' }),
          o ? badge('可升级 ' + (o.current ? o.current + ' → ' : '') + o.latest, 'warn') : null,
        ]);
      } },
    { label: '已安装', cell: t => t.installed ? badge('是', 'good') : badge('否', '') },
    { label: '激活', cell: t => t.active ? badge('是', 'accent') : badge('否', '') },
    { label: '配置来源', cell: t => t.config
        ? el('span', { class: 'path-cell mono', text: t.config, title: t.config }) : '—' },
    { label: '', cls: 'td-actions', cell: t => {
        if (!t.installed) return null;
        return el('span', { class: 'badge-row' }, [
          outdated.has(t.name) ? upgradeBtn(t.name) : null,
          el('button', { type: 'button', class: 'btn btn-small', text: '详情',
            onclick: () => openInfo(t.name) }),
          uninstallBtn(t),
        ]);
      } },
  ], list));
}

/* ---------- 升级 ---------- */

function upgradeBtn(name) {
  const b = el('button', { type: 'button', class: 'btn btn-small', text: '升级' });
  b.addEventListener('click', async () => {
    b.disabled = true;
    try { await submitUpgrade([name], 'upgrade ' + name); }
    catch (e) { b.disabled = false; setState('升级失败：' + e.message, 'state state-error'); }
  });
  return b;
}

async function submitUpgrade(specs, title) {
  const job = await api('/upgrade', { method: 'POST', body: { specs } });
  bus.emit('job-started', job);
  bus.emit('open-job', { id: job.id, title, job });
}

async function checkUpdates() {
  if (checking) return;
  checking = true;
  checkBtn.disabled = true;
  checkBtn.replaceChildren(el('span', { class: 'spinner' }), '检查更新中…');
  setState('检查更新中…');
  try {
    const list = (await api('/outdated')) || [];
    outdated = new Map(list.map(o => [o.name, o]));
    upgradeAllBtn.hidden = outdated.size === 0;
    upgradeAllBtn.textContent = '全部升级（' + outdated.size + '）';
    render();
    if (!outdated.size) setState('所有工具都是最新的');
  } catch (e) {
    setState('检查更新失败：' + e.message, 'state state-error');
  } finally {
    checking = false;
    checkBtn.disabled = false;
    checkBtn.textContent = '检查更新';
  }
}

function uninstallBtn(tool) {
  const b = el('button', { type: 'button', class: 'btn btn-small', text: '卸载' });
  b.addEventListener('click', () => askUninstall(tool));
  return b;
}

function askUninstall(tool) {
  const keepBox = el('input', { type: 'checkbox' });
  const scope = projectScope();
  keepBox.addEventListener('change', () => scope.setDisabled(keepBox.checked));
  const body = el('div', {}, [
    el('p', { style: 'margin:0' }, ['卸载 ', el('span', { class: 'mono', text: tool.name }),
      tool.version ? el('span', { class: 'dim' }, ['（' + tool.version + '）']) : null]),
    el('label', { class: 'check' }, [keepBox, '仅删除安装、保留配置']),
    scope.el,
  ]);
  const cancel = el('button', { type: 'button', class: 'btn', text: '取消' });
  const ok = el('button', { type: 'button', class: 'btn btn-danger', text: '卸载' });
  const m = openModal('卸载工具', [body, el('div', { class: 'modal-actions' }, [cancel, ok])]);
  cancel.addEventListener('click', m.close);
  ok.addEventListener('click', async () => {
    ok.disabled = true;
    cancel.disabled = true;
    ok.textContent = '提交中…';
    const keep = keepBox.checked;
    const { local, dir } = keep ? { local: false, dir: '' } : scope.value();
    try {
      const job = await api('/uninstall', { method: 'POST', body: {
        specs: [tool.name], keep_config: keep, local, dir,
      } });
      m.close();
      bus.emit('job-started', job);
      bus.emit('open-job', { id: job.id, title: 'uninstall ' + tool.name, job });
    } catch (e) {
      ok.disabled = false;
      cancel.disabled = false;
      ok.textContent = '卸载';
      body.append(el('p', { class: 'state state-error', text: e.message }));
    }
  });
}

refreshBtn.addEventListener('click', () => load());
onlyInstalled.addEventListener('change', () => { if (loaded) render(); });
checkBtn.addEventListener('click', () => checkUpdates());
upgradeAllBtn.addEventListener('click', () => {
  confirmDialog('全部升级',
    el('p', { style: 'margin:0' }, ['将升级全部 ', String(outdated.size), ' 个已过期的工具。']),
    '全部升级',
    () => submitUpgrade([], 'upgrade all'));
});
bus.on('job-finished', (job) => {
  if (job.kind === 'install' || job.kind === 'uninstall') loaded = false; // 下次进入重新拉取
  if (job.kind === 'upgrade') { // 版本信息已过期：清掉标记，回到本页时重查
    outdated = new Map();
    upgradeAllBtn.hidden = true;
    loaded = false;
    if (!document.getElementById('tab-tools').hidden) render();
  }
});

export default {
  activate() { load(); },
};
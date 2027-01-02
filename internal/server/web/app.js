// oh-my-mise Web 控制台入口：标签路由、顶栏信息、未登录横幅。

import { api, setAuthHandler } from './api.js';
import { bus, el } from './util.js';
import searchScreen from './screens/search.js';
import toolsScreen from './screens/tools.js';
import jobsScreen from './screens/jobs.js';
import statusScreen from './screens/status.js';
import configScreen from './screens/config.js';
import guideScreen from './screens/guide.js';

const TABS = ['search', 'tools', 'jobs', 'status', 'config', 'guide'];
const screens = {
  search: searchScreen,
  tools: toolsScreen,
  jobs: jobsScreen,
  status: statusScreen,
  config: configScreen,
  guide: guideScreen,
};

const nav = document.getElementById('nav');
const banner = document.getElementById('auth-banner');
let current = null;

function go(tab) {
  if (!TABS.includes(tab)) tab = 'search';
  if (current !== tab) {
    if (current != null) {
      screens[current].deactivate?.();
      document.getElementById('tab-' + current).hidden = true;
    }
    current = tab;
    document.getElementById('tab-' + tab).hidden = false;
    for (const b of nav.querySelectorAll('.nav-item')) {
      b.classList.toggle('is-active', b.dataset.tab === tab);
    }
    screens[tab].activate?.();
  }
  if (location.hash !== '#/' + tab) history.replaceState(null, '', '#/' + tab);
}

nav.addEventListener('click', (e) => {
  const b = e.target.closest('.nav-item');
  if (b) go(b.dataset.tab);
});

window.addEventListener('hashchange', () => go(location.hash.slice(2)));

// 其他屏幕发起的任务：跳到「任务」并打开日志。
bus.on('go', ({ tab }) => go(tab));
bus.on('open-job', ({ id, title, job }) => {
  go('jobs');
  screens.jobs.open(id, title, job);
});

// 任何 401 都显示登录横幅。
setAuthHandler(() => { banner.hidden = false; });

// 顶栏：版本与 OMM_HOME；mise 未安装时显示初始化横幅（所有页面顶部）。
const initBanner = document.getElementById('init-banner');
const initBtn = document.getElementById('init-run');

function loadStatus() {
  api('/status').then((s) => {
    const v = document.getElementById('topbar-version');
    if (s.version) v.textContent = 'v' + s.version;
    const home = document.getElementById('topbar-home');
    home.textContent = s.home || '';
    home.title = s.home || '';
    initBanner.hidden = s.mise_ready !== false;
  }).catch(() => { /* 401 时横幅已由 setAuthHandler 显示 */ });
}

initBtn.addEventListener('click', async () => {
  initBtn.disabled = true;
  initBtn.textContent = '启动中…';
  try {
    const job = await api('/setup', { method: 'POST', body: { force: false } });
    bus.emit('job-started', job);
    bus.emit('open-job', { id: job.id, title: 'setup', job });
  } catch (e) {
    initBanner.querySelectorAll('.state-error').forEach(n => n.remove());
    initBanner.append(el('span', { class: 'state state-error', text: e.message }));
    initBtn.disabled = false;
    initBtn.textContent = '初始化 (omm setup)';
  }
});

// 初始化任务结束（无论成败）后重新拉状态：成功则收起横幅。
bus.on('job-finished', (job) => { if (job.kind === 'setup') loadStatus(); });

loadStatus();

go((location.hash.match(/^#\/([a-z]+)/) || [])[1] || 'search');
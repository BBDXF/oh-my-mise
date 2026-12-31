// oh-my-mise Web 控制台入口：标签路由、顶栏信息、未登录横幅。

import { api, setAuthHandler } from './api.js';
import { bus } from './util.js';
import searchScreen from './screens/search.js';
import toolsScreen from './screens/tools.js';
import jobsScreen from './screens/jobs.js';
import statusScreen from './screens/status.js';
import configScreen from './screens/config.js';

const TABS = ['search', 'tools', 'jobs', 'status', 'config'];
const screens = {
  search: searchScreen,
  tools: toolsScreen,
  jobs: jobsScreen,
  status: statusScreen,
  config: configScreen,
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
bus.on('open-job', ({ id, title }) => {
  go('jobs');
  screens.jobs.open(id, title);
});

// 任何 401 都显示登录横幅。
setAuthHandler(() => { banner.hidden = false; });

// 顶栏：版本与 OMM_HOME。
api('/status').then((s) => {
  const v = document.getElementById('topbar-version');
  if (s.version) v.textContent = 'v' + s.version;
  const home = document.getElementById('topbar-home');
  home.textContent = s.home || '';
  home.title = s.home || '';
}).catch(() => { /* 401 时横幅已由 setAuthHandler 显示 */ });

go((location.hash.match(/^#\/([a-z]+)/) || [])[1] || 'search');
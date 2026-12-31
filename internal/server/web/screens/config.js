// 屏幕 5：配置。TOML 编辑器，服务端校验错误内联显示。

import { api } from '../api.js';

const pathEl = document.getElementById('config-path');
const textEl = document.getElementById('config-text');
const errEl = document.getElementById('config-error');
const savedEl = document.getElementById('config-saved');
const saveBtn = document.getElementById('config-save');
const reloadBtn = document.getElementById('config-reload');

let loadedText = null;

async function load() {
  setBusy(true);
  errEl.hidden = true;
  try {
    const cfg = await api('/config');
    pathEl.textContent = cfg.path || '';
    pathEl.title = cfg.path || '';
    textEl.value = cfg.text || '';
    loadedText = textEl.value;
    textEl.placeholder = '';
  } catch (e) {
    errEl.textContent = '加载失败：' + e.message;
    errEl.hidden = false;
  } finally {
    setBusy(false);
  }
}

function setBusy(b) {
  saveBtn.disabled = b;
  reloadBtn.disabled = b;
  textEl.disabled = b;
}

async function save() {
  setBusy(true);
  errEl.hidden = true;
  savedEl.hidden = true;
  try {
    await api('/config', { method: 'PUT', body: { text: textEl.value } });
    loadedText = textEl.value;
    savedEl.hidden = false;
    setTimeout(() => { savedEl.hidden = true; }, 2500);
  } catch (e) {
    errEl.textContent = e.message; // 服务端 TOML 校验错误
    errEl.hidden = false;
  } finally {
    setBusy(false);
  }
}

textEl.addEventListener('input', () => { savedEl.hidden = true; });
textEl.addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); save(); }
});
saveBtn.addEventListener('click', save);
reloadBtn.addEventListener('click', () => {
  if (loadedText !== null && textEl.value !== loadedText &&
      !confirm('有未保存的修改，重新加载将丢弃。继续？')) return;
  load();
});

export default {
  activate() { if (loadedText === null) load(); },
};
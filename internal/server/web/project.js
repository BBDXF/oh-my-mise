// 「仅当前项目」复用控件：勾选后显示并允许修改项目目录（默认取守护进程工作目录）。
// 项目级安装/卸载会在该目录执行 mise use/unuse，写入项目自带的 mise.toml。

import { el } from './util.js';
import { api } from './api.js';

let defaultDirPromise = null;

/** 守护进程的工作目录；Web 端默认的项目目录。请求失败时返回空字符串。 */
export function defaultProjectDir() {
  if (!defaultDirPromise) {
    defaultDirPromise = api('/status').then(s => s.cwd || '').catch(() => '');
  }
  return defaultDirPromise;
}

/**
 * 返回 { el, checkbox, dirInput, setDisabled(v), value() }。
 * value() -> { local, dir }；未勾选时 dir 恒为空。
 */
export function projectScope() {
  let defaultDir = '';
  const checkbox = el('input', { type: 'checkbox' });
  const dirInput = el('input', {
    class: 'version-input project-dir-input', type: 'text',
    placeholder: '项目目录（绝对路径）', spellcheck: 'false', autocomplete: 'off', hidden: true,
  });
  const note = el('span', { class: 'version-hint project-dir-note', text: '写入该项目下的 mise.toml', hidden: true });
  const box = el('div', { class: 'project-scope' }, [
    el('label', { class: 'check' }, [checkbox, '仅当前项目']),
    dirInput,
    note,
  ]);

  const ensureDefault = () => {
    defaultProjectDir().then(d => {
      defaultDir = d;
      if (checkbox.checked && !dirInput.value && d) dirInput.value = d;
    });
  };
  defaultProjectDir().then(d => { defaultDir = d; });

  checkbox.addEventListener('change', () => {
    const on = checkbox.checked;
    dirInput.hidden = !on;
    note.hidden = !on;
    if (on) {
      ensureDefault();
      if (!dirInput.value && defaultDir) dirInput.value = defaultDir;
      dirInput.focus();
    }
  });

  return {
    el: box,
    checkbox,
    dirInput,
    setDisabled(v) {
      checkbox.disabled = v;
      dirInput.disabled = v;
    },
    value() {
      if (!checkbox.checked) return { local: false, dir: '' };
      return { local: true, dir: dirInput.value.trim() || defaultDir || '' };
    },
  };
}

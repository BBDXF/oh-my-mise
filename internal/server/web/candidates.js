// 安装候选卡片：搜索页候选面板与「详情」弹窗共用。
// 安装提交成功后调用 onJob(job, title)，由宿主决定把任务日志接到哪里。
// 支持的候选带「可选版本…」控件：懒加载 /api/versions，成功后换成下拉框，
// 失败或空列表时保留自由文本输入作为兜底。

import { el, badge, copyButton, bus } from '../util.js';
import { api } from '../api.js';

/** spec -> Promise<string[]>（旧在前）。按 spec 缓存，重开面板不重复请求。 */
const versionsCache = new Map();

function loadVersions(spec) {
  let p = versionsCache.get(spec);
  if (!p) {
    p = api('/versions?name=' + encodeURIComponent(spec))
      .then(v => (Array.isArray(v) ? v : []).filter(s => typeof s === 'string' && s.trim()));
    // 失败不缓存，下次点击可重试。
    p.catch(() => { if (versionsCache.get(spec) === p) versionsCache.delete(spec); });
    versionsCache.set(spec, p);
  }
  return p;
}

export function candidateCard(c, name, onJob) {
  const head = el('div', { class: 'cand-head' }, [
    c.spec ? el('span', { class: 'mono cand-spec', text: c.spec }) : null,
    badge(c.backend || '?', 'src'),
    el('span', { class: 'conf' }, ['置信 ', el('b', { text: String(c.confidence ?? '—') })]),
  ]);
  head.append(c.supported ? badge('omm 可安装', 'good') : badge('需手动', ''));
  const hook = (c.notes || []).some(n => /power\s*shell/i.test(n) && /hook/i.test(n));
  if (hook) head.append(badge('会执行 bucket 中的 PowerShell 脚本', 'warn'));

  const card = el('div', { class: 'cand' }, [head]);
  if ((c.notes || []).length) {
    card.append(el('ul', { class: 'notes' }, c.notes.map(n => el('li', { text: n }))));
  }

  if (c.supported) {
    const versionInput = el('input', { class: 'version-input', type: 'text', placeholder: '版本（可选）',
      spellcheck: 'false', autocomplete: 'off' });
    const pickBtn = el('button', { type: 'button', class: 'btn btn-small', text: '可选版本…' });
    const hint = el('span', { class: 'version-hint' });
    const versionBox = el('div', { class: 'version-box' }, [versionInput, pickBtn, hint]);
    const localBox = el('input', { type: 'checkbox' });
    const install = el('button', { type: 'button', class: 'btn btn-primary btn-small', text: '安装' });
    let sel = null; // 加载成功后替换 pickBtn 的下拉框

    /** 安装用的版本值：有下拉框时以它为准，否则用自由文本。 */
    const currentVersion = () => (sel ? sel.value : versionInput.value.trim());

    pickBtn.addEventListener('click', async () => {
      pickBtn.disabled = true;
      pickBtn.replaceChildren(el('span', { class: 'spinner' }), '加载版本…');
      hint.textContent = '';
      try {
        const versions = await loadVersions(c.spec);
        if (!versions.length) {
          pickBtn.textContent = '可选版本…';
          hint.textContent = '共 0 个版本';
          return; // 保留输入框兜底
        }
        const newest = versions.slice(-200).reverse(); // 最新在前，最多 200 个
        sel = el('select', { class: 'select version-select', 'aria-label': '选择版本' }, [
          el('option', { value: '' }, ['最新 (latest)']),
          ...newest.map(v => el('option', { value: v }, [v])),
        ]);
        versionInput.hidden = true;
        pickBtn.replaceWith(sel);
        hint.textContent = '共 ' + versions.length + ' 个版本';
      } catch (e) {
        pickBtn.textContent = '可选版本…'; // 允许重试
        hint.textContent = e.message;      // 查询失败：保留输入框兜底
      } finally {
        if (!install.disabled) pickBtn.disabled = false; // 安装进行中则保持禁用
      }
    });

    card.append(el('div', { class: 'cand-controls' }, [
      versionBox,
      el('label', { class: 'check' }, [localBox, '仅当前项目']),
      install,
    ]));
    install.addEventListener('click', async () => {
      install.disabled = true;
      versionInput.disabled = true;
      pickBtn.disabled = true;
      if (sel) sel.disabled = true;
      localBox.disabled = true;
      card.querySelector('.cand-error')?.remove();
      try {
        const job = await api('/install', { method: 'POST', body: {
          name, spec: c.spec, version: currentVersion(), local: localBox.checked,
        } });
        bus.emit('job-started', job);
        onJob?.(job, 'install ' + c.spec);
      } catch (e) {
        card.append(el('p', { class: 'state state-error cand-error', text: e.message }));
        install.disabled = false;
        versionInput.disabled = false;
        pickBtn.disabled = false;
        if (sel) sel.disabled = false;
        localBox.disabled = false;
      }
    });
  } else {
    const cmd = c.command || c.spec;
    card.append(el('div', { class: 'cand-command' }, [
      el('p', { class: 'hint', text: '需自行在终端执行，omm 不会运行' }),
      el('code', { text: cmd }),
      copyButton(cmd),
    ]));
  }
  return card;
}
// 安装候选卡片：搜索页候选面板与「详情」弹窗共用。
// 安装提交成功后调用 onJob(job, title)，由宿主决定把任务日志接到哪里。
// 支持的候选带「可选版本…」控件：懒加载 /api/versions，成功后换成下拉框，
// 失败或空列表时保留自由文本输入作为兜底。

import { el, badge, copyButton, bus } from '../util.js';
import { api } from '../api.js';
import { projectScope } from '../project.js';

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
    // 输入框与下拉框放在固定尺寸的槽位里切换，按钮与版本数提示宽度固定，避免加载/切换时布局跳动。
    const versionSlot = el('div', { class: 'version-slot' }, [versionInput]);
    const pickBtn = el('button', { type: 'button', class: 'btn btn-small version-pick', text: '可选版本…' });
    const hint = el('span', { class: 'version-hint' });
    const versionBox = el('div', { class: 'version-box' }, [versionSlot, pickBtn, hint]);
    const scope = projectScope();
    const install = el('button', { type: 'button', class: 'btn btn-primary btn-small', text: '安装' });
    let sel = null; // 加载后加入槽位的下拉框；与手动输入框互斥显示

    const setHint = (text) => { hint.textContent = text; hint.title = text; };
    const showSelect = (on) => {
      if (!sel) return;
      sel.hidden = !on;
      versionInput.hidden = on;
      pickBtn.textContent = on ? '手动输入' : '版本列表';
      if (on) {
        const v = versionInput.value.trim();
        sel.value = [...sel.options].some(o => o.value === v) ? v : '';
      } else {
        versionInput.value = sel.value;
        // 不触发滚动：聚焦输入框时避免弹窗内容被浏览器滚到视野内造成跳动。
        versionInput.focus({ preventScroll: true });
      }
    };

    /** 安装用的版本值：下拉框显示时以它为准，否则用自由文本。 */
    const currentVersion = () => (sel && !sel.hidden ? sel.value : versionInput.value.trim());

    pickBtn.addEventListener('click', async () => {
      if (sel) { showSelect(sel.hidden); return; } // 已加载：在输入框与版本列表之间切换
      pickBtn.disabled = true;
      pickBtn.replaceChildren(el('span', { class: 'spinner' }), '加载版本…');
      setHint('');
      try {
        const versions = await loadVersions(c.spec);
        if (!versions.length) {
          pickBtn.textContent = '可选版本…';
          setHint('共 0 个版本');
          return; // 保留输入框兜底
        }
        const newest = versions.slice(-200).reverse(); // 最新在前，最多 200 个
        sel = el('select', { class: 'select version-select', 'aria-label': '选择版本' }, [
          el('option', { value: '' }, ['最新 (latest)']),
          ...newest.map(v => el('option', { value: v }, [v])),
        ]);
        versionSlot.append(sel);
        showSelect(true);
        setHint('共 ' + versions.length + ' 个版本');
      } catch (e) {
        pickBtn.textContent = '可选版本…'; // 允许重试
        setHint(e.message);                // 查询失败：保留输入框兜底
      } finally {
        if (!install.disabled) pickBtn.disabled = false; // 安装进行中则保持禁用
      }
    });

    card.append(el('div', { class: 'cand-controls' }, [
      versionBox,
      scope.el,
      install,
    ]));
    install.addEventListener('click', async () => {
      install.disabled = true;
      versionInput.disabled = true;
      pickBtn.disabled = true;
      if (sel) sel.disabled = true;
      scope.setDisabled(true);
      card.querySelector('.cand-error')?.remove();
      const { local, dir } = scope.value();
      try {
        const job = await api('/install', { method: 'POST', body: {
          name, spec: c.spec, version: currentVersion(), local, dir,
        } });
        bus.emit('job-started', job);
        onJob?.(job, 'install ' + c.spec);
      } catch (e) {
        card.append(el('p', { class: 'state state-error cand-error', text: e.message }));
        install.disabled = false;
        versionInput.disabled = false;
        pickBtn.disabled = false;
        if (sel) sel.disabled = false;
        scope.setDisabled(false);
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
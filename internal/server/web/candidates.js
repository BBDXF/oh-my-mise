// 安装候选卡片：搜索页候选面板与「详情」弹窗共用。
// 安装提交成功后调用 onJob(job, title)，由宿主决定把任务日志接到哪里。

import { el, badge, copyButton, bus } from '../util.js';
import { api } from '../api.js';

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
    const version = el('input', { class: 'version-input', type: 'text', placeholder: '版本（可选）',
      spellcheck: 'false', autocomplete: 'off' });
    const localBox = el('input', { type: 'checkbox' });
    const install = el('button', { type: 'button', class: 'btn btn-primary btn-small', text: '安装' });
    card.append(el('div', { class: 'cand-controls' }, [
      version,
      el('label', { class: 'check' }, [localBox, '仅当前项目']),
      install,
    ]));
    install.addEventListener('click', async () => {
      install.disabled = true;
      version.disabled = true;
      localBox.disabled = true;
      card.querySelector('.cand-error')?.remove();
      try {
        const job = await api('/install', { method: 'POST', body: {
          name, spec: c.spec, version: version.value.trim(), local: localBox.checked,
        } });
        bus.emit('job-started', job);
        onJob?.(job, 'install ' + c.spec);
      } catch (e) {
        card.append(el('p', { class: 'state state-error cand-error', text: e.message }));
        install.disabled = false;
        version.disabled = false;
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
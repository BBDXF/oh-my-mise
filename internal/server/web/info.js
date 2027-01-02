// 「详情」弹窗：/api/info 的 scoop / brew 信息与安装候选（候选卡片与搜索页共用）。
// 搜索页候选面板和已安装表格都通过 openInfo(name) 打开。

import { el, badge, openModal, copyButton } from '../util.js';
import { api } from '../api.js';
import { jobConsole } from '../console.js';
import { candidateCard } from '../candidates.js';

export function openInfo(name) {
  const con = jobConsole();
  const body = el('div', { class: 'info-stack' }, [el('p', { class: 'state', text: '加载中…' })]);
  const m = openModal('软件包详情 · ' + name, [body, con.el]);
  m.box.classList.add('modal-wide');
  load();

  async function load() {
    try {
      const info = await api(`/info?name=${encodeURIComponent(name)}&check=1`);
      body.replaceChildren();
      if (info.error) body.append(el('p', { class: 'state state-error', text: '解析候选失败：' + info.error }));
      body.append(section('Scoop', (info.scoop || []).map(scoopBlock)));
      body.append(section('brew', (info.brew || []).map(brewBlock)));
      const cands = info.candidates || [];
      body.append(section('候选方式', cands.map(c => candidateCard(c, name, (job, title) => {
        con.open(job.id, title, job);
        con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
      })), cands.length ? null : '没有可用的候选'));
    } catch (e) {
      body.replaceChildren(el('p', { class: 'state state-error', text: '加载失败：' + e.message }));
    }
  }
}

function section(title, blocks, empty) {
  return el('div', {}, [
    el('h4', { class: 'info-h' }, [title]),
    blocks.length
      ? el('div', { class: 'info-stack' }, blocks)
      : el('p', { class: 'state', text: empty || '暂无' }),
  ]);
}

function scoopBlock(p) {
  const box = pkgBlock(p, badge(p.bucket || 'scoop', 'src'));
  if ((p.notes || []).length) {
    box.append(el('ul', { class: 'notes' }, p.notes.map(n => el('li', { text: n }))));
  }
  return box;
}

function brewBlock(p) {
  const box = pkgBlock(p, [
    badge(p.cask ? 'brew cask' : 'brew formula', 'src'),
    p.upstream ? el('span', { class: 'conf' }, ['上游 ', el('b', { text: p.upstream })]) : null,
  ]);
  return box;
}

function pkgBlock(p, headExtra) {
  const head = el('div', { class: 'cand-head' }, [
    ...headExtra,
    el('span', { class: 'mono cand-spec', text: p.name }),
    p.version ? el('span', { class: 'dim mono', text: p.version }) : null,
  ]);
  const box = el('div', { class: 'cand' }, [head]);
  if (p.desc) box.append(el('p', { class: 'info-desc', text: p.desc }));
  box.append(homeRow(p.homepage));
  return box;
}

/** 主页：纯文本 + 复制按钮；只有 http(s) 链接才做成 <a>（防 javascript: 之类）。 */
function homeRow(u) {
  if (!u) return null;
  const link = /^https?:\/\//i.test(u)
    ? el('a', { href: u, target: '_blank', rel: 'noopener noreferrer', text: u })
    : el('span', { class: 'mono', text: u });
  return el('div', { class: 'info-home' }, [link, copyButton(u)]);
}
// 屏幕 6：使用说明。fetch /usage.md（静态文件，无需令牌），markdown.js 安全渲染；
// 目录由 ## 标题生成，点击 scrollIntoView 滚动（不用 href，避免干扰哈希路由）。

import { el } from '../util.js';
import { renderMarkdown } from '../markdown.js';

const bodyEl = document.getElementById('guide-body');
const refreshBtn = document.getElementById('guide-refresh');

let loaded = false;

async function load() {
  refreshBtn.disabled = true;
  bodyEl.replaceChildren(el('p', { class: 'state', text: '加载中…' }));
  try {
    const res = await fetch('/usage.md');
    if (!res.ok) throw new Error('HTTP ' + res.status);
    const article = el('article', { class: 'guide-content' }, renderMarkdown(await res.text()));

    const links = [];
    for (const h of article.querySelectorAll('h2')) {
      const b = el('button', { type: 'button', class: 'toc-link', text: h.textContent });
      b.addEventListener('click', () => h.scrollIntoView({ behavior: 'smooth', block: 'start' }));
      links.push(b);
    }
    const toc = el('nav', { class: 'guide-toc', 'aria-label': '目录' }, [
      el('div', { class: 'guide-toc-title', text: '目录' }),
      ...links,
    ]);
    bodyEl.replaceChildren(el('div', { class: 'guide-layout' }, [toc, article]));
    loaded = true;
  } catch (e) {
    bodyEl.replaceChildren(el('p', { class: 'state state-error', text: '加载失败：' + e.message }));
  } finally {
    refreshBtn.disabled = false;
  }
}

refreshBtn.addEventListener('click', () => { loaded = false; load(); });

export default {
  activate() { if (!loaded) load(); },
};
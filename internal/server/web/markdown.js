// 小型安全 Markdown 渲染器（只需覆盖 usage.md）：#/##/### 标题、段落、``` 代码块（带复制按钮）、
// 管道表格、- 无序列表、行内 code 与加粗；未知语法退回纯文本，不渲染链接。
// 全部 createElement/textContent 建节点，不碰 innerHTML。

import { el, copyButton } from './util.js';

const FENCE = /^```(\w*)\s*$/;
const HEAD = /^(#{1,3})\s+(.*)$/;
const LIST = /^-\s+(.*)$/;
// A line that opens (or is inside) a blockquote: starts with ">" (or "> "). An empty ">" closes it.
const QUOTE = /^>\s?/;

function isTableSep(line) {
  const t = line.trim();
  if (!t.startsWith('|') || !t.endsWith('|')) return false;
  return t.slice(1, -1).split('|').every(p => /^\s*:?-+:?\s*$/.test(p));
}

function rowCells(line) {
  return line.trim().replace(/^\|/, '').replace(/\|$/, '').split('|').map(s => s.trim());
}

function blockStart(line, next) {
  if (FENCE.test(line) || HEAD.test(line) || LIST.test(line) || QUOTE.test(line)) return true;
  return line.trimStart().startsWith('|') && next != null && isTableSep(next);
}

/** 行内解析：`code` 与 **加粗**，其余按纯文本追加到 into。 */
function inline(text, into) {
  let last = 0;
  for (const m of text.matchAll(/(`[^`]+`|\*\*[^*]+\*\*)/g)) {
    if (m.index > last) into.append(text.slice(last, m.index));
    const tok = m[0];
    into.append(tok.startsWith('`')
      ? el('code', {}, [tok.slice(1, -1)])
      : el('strong', {}, [tok.slice(2, -2)]));
    last = m.index + tok.length;
  }
  if (last < text.length) into.append(text.slice(last));
}

function codeBlock(text, lang) {
  const btn = copyButton(text);
  btn.classList.add('guide-copy');
  return el('div', { class: 'guide-code' }, [
    el('div', { class: 'guide-code-head' }, [
      el('span', { class: 'guide-code-lang', text: lang || '' }),
      btn,
    ]),
    el('pre', {}, [el('code', {}, [text])]),
  ]);
}

function mdTable(rows) {
  const head = el('thead', {}, [el('tr', {}, rowCells(rows[0]).map(c => {
    const th = el('th'); inline(c, th); return th;
  }))]);
  const body = el('tbody', {}, rows.slice(2).map(r => el('tr', {}, rowCells(r).map(c => {
    const td = el('td'); inline(c, td); return td;
  }))));
  return el('div', { class: 'table-wrap' }, [el('table', { class: 'guide-table' }, [head, body])]);
}

/** 由标题文本派生锚点 id（保留中日韩字符），重复时加后缀。 */
function slug(text, used) {
  let s = text.toLowerCase().replace(/[^\p{L}\p{N}\s-]/gu, '').trim().replace(/\s+/g, '-');
  if (!s) s = 'section';
  let id = s, n = 2;
  while (used.has(id)) id = s + '-' + n++;
  used[id] = true;
  return id;
}

/** 渲染 Markdown 文本 → 块节点数组；标题带 id，供目录 scrollIntoView 定位。 */
export function renderMarkdown(src) {
  const lines = src.replace(/\r\n?/g, '\n').split('\n');
  const out = [];
  const used = new Set();
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }
    const fence = line.match(FENCE);
    if (fence) {
      const buf = [];
      i++;
      while (i < lines.length && !FENCE.test(lines[i])) { buf.push(lines[i]); i++; }
      i++;
      out.push(codeBlock(buf.join('\n'), fence[1]));
      continue;
    }
    const head = line.match(HEAD);
    if (head) {
      const h = el('h' + head[1].length, { id: slug(head[2].trim(), used) });
      inline(head[2], h);
      out.push(h);
      i++;
      continue;
    }
    if (QUOTE.test(line)) {
      // Blockquote: collect consecutive ">" lines (an empty ">" is a blank line inside the quote),
      // strip the ">" prefix, then render the inner content recursively so code blocks, lists and
      // inline markup work exactly as they would outside the quote.
      const inner = [];
      while (i < lines.length && QUOTE.test(lines[i])) {
        inner.push(lines[i].replace(QUOTE, ''));
        i++;
      }
      const bq = el('blockquote', { class: 'guide-quote' });
      renderMarkdown(inner.join('\n')).forEach(n => bq.append(n));
      out.push(bq);
      continue;
    }
    if (line.trimStart().startsWith('|') && isTableSep(lines[i + 1] || '')) {
      const rows = [];
      while (i < lines.length && lines[i].trim().startsWith('|')) { rows.push(lines[i]); i++; }
      out.push(mdTable(rows));
      continue;
    }
    if (LIST.test(line)) {
      const ul = el('ul');
      while (i < lines.length && LIST.test(lines[i])) {
        const li = el('li');
        inline(LIST.exec(lines[i])[1], li);
        ul.append(li);
        i++;
      }
      out.push(ul);
      continue;
    }
    // 段落：合并相邻纯文本行（中文软换行，直接拼接），再走行内解析。
    const buf = [line.trim()];
    i++;
    while (i < lines.length && lines[i].trim() && !blockStart(lines[i], lines[i + 1])) {
      buf.push(lines[i].trim());
      i++;
    }
    const p = el('p');
    inline(buf.join(''), p);
    out.push(p);
  }
  return out;
}
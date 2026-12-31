// 小型 DOM / 格式化 / 事件总线工具。全部用 createElement + textContent 建节点（不信任 innerHTML）。

/** el(tag, attrs, children)：attrs 支持 class / text / on* 监听器 / 其余 attribute；children 为节点或字符串。 */
export function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v == null || v === false) continue;
    if (k === 'class') node.className = v;
    else if (k === 'text') node.textContent = v;
    else if (k.startsWith('on') && typeof v === 'function') node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v === true ? '' : String(v));
  }
  for (const c of [].concat(children)) {
    if (c == null || c === false) continue;
    node.append(c.nodeType ? c : document.createTextNode(String(c)));
  }
  return node;
}

export function badge(text, cls = '') {
  return el('span', { class: ('badge ' + cls).trim() }, [text]);
}

/** table(cols, rows, opts)：cols = [{label, cell(row), cls?}]；opts = {onRowClick?, rowClass?} */
export function table(cols, rows, { onRowClick, rowClass } = {}) {
  const thead = el('thead', {}, [el('tr', {}, cols.map(c => el('th', {}, [c.label])))]);
  const body = rows.map(row => {
    const tds = cols.map(c => el('td', { class: c.cls || '' }, [
      typeof c.cell === 'function' ? c.cell(row) : c.cell,
    ]));
    if (!onRowClick) return el('tr', {}, tds);
    const tr = el('tr', { class: 'clickable' + (rowClass ? ' ' + rowClass(row) : '') }, tds);
    tr.addEventListener('click', () => onRowClick(row));
    return tr;
  });
  return el('table', { class: 'table' }, [thead, el('tbody', {}, body)]);
}

/** 极简事件总线：'go' / 'open-job' / 'job-started' / 'job-finished' */
export const bus = (() => {
  const t = new EventTarget();
  return {
    emit(name, detail) { t.dispatchEvent(new CustomEvent(name, { detail })); },
    on(name, fn) { t.addEventListener(name, e => fn(e.detail)); },
  };
})();

export function fmtBytes(n) {
  if (!Number.isFinite(n) || n <= 0) return '—';
  const u = ['B', 'KB', 'MB', 'GB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 ? String(n) : n.toFixed(1)) + ' ' + u[i];
}

export function fmtTime(s) {
  if (!s) return '—';
  const d = new Date(s);
  if (isNaN(d)) return String(s);
  const p = x => String(x).padStart(2, '0');
  return `${d.getMonth() + 1}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

export function debounce(fn, ms) {
  let t;
  return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); };
}

export function copyText(text) {
  if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(text);
  return new Promise((resolve, reject) => {
    const ta = el('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.append(ta);
    ta.select();
    try { document.execCommand('copy'); resolve(); } catch (e) { reject(e); }
    ta.remove();
  });
}

export function copyButton(text) {
  const b = el('button', { type: 'button', class: 'btn btn-small', text: '复制' });
  b.addEventListener('click', async () => {
    b.disabled = true;
    try { await copyText(text); b.textContent = '已复制'; } catch { b.textContent = '复制失败'; }
    setTimeout(() => { b.disabled = false; b.textContent = '复制'; }, 1500);
  });
  return b;
}

/** 确认框（危险操作统一入口）：onOk 抛错时内联显示错误并恢复按钮。 */
export function confirmDialog(title, content, okText, onOk) {
  const body = el('div', {}, [].concat(content));
  const cancel = el('button', { type: 'button', class: 'btn', text: '取消' });
  const ok = el('button', { type: 'button', class: 'btn btn-danger', text: okText });
  const m = openModal(title, [body, el('div', { class: 'modal-actions' }, [cancel, ok])]);
  cancel.addEventListener('click', m.close);
  ok.addEventListener('click', async () => {
    ok.disabled = true;
    cancel.disabled = true;
    try { await onOk(); m.close(); }
    catch (e) {
      ok.disabled = false;
      cancel.disabled = false;
      body.append(el('p', { class: 'state state-error', text: e.message }));
    }
  });
  return m;
}

/** 通用模态框，返回 {close}；点遮罩或 Esc 关闭。 */
export function openModal(title, bodyNodes) {
  const root = document.getElementById('modal-root');
  const box = el('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true' }, [
    el('div', { class: 'modal-head' }, [el('h3', {}, [title])]),
    el('div', { class: 'modal-body' }, bodyNodes),
  ]);
  const overlay = el('div', { class: 'modal-overlay' }, [box]);
  function close() { overlay.remove(); document.removeEventListener('keydown', onKey); }
  function onKey(e) { if (e.key === 'Escape') close(); }
  overlay.addEventListener('click', e => { if (e.target === overlay) close(); });
  document.addEventListener('keydown', onKey);
  root.append(overlay);
  return { close, box };
}
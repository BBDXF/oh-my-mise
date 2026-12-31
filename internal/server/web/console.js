// 任务日志控制台组件：把 SSE 流追加进 <pre>，自动滚动，结束时显示状态徽章。
// 任务在订阅前就已结束时，SSE 的 end 事件最多要等 15s（服务端 keepalive 周期）才发出，
// 所以打开 1.5s 后主动查一次 REST 接口提前收尾；用字节偏移量去重，不会重复追加。

import { el, badge, bus } from './util.js';
import { api, openJobStream } from './api.js';

const ST = {
  queued: ['排队中', ''],
  running: ['运行中', 'accent is-live'],
  done: ['完成', 'good'],
  failed: ['失败', 'bad'],
};
const enc = new TextEncoder();

export function jobConsole() {
  const title = el('span', { class: 'console-title' });
  const status = el('span', { class: 'console-status' });
  const head = el('div', { class: 'console-head' }, [title, status]);
  const pre = el('pre', { class: 'console-body', tabindex: '0' });
  const root = el('div', { class: 'console', hidden: true }, [head, pre]);
  let closeStream = null;
  let probeTimer = null;

  function append(text) {
    pre.append(text);
    pre.scrollTop = pre.scrollHeight;
  }

  function showStatus(job) {
    const s = ST[job.status] || [job.status || '结束', ''];
    status.replaceChildren(badge(s[0], s[1]));
    if (job.error) append('\n错误：' + job.error + '\n');
  }

  /** 打开（或切换）某个任务的日志流。 */
  function open(id, jobTitle) {
    close();
    title.textContent = jobTitle ? `任务 #${id} · ${jobTitle}` : `任务 #${id}`;
    status.replaceChildren(badge('连接中…', 'accent is-live'));
    pre.textContent = '';
    let fresh = true; // 新连接（含重连重放）先清空再追加
    let byteOff = 0;
    let ended = false;
    const url = '/jobs/' + encodeURIComponent(id);

    probeTimer = setTimeout(async () => {
      probeTimer = null;
      if (ended) return;
      let r;
      try { r = await api(url + '?offset=' + byteOff); } catch { return; }
      if (ended) return;
      if (!r.done) return; // 还在运行：交给 SSE 的 end 事件
      ended = true;
      if (r.log && r.next > byteOff) { byteOff = r.next; append(r.log); }
      close();
      showStatus(r.job);
      bus.emit('job-finished', r.job);
    }, 1500);

    closeStream = openJobStream(id, {
      onChunk(text) {
        if (fresh) { pre.textContent = ''; fresh = false; byteOff = 0; }
        byteOff += enc.encode(text).length;
        append(text);
      },
      onReconnect() { fresh = true; byteOff = 0; },
      onEnd(job) {
        ended = true;
        close();
        showStatus(job);
        bus.emit('job-finished', job);
      },
    });
    root.hidden = false;
  }

  function close() {
    if (probeTimer) { clearTimeout(probeTimer); probeTimer = null; }
    if (closeStream) { closeStream(); closeStream = null; }
  }

  return { el: root, open, close };
}
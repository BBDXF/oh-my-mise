// 任务日志控制台组件：把 SSE 流追加进 <pre>，并显示任务真实状态。
// 打开前已知任务（来自 POST 响应或任务列表）时立即显示其状态，不先显示「连接中…」；
// 任务在订阅前已结束时，SSE 的 end 事件最多要等 15s（服务端 keepalive 周期）才发出，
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
  let stopActive = null;

  function append(text) {
    pre.append(text);
    pre.scrollTop = pre.scrollHeight;
  }

  /**
   * 打开（或切换）某个任务的日志流。
   * initialJob 可省略；传入时用它的 status/error 立即显示准确状态。
   */
  function open(id, jobTitle, initialJob) {
    close();
    title.textContent = jobTitle ? `任务 #${id} · ${jobTitle}` : `任务 #${id}`;
    pre.textContent = '';

    let active = true;
    let statusCode = initialJob?.status || 'connecting';
    let reconnecting = false;
    let fresh = true; // 新连接（含重连重放）先清空再追加
    let byteOff = 0;
    let ended = false;
    let probeTimer = null;
    let closeStream = null;
    const url = '/jobs/' + encodeURIComponent(id);

    function renderStatus() {
      if (!active) return;
      if (reconnecting) {
        status.replaceChildren(badge('重连中…', 'warn'));
        return;
      }
      const s = ST[statusCode] || (statusCode === 'connecting' ? ['连接中…', 'accent is-live'] : [statusCode || '结束', '']);
      status.replaceChildren(badge(s[0], s[1]));
    }

    function stop() {
      active = false;
      if (probeTimer) { clearTimeout(probeTimer); probeTimer = null; }
      if (closeStream) { closeStream(); closeStream = null; }
      if (stopActive === stop) stopActive = null;
    }

    function finish(job) {
      if (!active || ended) return;
      ended = true;
      reconnecting = false;
      statusCode = job?.status || 'done';
      renderStatus();
      if (job?.error) append('\n错误：' + job.error + '\n');
      stop();
      bus.emit('job-finished', job || {});
    }

    renderStatus();

    probeTimer = setTimeout(async () => {
      probeTimer = null;
      if (!active || ended) return;
      let r;
      try { r = await api(url + '?offset=' + byteOff); } catch { return; }
      if (!active || ended) return;
      if (!r.done) {
        if (r.job?.status && r.job.status !== statusCode) {
          statusCode = r.job.status;
          renderStatus();
        }
        return; // 还在运行：交给 SSE 的 end 事件
      }
      if (r.log && r.next > byteOff) { byteOff = r.next; append(r.log); }
      finish(r.job || { status: 'done' });
    }, 1500);

    closeStream = openJobStream(id, {
      onOpen() {
        if (!active || ended) return;
        reconnecting = false;
        renderStatus();
      },
      onChunk(text) {
        if (!active || ended) return;
        if (fresh) { pre.textContent = ''; fresh = false; byteOff = 0; }
        byteOff += enc.encode(text).length;
        if (statusCode === 'connecting' || statusCode === 'queued' || reconnecting) {
          statusCode = 'running';
          reconnecting = false;
          renderStatus();
        }
        append(text);
      },
      onReconnect() {
        if (!active || ended) return;
        fresh = true;
        byteOff = 0;
        reconnecting = true;
        renderStatus();
      },
      onEnd(job) {
        finish(job);
      },
    });
    stopActive = stop;
    root.hidden = false;
  }

  function close() {
    if (stopActive) { stopActive(); stopActive = null; }
  }

  return { el: root, open, close };
}

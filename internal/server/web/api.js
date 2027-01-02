// fetch 封装：JSON 收发、变更请求带 X-OMM + Content-Type、401 触发登录横幅、任务日志 SSE。

let onUnauthorized = () => {};

/** 注册 401 回调（app.js 用来显示横幅）。 */
export function setAuthHandler(fn) { onUnauthorized = fn; }

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

/**
 * api('/search?q=x') / api('/install', {method:'POST', body:{...}})
 * 出错抛 ApiError（message 取自服务端的 {error}）。
 */
export async function api(path, { method = 'GET', body } = {}) {
  const init = { method, headers: {} };
  if (body !== undefined) {
    init.headers['Content-Type'] = 'application/json';
    init.headers['X-OMM'] = '1';
    init.body = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch('/api' + path, init);
  } catch {
    throw new ApiError('无法连接服务器（网络错误）', 0);
  }
  if (res.status === 401) {
    onUnauthorized();
    throw new ApiError('未登录：请使用 omm daemon status 显示的链接打开', 401);
  }
  const text = await res.text();
  let data = null;
  if (text) { try { data = JSON.parse(text); } catch { data = text; } }
  if (!res.ok) throw new ApiError((data && data.error) || `HTTP ${res.status}`, res.status);
  return data;
}

/**
 * 订阅任务日志。data: 行是 JSON 编码的日志文本片段；event: end 携带最终 job。
 * 服务端断开后 EventSource 会重连并从 0 重放，调用方应在 onReconnect 后重置缓冲。
 * 返回关闭函数。
 */
export function openJobStream(id, handlers) {
  const es = new EventSource('/api/jobs/' + encodeURIComponent(id) + '/events');
  es.onopen = () => { handlers.onOpen?.(); };
  es.onmessage = (e) => {
    let chunk;
    try { chunk = JSON.parse(e.data); } catch { chunk = e.data; }
    handlers.onChunk(typeof chunk === 'string' ? chunk : String(chunk));
  };
  es.addEventListener('end', (e) => {
    es.close();
    let job = {};
    try { job = JSON.parse(e.data); } catch { /* 用空 job */ }
    handlers.onEnd(job);
  });
  es.onerror = () => { handlers.onReconnect?.(); };
  return () => es.close();
}
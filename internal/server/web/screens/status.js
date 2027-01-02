// 屏幕 4：状态与网络。缓存表（单项/全部刷新、清除）、Scoop 桶管理、镜像与 hosts 开关、探测、可用镜像列表。

import { el, badge, table, fmtBytes, fmtTime, bus, confirmDialog } from '../util.js';
import { api } from '../api.js';
import { jobConsole } from '../console.js';

const body = document.getElementById('status-body');
const refreshBtn = document.getElementById('status-refresh');

const con = jobConsole();

const CACHE_STATE = { fresh: ['新鲜', 'good'], stale: ['已过期', 'warn'], missing: ['缺失', ''] };

let data = null;
let errorText = '';
let busy = false; // 有刷新/网络/桶请求在提交时禁用按钮
let buckets = null; // /api/buckets：{enabled, available}

async function load() {
  refreshBtn.disabled = true;
  try {
    data = await api('/status');
    errorText = '';
    render();
  } catch (e) {
    errorText = e.message;
    if (!data) body.replaceChildren(el('p', { class: 'state state-error', text: '加载失败：' + e.message }));
    else render();
  } finally {
    refreshBtn.disabled = false;
  }
}

function render() {
  const s = data;
  if (!s) return; // 桶列表先于状态到达时只等状态
  body.replaceChildren();
  if (errorText) body.append(el('p', { class: 'state state-error', text: errorText }));
  body.append(cachePanel(s), bucketsPanel(), netPanel(s), scoopPanel(s), con.el);
}

/* ---------- 缓存 ---------- */

function cachePanel(s) {
  const head = el('div', { class: 'panel-head' }, [
    el('h3', {}, ['缓存', el('span', { class: 'head-note', text: 'TTL ' + (s.ttl || '0') })]),
    el('span', { class: 'spacer' }),
    el('button', { type: 'button', class: 'btn btn-small', text: '刷新全部', disabled: busy,
      onclick: () => update([]) }),
    el('button', { type: 'button', class: 'btn btn-small', text: '清除全部', disabled: busy,
      onclick: () => confirmDialog('清除全部缓存',
        el('p', { style: 'margin:0' }, ['清除全部缓存，下次搜索会重新下载。']), '清除',
        () => clean([])) }),
  ]);
  const tbl = table([
    { label: '项目', cell: c => el('span', { class: 'mono', text: c.item }) },
    { label: '启用', cell: c => c.enabled ? badge('是', '') : badge('否', '') },
    { label: '状态', cell: c => {
        const st = CACHE_STATE[c.state] || [c.state, ''];
        return badge(st[0], st[1]);
      } },
    { label: '更新时间', cell: c => c.updated ? fmtTime(c.updated) : '—' },
    { label: '大小', cell: c => fmtBytes(c.size) },
    { label: '', cls: 'td-actions', cell: c => el('span', { class: 'badge-row' }, [
        el('button', { type: 'button', class: 'btn btn-small', text: '刷新', disabled: busy,
          onclick: () => update([c.item]) }),
        el('button', { type: 'button', class: 'btn btn-small', text: '清除', disabled: busy,
          onclick: () => confirmDialog('清除缓存',
            el('p', { style: 'margin:0' }, ['清除 ', el('span', { class: 'mono', text: c.item }),
              ' 缓存，下次搜索会重新下载。']), '清除', () => clean([c.item])) }),
      ]) },
  ], s.caches || []);
  return el('div', { class: 'panel' }, [head, el('div', { class: 'table-wrap' }, [tbl])]);
}

async function clean(items) {
  if (busy) return;
  busy = true;
  render();
  try {
    await api('/cache/clean', { method: 'POST', body: { items } });
    await load(); // 重新拉取缓存状态
  } catch (e) {
    errorText = e.message;
  } finally {
    busy = false;
    render();
  }
}

async function update(items) {
  if (busy) return;
  busy = true;
  render();
  try {
    const job = await api('/update', { method: 'POST', body: { items } });
    bus.emit('job-started', job);
    con.open(job.id, items.length ? '刷新缓存：' + items.join('、') : '刷新全部缓存', job);
    con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  } catch (e) {
    errorText = e.message;
    render();
  } finally {
    busy = false;
    render();
  }
}

/* ---------- Scoop 桶 ---------- */

async function loadBuckets() {
  try {
    buckets = await api('/buckets');
  } catch (e) {
    buckets = { error: e.message, enabled: [], available: {} };
  }
  render();
}

function bucketsPanel() {
  const head = el('div', { class: 'panel-head' }, [el('h3', {}, ['Scoop 桶'])]);
  if (!buckets) return el('div', { class: 'panel' }, [head,
    el('p', { class: 'net-note', text: '读取桶列表…' })]);
  if (buckets.error) return el('div', { class: 'panel' }, [head,
    el('p', { class: 'state state-error', style: 'padding:11px 16px', text: buckets.error })]);
  const enabled = buckets.enabled || [];
  const parts = [head];
  parts.push(enabled.length ? el('div', { class: 'table-wrap' }, [table([
    { label: '名称', cell: b => el('span', { class: 'mono', text: b.name }) },
    { label: '仓库', cell: b => el('span', { class: 'path-cell mono', text: b.repo || '—', title: b.repo || '' }) },
    { label: '清单数', cell: b => String(b.manifests) },
    { label: '来源', cell: b => b.known ? badge('官方', 'good') : badge('自定义', '') },
    { label: '', cls: 'td-actions', cell: b => el('button', { type: 'button', class: 'btn btn-small',
        text: '移除', disabled: busy, onclick: () => confirmDialog('移除桶',
          el('p', { style: 'margin:0' }, ['移除 ', el('span', { class: 'mono', text: b.name }),
            '，本地文件与缓存会一并删除，索引随之重建。']), '移除',
          () => bucketAction({ action: 'rm', name: b.name })) }) },
  ], enabled)]) : el('p', { class: 'net-note', text: '还没有启用的桶。' }));
  const avail = Object.keys(buckets.available || {}).sort();
  if (avail.length) {
    const sel = el('select', { class: 'select' }, avail.map(n => el('option', { value: n, text: n })));
    const add = el('button', { type: 'button', class: 'btn btn-small', text: '启用', disabled: busy });
    add.addEventListener('click', () => bucketAction({ action: 'add', name: sel.value }));
    parts.push(el('div', { class: 'bucket-row' }, [
      el('span', { class: 'hint', text: '已知桶' }), sel, add,
    ]));
  }
  const cname = el('input', { class: 'version-input', placeholder: '桶名', spellcheck: 'false', autocomplete: 'off' });
  const repo = el('input', { class: 'version-input', placeholder: 'owner/repo', spellcheck: 'false', autocomplete: 'off' });
  const cadd = el('button', { type: 'button', class: 'btn btn-small', text: '添加自定义桶', disabled: busy });
  cadd.addEventListener('click', () => {
    const n = cname.value.trim();
    if (n) bucketAction({ action: 'add', name: n, repo: repo.value.trim() });
  });
  parts.push(el('div', { class: 'bucket-row' }, [cname, repo, cadd]));
  return el('div', { class: 'panel' }, parts);
}

async function bucketAction(req) {
  if (busy) return;
  busy = true;
  render();
  try {
    if (req.action === 'rm') {
      await api('/buckets', { method: 'POST', body: req });
      await loadBuckets();
    } else {
      const job = await api('/buckets', { method: 'POST', body: req });
      bus.emit('job-started', job);
      con.open(job.id, 'add bucket ' + req.name, job);
      con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }
  } catch (e) {
    errorText = e.message;
  } finally {
    busy = false;
    render();
  }
}

/* ---------- 网络 ---------- */

function netPanel(s) {
  const net = s.net || {};
  const env = net.env_proxy || {};
  const mirrors = net.active_mirrors || [];
  const hosts = net.hosts || [];
  const applied = net.applied_mirror || '';
  const route = net.applied_route || (applied ? 'mirror' : 'none');
  const effective = net.effective_mirror || '';
  const gatewayApplied = route === 'gateway';
  const directApplied = route === 'mirror';
  const proxyURL = net.proxy_url || ('http://' + (net.proxy_listen || ''));
  const upstreamEff = net.upstream_effective || '';
  const upstreamSource = net.upstream_source || '';
  const upstreamLabel = upstreamSource === 'config' ? '配置 net.upstream_proxy'
    : upstreamSource.startsWith('env:') ? '继承环境 ' + upstreamSource.slice(4)
      : upstreamSource === 'config-invalid' ? '配置无效'
        : '未设置';
  const envList = [
    ['HTTP_PROXY', env.http],
    ['HTTPS_PROXY', env.https],
    ['ALL_PROXY', env.all],
  ].filter(([, v]) => v);

  let mirrorState;
  if (!net.mirrors) {
    mirrorState = [badge('已关闭', ''), el('span', { class: 'net-status-text',
      text: net.hosts_ip ? '未启用镜像回退；GitHub 仍经本地网关（上游 > hosts）' : 'mise 直接访问 GitHub' })];
  } else if (gatewayApplied) {
    mirrorState = effective
      ? [badge('已启用 · 网关回退', 'good'), el('span', { class: 'net-status-text' }, [
          '健康镜像 ', el('code', { class: 'mono', text: effective }), '（最后由网关回退）',
        ])]
      : [badge('已启用 · 暂无可用镜像', 'warn'),
         el('span', { class: 'net-status-text', text: '本地网关仍会先走上游/hosts；暂无镜像回退' })];
  } else if (directApplied) {
    mirrorState = [badge('已启用', 'good'), el('span', { class: 'net-status-text' }, [
      '当前使用 ', el('code', { class: 'mono', text: applied }),
    ])];
  } else if (effective) {
    mirrorState = [badge('已启用 · 尚未应用', 'warn'),
      el('span', { class: 'net-status-text', text: '候选 ' + effective + '，请点击「探测镜像」或刷新 mirrors 缓存' })];
  } else {
    mirrorState = [badge('已启用 · 暂无可用镜像', 'warn'),
      el('span', { class: 'net-status-text', text: '点击「探测镜像」开始测速' })];
  }

  const hostState = !net.hosts_ip
    ? [badge('已关闭', ''), el('span', { class: 'net-status-text', text: 'mise 不会注入本地代理；GitHub 走镜像改写或直连' })]
    : net.proxy_running
      ? [badge('运行中', 'good'), el('span', { class: 'net-status-text' }, [
          el('code', { class: 'mono', text: proxyURL }),
          ` · ${net.hosts_count || 0} 条 hosts`,
          upstreamEff ? ` · 上游 ${upstreamEff}` : ' · 无上游直连',
        ])]
      : [badge('已启用 · 代理未运行', 'warn'),
         el('span', { class: 'net-status-text', text: '未检测到监听 ' + (net.proxy_listen || '') })];

  const parts = [
    el('div', { class: 'panel-head' }, [
      el('h3', {}, ['网络']),
      el('span', { class: 'spacer' }),
      el('button', { type: 'button', class: 'btn btn-small', text: '探测镜像', disabled: busy,
        onclick: () => netAction('probe', 'mirrors') }),
    ]),
    netRow('GitHub 镜像加速',
      '通过 mise url_replacements 改写 GitHub 前缀。启用 hosts_ip 时镜像作为本地网关的最后一级回退（上游 > hosts > 镜像）；关闭时直接改写为首选镜像。',
      net.mirrors, 'mirrors', mirrorState),
    netRow('hosts_ip 本地网关',
      '固定优先级：上游代理 > hosts IP 直连 > GitHub 镜像。hosts IP 失败会自动回退镜像；mise 的 HTTP/HTTPS/ALL_PROXY 统一指向本地网关。',
      net.hosts_ip, 'hosts', hostState),
  ];

  const warnings = [];
  if (net.hosts_ip && net.proxy_running && upstreamSource === 'config-invalid') {
    warnings.push('net.upstream_proxy 不是有效的代理 URL，本地网关当前不会使用该上游配置。');
  }
  if (net.hosts_ip && !net.proxy_running) {
    warnings.push('hosts_ip 已启用但本地网关未监听 ' + (net.proxy_listen || '')
      + '；mise 的 GitHub 请求会指向本地网关而失败。请启动守护进程或运行 omm net proxy。');
  }
  if (net.hosts_ip && route !== 'gateway') {
    warnings.push('hosts_ip 已启用，但 mise 配置尚未写入本地网关路由；请重新应用网络配置或点击「探测镜像」。');
  }
  if (!net.hosts_ip && route === 'gateway') {
    warnings.push('mise 配置仍写入旧的本地网关路由，但 hosts_ip 已关闭；请重新应用网络配置。');
  }
  if (net.mirrors && directApplied && effective && applied !== effective) {
    warnings.push('候选首选已变为 ' + effective + '，但 mise 仍在使用已写入的 ' + applied + '；重新「探测镜像」后切换。');
  }
  if (net.mirrors && route === 'none' && effective) {
    warnings.push('已有健康镜像但尚未写入 mise 配置，请点击「探测镜像」或刷新 mirrors 缓存。');
  }
  if (warnings.length) {
    parts.push(el('div', { class: 'net-warn' }, warnings.map(w => el('div', {}, ['⚠ ' + w]))));
  }

  /* ----- 当前使用情况 ----- */
  const kv = (label, nodes, mono) => el('div', { class: 'net-kv' }, [
    el('div', { class: 'net-k', text: label }),
    el('div', { class: 'net-v' + (mono ? ' mono' : '') }, [].concat(nodes)),
  ]);
  const chips = (list) => el('span', { class: 'net-chips' },
    (list || []).map(p => el('code', { class: 'net-chip', text: p })));

  const routeDetail = !net.mirrors && !net.hosts_ip
    ? '未应用（GitHub 直连）'
    : gatewayApplied
      ? ['本地网关 ', el('code', { class: 'mono', text: net.gateway_base || (proxyURL + '/__omm/github/') }),
         ' → 上游代理 > hosts IP > GitHub 镜像']
      : directApplied
        ? ['直接镜像 ', el('code', { class: 'mono', text: applied }), '；改写前缀：', chips(net.rewrite_prefixes)]
        : '未应用（GitHub 直连）';

  let proxyDetail;
  if (net.hosts_ip && net.mise_https_proxy) {
    proxyDetail = [
      chips([
        'HTTP_PROXY=' + (net.mise_http_proxy || net.mise_https_proxy),
        'HTTPS_PROXY=' + net.mise_https_proxy,
        'ALL_PROXY=' + (net.mise_all_proxy || net.mise_https_proxy),
      ]),
      '（hosts_ip 统一注入，已清理继承的代理变量）',
    ];
  } else if (net.mise_https_proxy) {
    proxyDetail = [el('code', { class: 'mono', text: 'HTTPS_PROXY=' + net.mise_https_proxy }), '（继承自环境）'];
  } else {
    proxyDetail = '未设置（直连）';
  }

  const envDetail = envList.length
    ? el('span', { class: 'net-chips' }, envList.map(([k, v]) =>
        el('code', { class: 'net-chip', text: k + '=' + v })))
    : '未检测到';

  const confExists = route !== 'none';
  const sections = [
    el('div', { class: 'net-section-title', text: '当前使用情况' }),
    el('div', { class: 'net-grid' }, [
      kv('mise 下载路由', routeDetail),
      kv('mise 代理环境', proxyDetail),
      kv('上游代理', upstreamEff
        ? [el('code', { class: 'mono', text: upstreamEff }), ' ', badge(upstreamLabel, upstreamSource === 'config' ? 'good' : '')]
        : (upstreamSource === 'config-invalid' ? badge('配置无效', 'warn') : '未设置（本地网关直连）')),
      kv('守护进程环境代理', envDetail),
      kv('NO_PROXY', net.hosts_ip ? (net.mise_no_proxy || '—') : (env.no || '—'), true),
      kv('mise 写入文件', [
        el('code', { class: 'mono', text: net.mise_conf_path || '—' }),
        ' ', confExists ? badge(route === 'gateway' ? '网关路由' : '镜像路由', 'good') : badge('未写入', ''),
      ]),
      kv('hosts 数据', net.hosts_count
        ? `${net.hosts_count} 条` + (net.hosts_updated ? ' · 更新于 ' + fmtTime(net.hosts_updated) : '')
        : '暂无（0 条）'),
      kv('hosts 来源', net.hosts_source || '—', true),
    ]),
  ];
  parts.push(el('div', { class: 'net-section' }, sections));

  /* ----- 镜像节点 ----- */
  if (net.mirrors) {
    const mirrorParts = [
      el('div', { class: 'net-section-head' }, [
        el('h4', {}, ['健康镜像']),
        el('span', { class: 'hint', text:
          `共探测 ${net.mirror_total || 0} 个候选，${net.mirror_ok || 0} 个可用，当前保留 ${mirrors.length} 个`
          + (net.mirror_probed_at ? ' · 探测于 ' + fmtTime(net.mirror_probed_at) : '') }),
      ]),
    ];
    if (mirrors.length) {
      mirrorParts.push(el('div', { class: 'table-wrap' }, [table([
        { label: '使用情况', cell: m => {
            if (directApplied && applied && m.url === applied) return badge('当前使用', 'good');
            if (m.url === effective) {
              return gatewayApplied ? badge('回退首选', 'good')
                : badge('首选', directApplied ? '' : 'warn');
            }
            return badge(gatewayApplied ? '回退备用' : '备用', '');
          } },
        { label: '节点', cell: m => el('span', { class: 'mono', text: m.url }) },
        { label: '延迟', cell: m => m.latency_ms ? m.latency_ms + ' ms' : '—' },
        { label: '来源', cell: m => m.source === 'manual' ? '手动' : '镜像列表' },
        { label: '状态', cell: m => el('span', { class: 'badge-row' }, [
            m.verified ? badge('内容已校验', 'good') : null,
            m.release_ok ? badge('Release 可用', 'good') : badge('未验证', ''),
          ]) },
      ], mirrors)]));
      mirrorParts.push(el('p', { class: 'net-note',
        text: gatewayApplied
          ? 'GitHub 下载先经本地网关按 上游代理 > hosts IP > 镜像 的顺序尝试；hosts 失败会自动回退到下面的健康镜像（按顺序尝试）。'
          : '未启用 hosts_ip 时，mise 的 url_replacements 直接写入第一个健康镜像，其余仅作为重新探测时候选；节点失效后重新探测会按延迟切换。' }));
    } else {
      mirrorParts.push(el('p', { class: 'net-note', text: gatewayApplied
        ? '还没有可用镜像；本地网关仍可经上游代理或 hosts IP 工作，但 hosts 失败时没有镜像回退。点击「探测镜像」开始测速。'
        : '还没有可用镜像，点击「探测镜像」开始测速。' }));
    }
    if (net.attribution) {
      mirrorParts.push(el('p', { class: 'net-note hint', text: '镜像列表来源：' + net.attribution }));
    }
    parts.push(el('div', { class: 'net-section' }, mirrorParts));
  }

  /* ----- hosts 详情 ----- */
  if (net.hosts_ip || hosts.length) {
    const hostParts = [
      el('div', { class: 'net-section-head' }, [
        el('h4', {}, ['hosts 覆盖']),
        el('span', { class: 'hint', text:
          `${hosts.length} 条` + (net.hosts_updated ? ' · 更新于 ' + fmtTime(net.hosts_updated) : '')
          + (net.hosts_ip ? '' : ' · hosts_ip 已关闭') }),
      ]),
      el('p', { class: 'net-section-desc',
        text: '本地网关按 上游代理 > hosts IP 直连 > GitHub 镜像 的顺序访问；hosts IP 失败时会回退镜像。以下域名会使用 hosts 列表中的 IP（按顺序尝试）。' }),
      el('details', { class: 'hosts-details' }, [
        el('summary', {}, [`查看 hosts 列表（${hosts.length} 条）`]),
        hosts.length
          ? el('div', { class: 'table-wrap hosts-table' }, [table([
              { label: '域名', cell: h => el('span', { class: 'mono', text: h.host }) },
              { label: 'IP', cell: h => el('span', { class: 'mono', text: (h.ips || []).join(', ') }) },
            ], hosts)])
          : el('p', { class: 'net-note', text: '尚未加载 hosts 列表。' }),
      ]),
    ];
    parts.push(el('div', { class: 'net-section' }, hostParts));
  }

  parts.push(el('p', { class: 'net-note',
    text: '网络优先级固定为：本地代理/上游代理 > hosts IP > GitHub 镜像。镜像与 hosts 默认关闭；以上状态以实际写入配置与监听结果为准。' }));
  return el('div', { class: 'panel' }, parts);
}

function netRow(name, desc, on, what, statusNodes = []) {
  const sw = el('button', { type: 'button', class: 'switch', role: 'switch',
    'aria-checked': String(!!on), 'aria-label': name });
  sw.addEventListener('click', async () => {
    if (sw.disabled) return;
    sw.disabled = true;
    const target = !(sw.getAttribute('aria-checked') === 'true');
    try { await netAction(target ? 'enable' : 'disable', what); }
    finally { sw.disabled = false; }
  });
  return el('div', { class: 'net-row' }, [
    el('div', { class: 'net-text' }, [
      el('div', { class: 'net-name', text: name }),
      statusNodes.length ? el('div', { class: 'net-status' }, statusNodes) : null,
      el('div', { class: 'net-desc', text: desc }),
    ]),
    sw,
  ]);
}

async function netAction(action, what) {
  if (busy) return;
  busy = true;
  render();
  const label = what + ' · ' + (action === 'probe' ? '探测镜像' : action === 'enable' ? '启用' : '停用');
  try {
    const job = await api('/net/' + action, { method: 'POST', body: { what } });
    bus.emit('job-started', job);
    con.open(job.id, label, job);
    con.el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    if (action !== 'probe') await load(); // 配置已同步保存，拉新状态
  } catch (e) {
    errorText = e.message;
  } finally {
    busy = false;
    render();
  }
}

/* ---------- Scoop ---------- */

function scoopPanel(s) {
  const sc = s.scoop || {};
  return el('div', { class: 'panel' }, [
    el('div', { class: 'panel-head' }, [el('h3', {}, ['Scoop'])]),
    el('div', { class: 'net-row' }, [
      el('div', { class: 'net-text' }, [
        el('div', { class: 'net-name',
          text: (sc.enabled ? '已启用' : '未启用') + ' · hooks ' + (sc.hooks ? '开' : '关') }),
        el('div', { class: 'net-desc', text: 'buckets：' + ((sc.buckets || []).join('、') || '—') }),
      ]),
    ]),
  ]);
}

refreshBtn.addEventListener('click', () => load());
bus.on('job-finished', (job) => {
  if (job.kind === 'update' || job.kind === 'net') load();
  if (job.kind === 'bucket') loadBuckets();
});

export default {
  activate() { load(); if (!buckets) loadBuckets(); },
};
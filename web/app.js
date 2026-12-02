/* 营销活动任务看板 —— 原生 HTML/JavaScript，无框架、无构建。
 * 所有业务规则（依赖、延期传播、锁定、补偿）都在 Go 标准库服务端实现，
 * 本文件只负责调用 JSON API 并渲染。 */
'use strict';

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

function fmtTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

function hexAlpha(hex, alpha) {
  const h = String(hex || '#667085').replace('#', '');
  if (h.length !== 6) return `rgba(102,112,133,${alpha})`;
  const r = parseInt(h.slice(0, 2), 16), g = parseInt(h.slice(2, 4), 16), b = parseInt(h.slice(4, 6), 16);
  return `rgba(${r},${g},${b},${alpha})`;
}

const STATUS_LABEL = { todo: '待开始', doing: '进行中', done: '已完成', failed: '执行失败', blocked: '已阻塞' };
const STAGE_COLOR = {
  audience: '#7048e8', creative: '#e64980', approval: '#1971c2', send: '#e8590c', check: '#0f9d6e',
};
const STAGE_LABEL = { audience: '数据', creative: '素材', approval: '审批', send: '发送', check: '检查' };

const state = {
  goals: [],
  channels: [],
  campaigns: [],
  currentId: null,
  campaign: null,
  comps: [],
  locks: [],
  faults: {},
  tab: 'board',
  delayTarget: null,
  actor: '看板负责人',
};

async function api(path, options = {}) {
  const opts = { method: options.method || 'GET', headers: {}, ...options };
  if (opts.body !== undefined && typeof opts.body !== 'string') {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(opts.body);
  }
  const res = await fetch(path, opts);
  let data = null;
  try { data = await res.json(); } catch (_) { /* 非 JSON 响应 */ }
  if (!res.ok) {
    const message = data?.error?.message || `请求失败（HTTP ${res.status}）`;
    const err = new Error(message);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

function toast(message, kind = 'info', timeout = 3600) {
  const host = $('#toastHost');
  const el = document.createElement('div');
  el.className = `toast ${kind}`;
  el.textContent = message;
  host.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .25s'; }, timeout);
  setTimeout(() => el.remove(), timeout + 300);
}

async function boot() {
  bindStaticEvents();
  setDefaultDates();
  try {
    const [meta, health] = await Promise.all([
      Promise.all([api('/api/mock/goals'), api('/api/mock/channels')]),
      api('/api/health'),
    ]);
    state.goals = meta[0].goals || [];
    state.channels = meta[1].channels || [];
    state.faults = health.faults || {};
    renderMetaForms();
    setHealth(true, '服务正常');
    if (health.dataDir) $('#dataDirHint').textContent = `服务端数据目录：${health.dataDir}`;
  } catch (err) {
    setHealth(false, '服务连接失败');
    toast(`初始化失败：${err.message}`, 'err', 6000);
  }
  await reloadAll();
  setInterval(refreshHealth, 20000);
}

function setHealth(ok, text) {
  const dot = $('#healthDot');
  dot.classList.toggle('ok', !!ok);
  dot.classList.toggle('bad', ok === false);
  $('#healthText').textContent = text;
}

async function refreshHealth() {
  try {
    const h = await api('/api/health');
    state.faults = h.faults || {};
    renderFaultState();
    setHealth(true, '服务正常');
  } catch (_) {
    setHealth(false, '服务连接失败');
  }
}

function setDefaultDates() {
  const fmt = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const start = new Date(); start.setDate(start.getDate() + 2);
  const end = new Date(); end.setDate(end.getDate() + 12);
  $('#startDate').value = fmt(start);
  $('#endDate').value = fmt(end);
}

function renderMetaForms() {
  $('#goalSelect').innerHTML = state.goals.map((g) =>
    `<option value="${esc(g.id)}" title="${esc(g.desc)}">${esc(g.label)} · ${esc(g.desc)}</option>`).join('');

  const prechecked = new Set(['sms', 'wechat']);
  $('#channelChecks').innerHTML = state.channels.map((ch) => `
    <div class="channel-opt ${prechecked.has(ch.id) ? 'checked' : ''}" data-channel="${esc(ch.id)}">
      <input type="checkbox" name="channels" value="${esc(ch.id)}" ${prechecked.has(ch.id) ? 'checked' : ''}>
      <span class="channel-dot" style="background:${esc(ch.color)}"></span>
      <span>${esc(ch.name)}</span>
    </div>`).join('');

  $('#faultChannel').innerHTML =
    `<option value="*">全部渠道</option>` +
    state.channels.map((ch) => `<option value="${esc(ch.id)}">${esc(ch.name)}</option>`).join('');
  renderFaultState();

  $$('#channelChecks .channel-opt').forEach((opt) => {
    const box = $('input', opt);
    opt.addEventListener('click', (e) => {
      if (e.target === box) return;
      box.checked = !box.checked;
      opt.classList.toggle('checked', box.checked);
    });
    box.addEventListener('change', () => opt.classList.toggle('checked', box.checked));
  });
}

function renderFaultState() {
  const keys = Object.keys(state.faults).filter((k) => state.faults[k]);
  $('#faultState').textContent = keys.length ? `待触发故障：${keys.map((k) => k === '*' ? '全部' : channelName(k)).join('、')}` : '';
  const selected = $('#faultChannel')?.value || '*';
  const onSelected = !!state.faults[selected];
  $('#faultToggle').textContent = onSelected ? '取消该渠道故障' : '注入下一次失败';
}

function channelName(id) {
  return state.channels.find((c) => c.id === id)?.name || id;
}

function bindStaticEvents() {
  $('#createForm').addEventListener('submit', handleCreateCampaign);
  $('#refreshBtn').addEventListener('click', () => reloadAll(true));
  $('#faultToggle').addEventListener('click', toggleFault);
  $$('#tabs .tab').forEach((tab) => tab.addEventListener('click', () => switchTab(tab.dataset.tab)));
  $('#delayCancel').addEventListener('click', closeDelayModal);
  $('#delayConfirm').addEventListener('click', confirmDelay);
  $('#delayModal').addEventListener('click', (e) => { if (e.target.id === 'delayModal') closeDelayModal(); });
  document.addEventListener('click', onDelegatedClick);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeDelayModal(); });
}

async function handleCreateCampaign(e) {
  e.preventDefault();
  const form = e.currentTarget;
  const fd = new FormData(form);
  const channels = $$('input[name="channels"]:checked', form).map((i) => i.value);
  if (channels.length === 0) { toast('请至少选择一个投放渠道', 'err'); return; }
  const payload = {
    name: fd.get('name') || '',
    goal: fd.get('goal'),
    channels,
    startDate: fd.get('startDate'),
    endDate: fd.get('endDate'),
    owner: fd.get('owner') || '',
  };
  const btn = $('button[type="submit"]', form);
  btn.disabled = true;
  try {
    const data = await api('/api/campaigns', { method: 'POST', body: payload });
    toast(`活动「${data.campaign.name}」已生成 ${data.campaign.tasks.length} 个任务`, 'ok');
    await reloadAll();
    state.currentId = data.campaign.id;
    state.campaign = data.campaign;
    renderAll();
    switchTab('board');
    window.scrollTo({ top: 0, behavior: 'smooth' });
  } catch (err) {
    toast(err.message, 'err', 5000);
  } finally {
    btn.disabled = false;
  }
}

async function toggleFault() {
  const channel = $('#faultChannel').value;
  const willOn = !state.faults[channel];
  try {
    const data = await api('/api/mock/fault', { method: 'POST', body: { channel, on: willOn } });
    state.faults = data.faults || {};
    renderFaultState();
    toast(willOn ? `已注入故障：${channel === '*' ? '全部渠道' : channelName(channel)} 下一次发送将失败` : '已取消故障注入', willOn ? 'info' : 'ok');
  } catch (err) {
    toast(err.message, 'err');
  }
}

function switchTab(tab) {
  state.tab = tab;
  $$('#tabs .tab').forEach((t) => t.classList.toggle('active', t.dataset.tab === tab));
  $$('.tab-panel').forEach((p) => p.classList.toggle('active', p.id === `tab-${tab}`));
}

async function reloadAll(showToast = false) {
  try {
    const [campData, compData, lockData] = await Promise.all([
      api('/api/campaigns'), api('/api/compensations'), api('/api/locks'),
    ]);
    state.campaigns = campData.campaigns || [];
    state.comps = compData.points || [];
    state.locks = lockData.records || [];
    if (!state.currentId || !state.campaigns.some((c) => c.id === state.currentId)) {
      state.currentId = state.campaigns[0]?.id || null;
    }
    state.campaign = state.campaigns.find((c) => c.id === state.currentId) || null;
    renderAll();
    if (showToast) toast('看板已刷新', 'ok', 1800);
  } catch (err) {
    toast(`加载看板数据失败：${err.message}`, 'err', 5000);
  }
}

function applyCampaign(campaign) {
  state.campaign = campaign;
  const idx = state.campaigns.findIndex((c) => c.id === campaign.id);
  if (idx >= 0) state.campaigns[idx] = campaign;
  else state.campaigns.unshift(campaign);
  renderAll();
  refreshBadges();
}

function renderAll() {
  renderCampaignBar();
  renderBoard();
  renderDeps();
  renderDelayEvents();
  renderCompensations();
  renderLocks();
  refreshBadges();
}

function refreshBadges() {
  $('#delayBadge').textContent = state.campaign?.delayEvents?.length || 0;
  $('#compBadge').textContent = state.comps.filter((p) => p.status === 'pending').length;
  $('#lockBadge').textContent = state.locks.length;
}

function renderCampaignBar() {
  const bar = $('#campaignBar');
  const c = state.campaign;
  if (!c) {
    bar.innerHTML = `<div class="empty" style="width:100%">还没有活动，请在左侧填写目标、渠道和日期并生成任务。</div>`;
    return;
  }
  const done = c.tasks.filter((t) => t.status === 'done').length;
  const pct = c.tasks.length ? Math.round((done / c.tasks.length) * 100) : 0;
  const channelChips = c.channels.map((id) => {
    const ch = state.channels.find((x) => x.id === id);
    const color = ch?.color || '#667085';
    return `<span class="chip ch"><span class="channel-dot" style="background:${esc(color)}"></span>${esc(ch?.name || id)}</span>`;
  }).join('');
  const options = state.campaigns.map((item) =>
    `<option value="${esc(item.id)}" ${item.id === c.id ? 'selected' : ''}>${esc(item.name)}</option>`).join('');
  const warning = (c.warnings || []).map((w) => `<div class="warn-line">⚠️ ${esc(w)}</div>`).join('');
  bar.innerHTML = `
    <select class="campaign-select" id="campaignSelect" aria-label="选择活动">${options}</select>
    <div>
      <div class="campaign-title">${esc(c.name)}
        <span class="chip goal">${esc(c.goalLabel)}</span>
        ${c.status === 'completed' ? '<span class="chip" style="background:var(--ok-soft);color:var(--ok);border-color:#bfe8d8">已完成</span>' : ''}
      </div>
      <div class="meta-chips" style="margin-top:6px">
        <span class="chip">🗓 ${esc(c.startDate)} ~ ${esc(c.endDate)}</span>
        <span class="chip">🧑‍💼 运营：${esc(c.owner)}</span>
        ${channelChips}
      </div>
    </div>
    <div class="progress-wrap">
      <div class="progress-label"><span>任务进度</span><span>${done}/${c.tasks.length} · ${pct}%</span></div>
      <div class="progress-track"><div class="progress-fill" style="width:${pct}%"></div></div>
    </div>
    <div class="bar-actions">
      <button class="btn btn-ghost dark btn-sm" data-act="goto-comp" type="button">查看补偿点 ${state.comps.filter((p) => p.status === 'pending').length}</button>
    </div>
    ${warning}`;
  $('#campaignSelect').addEventListener('change', (e) => {
    state.currentId = e.target.value;
    state.campaign = state.campaigns.find((c2) => c2.id === state.currentId) || null;
    renderAll();
  });
}

function taskIndex(c) {
  const map = {};
  (c?.tasks || []).forEach((t) => { map[t.id] = t; });
  return map;
}

function renderBoard() {
  const kanban = $('#kanban');
  const c = state.campaign;
  if (!c) { kanban.innerHTML = ''; return; }
  const idx = taskIndex(c);
  const ordered = [...c.tasks].sort((a, b) => a.seq - b.seq);
  const columns = [
    { key: 'todo', title: '待开始', match: (t) => t.status === 'todo' },
    { key: 'doing', title: '进行中', match: (t) => t.status === 'doing' },
    { key: 'done', title: '已完成', match: (t) => t.status === 'done' },
    { key: 'exception', title: '异常 / 待补偿', match: (t) => t.status === 'failed' || t.status === 'blocked' },
  ];
  kanban.innerHTML = columns.map((col) => {
    const items = ordered.filter(col.match);
    return `
      <div class="kanban-col" data-status="${col.key}">
        <div class="col-head">
          <span class="col-title"><span class="col-dot"></span>${col.title}</span>
          <span class="col-count">${items.length}</span>
        </div>
        <div class="col-cards">${items.map((t) => taskCardHTML(t, idx, ordered)).join('') || `<div class="empty" style="padding:18px 6px">暂无任务</div>`}</div>
      </div>`;
  }).join('');
}

function taskCardHTML(t, idx, ordered) {
  const color = STAGE_COLOR[t.kind] || '#667085';
  const ch = state.channels.find((x) => x.id === t.channel);
  const channelColor = ch?.color || '#667085';
  const pos = ordered.findIndex((x) => x.id === t.id);
  const depsMet = (t.deps || []).every((id) => idx[id]?.status === 'done');
  const blockerTitles = (t.deps || []).filter((id) => idx[id] && idx[id].status !== 'done').map((id) => idx[id].title);

  const depChips = (t.deps || []).length ? `
    <div class="dep-line"><span class="dep-arrow">依赖</span>
      ${t.deps.map((id) => {
        const d = idx[id];
        const cls = d?.status === 'done' ? 'ok' : d?.status === 'failed' ? 'bad' : '';
        return `<span class="dep-chip ${cls}" title="${esc(d?.team || '')}"><span class="dep-state"></span>${esc(d?.title || id)}</span>`;
      }).join('')}
    </div>` : `<div class="dep-line"><span class="dep-chip"><span class="dep-state" style="background:#c2c9d8"></span>无前置依赖（活动起点任务）</span></div>`;

  const delayBadge = t.shiftDays > 0
    ? `<span class="delay-badge" title="直接延期 ${t.ownDelayDays} 天，含上游传播共偏移 ${t.shiftDays} 天">⏱ +${t.shiftDays} 天</span>` : '';
  const lockTitle = t.lockInfo ? `${t.lockInfo.by}：${t.lockInfo.reason}（${fmtTime(t.lockInfo.at)}）` : '任务已锁定';

  return `
  <article class="task-card ${t.locked ? 'is-locked' : ''} ${t.status === 'failed' ? 'is-failed' : ''}"
           style="--stage-color:${color};--channel-color:${channelColor};--channel-soft:${hexAlpha(channelColor, 0.12)}"
           data-task="${esc(t.id)}">
    <div class="tc-head">
      <span class="tc-seq" title="全局执行顺序 #${t.seq}">#${t.seq}</span>
      <span class="tc-title">${esc(t.title)}</span>
      ${t.locked ? `<span class="lock-ico" title="${esc(lockTitle)}">🔒</span>` : ''}
    </div>
    <div class="tc-tags">
      <span class="tag tag-stage">${esc(STAGE_LABEL[t.kind] || t.stage)}</span>
      <span class="tag tag-team">${esc(t.team)}</span>
      ${t.channelName ? `<span class="tag tag-channel">● ${esc(t.channelName)}</span>` : ''}
    </div>
    <div class="tc-owner">
      <span class="avatar" style="background:linear-gradient(135deg,${color},#8b5cf6)">${esc((t.owner || '?').slice(0, 1))}</span>
      <span>负责人 <strong>${esc(t.owner)}</strong></span>
      <span style="margin-left:auto;color:var(--ink-3)">${STATUS_LABEL[t.status] || t.status}</span>
    </div>
    <div class="tc-dates">
      <span>🗓 ${esc(t.plannedStart)} ~ ${esc(t.plannedEnd)}</span>
      ${delayBadge}
    </div>
    ${depChips}
    ${t.lastError ? `<div class="tc-error">⚠️ ${esc(t.lastError)}</div>` : ''}
    ${t.result ? resultHTML(t) : ''}
    ${t.suggestion ? suggestionHTML(t.suggestion) : ''}
    <div class="tc-actions">
      <span class="order-group">
        <button class="icon-btn" data-act="move" data-dir="up" title="上移（调整顺序）" ${t.locked || pos <= 0 ? 'disabled' : ''}>↑</button>
        <button class="icon-btn" data-act="move" data-dir="down" title="下移（调整顺序）" ${t.locked || pos >= ordered.length - 1 ? 'disabled' : ''}>↓</button>
      </span>
      ${t.locked
        ? `<button class="btn btn-ghost dark btn-sm" data-act="unlock" title="${esc(lockTitle)}">🔓 解锁</button>`
        : `<button class="btn btn-ghost dark btn-sm" data-act="lock">🔒 锁定</button>`}
      <span class="spacer"></span>
      ${taskPrimaryActions(t, depsMet, blockerTitles)}
      <button class="btn btn-ghost dark btn-sm" data-act="delay" ${t.status === 'done' ? 'disabled' : ''}>⏱ 延期</button>
    </div>
  </article>`;
}

function taskPrimaryActions(t, depsMet, blockers) {
  const depTitle = blockers.length ? `前置未完成：${blockers.join('、')}` : '前置依赖已完成';
  if (t.status === 'done') return '';
  const completeBtn = `<button class="btn btn-success btn-sm" data-act="complete" ${depsMet ? '' : 'disabled'} title="${esc(depTitle)}">✓ 标记完成</button>`;
  if (t.kind === 'send') {
    const label = t.status === 'failed' ? '↻ 重试发送' : '📨 执行发送';
    return `<button class="btn btn-primary btn-sm" data-act="execute" ${depsMet ? '' : 'disabled'} title="${esc(depTitle)}">${label}</button>${completeBtn}`;
  }
  if (t.kind === 'creative') {
    return `<button class="btn btn-primary btn-sm" data-act="execute">✨ 生成素材</button>${completeBtn}`;
  }
  if (t.kind === 'approval') {
    return `<button class="btn btn-primary btn-sm" data-act="execute" ${depsMet ? '' : 'disabled'} title="${esc(depTitle)}">📋 模拟审批通过</button>${completeBtn}`;
  }
  if (t.kind === 'check') {
    return `<button class="btn btn-primary btn-sm" data-act="execute" ${depsMet ? '' : 'disabled'} title="${esc(depTitle)}">🔍 执行检查</button>${completeBtn}`;
  }
  return t.status === 'todo' ? `<button class="btn btn-ghost dark btn-sm" data-act="start">▶ 开始</button>${completeBtn}` : completeBtn;
}

function resultHTML(t) {
  const r = t.result || {};
  let body = '';
  if (r.messageId) body = `✓ 渠道回执 <code>${esc(r.messageId)}</code> · ${esc(r.channelName || r.channel || '')} · 预估送达 ${esc(r.deliveredEst ?? '')}${r.reroutedToName ? ` · 已改道 ${esc(r.reroutedToName)}` : ''}`;
  else if (r.decision === 'approved') body = `✓ 审批通过（${esc(r.approver || '')}）`;
  else if (r.artifact) body = `✓ ${esc(r.artifact)}`;
  else if (r.conclusion) body = `✓ ${esc(r.conclusion)}（送达率 ${esc(r.deliverRate || '')}，点击率 ${esc(r.clickRate || '')}）`;
  else body = `✓ 已产出结果`;
  if (r.compensation) body += `<br>🛟 补偿：${esc(r.compensation.detail || r.compensation.id || '')}`;
  return `<div class="tc-result">${body}</div>`;
}

function suggestionHTML(s) {
  let body = '';
  if (s.type === 'creative') {
    body = `
      <div><strong>${esc(s.title)}</strong></div>
      <div class="s-copy">${esc(s.copy)}</div>
      <div>📐 规格：${esc(s.spec)}</div>
      ${s.extra ? `<div>${Object.entries(s.extra).map(([k, v]) => `<span class="chip" style="margin:2px 4px 0 0">${esc(k)}：${esc(v)}</span>`).join('')}</div>` : ''}`;
  } else if (s.type === 'approval') {
    body = `
      <div>审批人：<strong>${esc(s.approver)}</strong> · SLA ${esc(s.slaHours)} 小时</div>
      <div>风险：${esc(s.risk)}</div>
      <ul>${(s.checklist || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
      ${s.extra?.approvalFlow ? `<div style="color:var(--ink-3)">流程：${esc(s.extra.approvalFlow)}</div>` : ''}`;
  } else if (s.type === 'send') {
    body = `
      <div><strong>${esc(s.title)}</strong></div>
      <div>⏰ 最佳时间：${esc(s.bestTime)}</div>
      <div>👥 人群：${esc(s.segment)}</div>
      <div>📊 预估触达：${esc(s.reach)}</div>
      <div>📝 策略：${esc(s.copy)}</div>
      <div>${esc(s.spec)}</div>`;
  } else if (s.type === 'check') {
    body = `<ul>${(s.checklist || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>`;
  } else {
    body = `<div>${esc(s.segment || '')}</div>${s.extra ? `<div>${Object.entries(s.extra).map(([k, v]) => `<span class="chip" style="margin:2px 4px 0 0">${esc(k)}：${esc(v)}</span>`).join('')}</div>` : ''}`;
  }
  const label = { creative: '🎨 素材建议（本地 mock）', approval: '✅ 审批建议（本地 mock）', send: '📤 发送建议（本地 mock）', check: '🔍 检查清单', data: '🎯 人群建议' }[s.type] || '建议';
  return `<details class="suggest"><summary>${label}</summary><div class="suggest-body">${body}</div></details>`;
}

function renderDeps() {
  const host = $('#edgeList');
  const c = state.campaign;
  if (!c) { host.innerHTML = `<div class="empty">暂无活动</div>`; return; }
  const idx = taskIndex(c);
  const edges = [];
  [...c.tasks].sort((a, b) => a.seq - b.seq).forEach((t) => {
    (t.deps || []).forEach((depId) => edges.push({ from: idx[depId], to: t }));
  });
  if (!edges.length) { host.innerHTML = `<div class="empty">没有依赖边</div>`; return; }
  host.innerHTML = edges.map(({ from, to }) => {
    if (!from) return '';
    const cross = from.team !== to.team;
    const shift = (from.shiftDays || 0) > 0 || (to.shiftDays || 0) > 0;
    return `
    <div class="edge-row ${cross ? 'cross' : ''}">
      <span class="edge-node">${esc(from.title)}${from.shiftDays > 0 ? ` <span class="delay-badge">+${from.shiftDays}d</span>` : ''}<span class="team">${esc(from.team)} · ${esc(from.owner)}</span></span>
      <span class="edge-arrow">──→</span>
      <span class="edge-node">${esc(to.title)}${to.shiftDays > 0 ? ` <span class="delay-badge">+${to.shiftDays}d</span>` : ''}<span class="team">${esc(to.team)} · ${esc(to.owner)}</span></span>
      <span class="edge-tag ${cross ? '' : 'same'}">${cross ? '跨团队依赖' : '同团队'}</span>
      ${shift ? '<span class="edge-tag" style="background:var(--danger-soft);color:var(--danger)">含延期</span>' : ''}
    </div>`;
  }).join('');
}

function renderDelayEvents() {
  const host = $('#delayList');
  const events = (state.campaign?.delayEvents || []).slice().reverse();
  if (!events.length) {
    host.innerHTML = `<div class="empty">还没有延期记录。<br>在任务卡片上点击「⏱ 延期」，或对发送任务登记渠道延期，延期会沿依赖链跨团队传播。</div>`;
    return;
  }
  host.innerHTML = events.map((ev) => `
    <div class="event-card">
      <div class="event-head">
        <span class="event-title">${esc(ev.taskTitle)}</span>
        <span class="event-days">延期 +${ev.days} 天</span>
        <span class="chip">${ev.source === 'channel' ? '📡 渠道延期' : '✋ 手动登记'}</span>
        ${ev.crossTeam ? '<span class="cross-flag">跨团队传播</span>' : ''}
      </div>
      <div class="event-meta">${esc(ev.team)} · ${fmtTime(ev.createdAt)}</div>
      <div style="font-size:12px;color:var(--ink-2);margin-top:4px">原因：${esc(ev.reason)}</div>
      <div class="prop-list">
        ${(ev.propagated || []).length ? ev.propagated.map((p) => `
          <div class="prop-row">
            <span>↳ ${esc(p.title)}</span>
            <span class="chip" style="padding:0 7px">${esc(p.team)}</span>
            ${p.crossTeam ? '<span class="cross-flag">跨团队</span>' : ''}
            <span style="color:var(--ink-3);font-size:11px">经 ${esc(p.via || '上游')}</span>
            <span class="p-days">+${p.days} 天</span>
          </div>`).join('') : '<div class="prop-row" style="color:var(--ink-3)">无下游任务偏移</div>'}
      </div>
    </div>`).join('');
}

function renderCompensations() {
  const host = $('#compList');
  const points = state.comps.slice().reverse();
  if (!points.length) {
    host.innerHTML = `
      <div class="empty">暂无补偿点。<br>
      可在顶栏开启「渠道故障注入」，然后在发送任务卡片点击「📨 执行发送」，<br>
      外部渠道失败后会保留素材 / 审批等已完成步骤，并在此生成补偿点。</div>`;
    return;
  }
  host.innerHTML = `<h2 style="margin-bottom:12px">补偿中心（持久化于 <code>data/compensations.json</code>）</h2>` + points.map((cp) => {
    const resolved = cp.status === 'resolved';
    return `
    <div class="comp-card ${resolved ? 'resolved' : ''}">
      <div class="comp-head">
        <span class="comp-title">🛟 ${esc(cp.taskTitle)}</span>
        <span class="chip">● ${esc(cp.channelName)}</span>
        <span class="comp-status ${cp.status}">${resolved ? '✓ 已闭环' : '待补偿'}</span>
        <span class="event-meta" style="margin-left:auto">${fmtTime(cp.createdAt)}</span>
      </div>
      <div class="comp-reason">失败原因：${esc(cp.reason)}</div>
      <div class="comp-actions">
        ${cp.actions.map((a) => actionCardHTML(cp, a, resolved)).join('')}
      </div>
    </div>`;
  }).join('');
}

function actionCardHTML(cp, a, resolved) {
  const stateText = a.status === 'executed'
    ? `✓ 已执行${a.executedAt ? ' · ' + fmtTime(a.executedAt) : ''}`
    : a.status === 'failed' ? `✗ ${esc(a.detail || '执行失败')}` : '可用';
  const disabled = resolved || a.status === 'executed';
  return `
  <button type="button" class="comp-action ${a.status}" data-act="comp" data-cp="${esc(cp.id)}" data-action="${esc(a.type)}" ${disabled ? 'disabled' : ''}>
    <span class="ca-label">${esc(a.label)}</span>
    <span class="ca-state">${stateText}</span>
    ${a.status === 'executed' && a.detail ? `<span class="ca-state">${esc(a.detail)}</span>` : ''}
  </button>`;
}

function renderLocks() {
  const host = $('#lockList');
  if (!state.locks.length) {
    host.innerHTML = `<h2>锁定台账</h2><div class="empty">暂无锁定记录。<br>审批通过后系统会自动锁定素材与审批任务；也可以在卡片上手动锁定关键任务。</div>`;
    return;
  }
  const rows = state.locks.slice().reverse().map((r) => `
    <tr>
      <td style="white-space:nowrap">${fmtTime(r.at)}</td>
      <td><strong>${esc(r.taskTitle)}</strong><br><span style="color:var(--ink-3);font-size:11px">${esc(r.campaignId)}</span></td>
      <td><span class="lock-action ${r.action}">${r.action === 'lock' ? '🔒 锁定' : '🔓 解锁'}</span></td>
      <td>${esc(r.by)}</td>
      <td>${esc(r.reason)}</td>
    </tr>`).join('');
  host.innerHTML = `
    <h2>锁定台账（追加留存于 <code>data/locks.json</code>）</h2>
    <div style="overflow-x:auto">
    <table class="lock-table">
      <thead><tr><th>时间</th><th>任务</th><th>动作</th><th>操作人</th><th>原因</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;
}

async function syncLedgers() {
  const [compData, lockData] = await Promise.all([api('/api/compensations'), api('/api/locks')]);
  state.comps = compData.points || [];
  state.locks = lockData.records || [];
  renderCompensations();
  renderLocks();
  refreshBadges();
}

async function afterTaskMutation(campaign, okMessage) {
  applyCampaign(campaign);
  await syncLedgers();
  if (okMessage) toast(okMessage, 'ok', 2600);
}

async function onDelegatedClick(e) {
  const btn = e.target.closest('[data-act]');
  if (!btn || btn.disabled) return;
  const act = btn.dataset.act;

  if (act === 'goto-comp') { switchTab('comp'); return; }
  if (act === 'comp') { await handleCompAction(btn); return; }

  const card = btn.closest('.task-card');
  const taskId = card?.dataset.task;
  if (!taskId || !state.campaign) return;
  const cid = state.campaign.id;
  const base = `/api/campaigns/${encodeURIComponent(cid)}/tasks/${encodeURIComponent(taskId)}`;

  try {
    if (act === 'start') {
      const d = await api(`${base}/start`, { method: 'POST', body: { by: state.actor } });
      await afterTaskMutation(d.campaign, '任务已开始');
    } else if (act === 'complete') {
      const d = await api(`${base}/complete`, { method: 'POST', body: { by: state.actor } });
      const t = d.campaign.tasks.find((x) => x.id === taskId);
      const lockedNow = t?.locked;
      await afterTaskMutation(d.campaign, lockedNow ? '任务完成；审批通过，素材与审批已自动锁定' : '任务已标记完成');
    } else if (act === 'execute') {
      const d = await api(`${base}/execute`, { method: 'POST', body: { by: state.actor } });
      applyCampaign(d.campaign);
      await syncLedgers();
      const t = d.campaign.tasks.find((x) => x.id === taskId);
      if (t?.status === 'failed') {
        toast('外部渠道发送失败：已保留已完成步骤并生成补偿点，请到「补偿中心」处理', 'err', 6000);
      } else if (t?.kind === 'send') {
        toast(`发送成功，回执 ${t.result?.messageId || ''}`, 'ok', 3200);
      } else if (t?.kind === 'approval') {
        toast('mock 审批通过，素材与审批任务已锁定', 'ok', 3200);
      } else if (t?.kind === 'check') {
        toast('检查完成，结果已记录', 'ok', 2600);
      } else {
        toast('素材草稿已生成，确认后请标记完成', 'ok', 2600);
      }
    } else if (act === 'move') {
      const d = await api(`${base}/move`, { method: 'POST', body: { direction: btn.dataset.dir, by: state.actor } });
      await afterTaskMutation(d.campaign, '顺序已调整（依赖约束保持不变）');
    } else if (act === 'lock') {
      const d = await api(`${base}/lock`, { method: 'POST', body: { by: state.actor } });
      await afterTaskMutation(d.campaign, '任务已锁定，顺序不可调整');
    } else if (act === 'unlock') {
      const d = await api(`${base}/unlock`, { method: 'POST', body: { by: state.actor } });
      await afterTaskMutation(d.campaign, '任务已解锁');
    } else if (act === 'delay') {
      openDelayModal(taskId);
    }
  } catch (err) {
    toast(err.message, 'err', 5200);
  }
}

async function handleCompAction(btn) {
  const cpId = btn.dataset.cp;
  const action = btn.dataset.action;
  btn.disabled = true;
  try {
    const d = await api(`/api/compensations/${encodeURIComponent(cpId)}/actions/${encodeURIComponent(action)}`, {
      method: 'POST', body: { by: state.actor },
    });
    if (d.campaign) applyCampaign(d.campaign);
    await syncLedgers();
    if (d.ok) toast('补偿动作执行成功，补偿点已闭环', 'ok', 3200);
    else toast(d.message || '补偿动作未成功，可重试或切换其他补偿方式', 'err', 6000);
  } catch (err) {
    btn.disabled = false;
    toast(err.message, 'err', 5200);
    await syncLedgers();
  }
}

function openDelayModal(taskId) {
  const t = state.campaign.tasks.find((x) => x.id === taskId);
  if (!t) return;
  state.delayTarget = { taskId, channelId: t.channel || '' };
  $('#delayModalTitle').textContent = `登记延期 · ${t.title}`;
  $('#delayDays').value = 2;
  $('#delayReason').value = '';
  const modeField = $('#delayModeField');
  if (t.kind === 'send') {
    modeField.hidden = false;
    $('#delayMode').value = 'manual';
  } else {
    modeField.hidden = true;
  }
  $('#delayModal').hidden = false;
  setTimeout(() => $('#delayDays').focus(), 30);
}

function closeDelayModal() {
  $('#delayModal').hidden = true;
  state.delayTarget = null;
}

async function confirmDelay() {
  const target = state.delayTarget;
  if (!target || !state.campaign) return;
  const days = parseInt($('#delayDays').value, 10);
  const reason = $('#delayReason').value.trim();
  if (!Number.isFinite(days) || days < 1 || days > 60) { toast('延期天数需在 1-60 之间', 'err'); return; }
  const mode = $('#delayModeField').hidden ? 'manual' : $('#delayMode').value;
  const cid = state.campaign.id;
  const btn = $('#delayConfirm');
  btn.disabled = true;
  try {
    let d;
    if (mode === 'channel' && target.channelId) {
      d = await api(`/api/campaigns/${encodeURIComponent(cid)}/channel-delay`, {
        method: 'POST', body: { channelId: target.channelId, days, reason, by: state.actor },
      });
    } else {
      d = await api(`/api/campaigns/${encodeURIComponent(cid)}/delay`, {
        method: 'POST', body: { taskId: target.taskId, days, reason, source: 'manual', by: state.actor },
      });
    }
    closeDelayModal();
    await afterTaskMutation(d.campaign, mode === 'channel' ? '渠道延期已登记并沿依赖传播' : '延期已登记，下游计划已同步传播');
    switchTab('deps');
  } catch (err) {
    toast(err.message, 'err', 5200);
  } finally {
    btn.disabled = false;
  }
}

boot();

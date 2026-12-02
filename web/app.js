'use strict';

// AppealGuard native frontend: no framework, no build, no external requests.

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(value) {
  return String(value == null ? '' : value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function fmtTime(iso) {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return esc(iso);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getUTCFullYear()}-${p(d.getUTCMonth() + 1)}-${p(d.getUTCDate())} ${p(d.getUTCHours())}:${p(d.getUTCMinutes())}:${p(d.getUTCSeconds())} UTC`;
}

function shortHash(h) { return h ? h.slice(0, 12) + '…' : '-'; }

class ApiError extends Error {
  constructor(status, code, message) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function api(method, path, body) {
  const actor = $('#actor-name').value.trim();
  const opts = { method, headers: { 'Accept': 'application/json' } };
  if (actor) opts.headers['X-Actor'] = actor;
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  let resp;
  try {
    resp = await fetch(path, opts);
  } catch (networkErr) {
    throw new ApiError(0, 'network', '无法连接服务：' + networkErr.message);
  }
  const raw = await resp.text();
  let data = null;
  if (raw) { try { data = JSON.parse(raw); } catch { data = { error: raw }; } }
  if (!resp.ok) {
    throw new ApiError(resp.status, (data && data.code) || 'error', (data && data.error) || `HTTP ${resp.status}`);
  }
  return data;
}

let toastTimer = null;
function toast(message, kind = 'info') {
  const el = $('#toast');
  el.textContent = message;
  el.className = 'toast ' + (kind === 'error' ? 'error' : kind === 'success' ? 'success' : '');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add('hidden'), 4200);
}

const state = {
  categories: {},
  catalogOrder: [],
  outputs: [],
  appeals: [],
  rules: null,
  selectedOutputId: null,
  selectedAppealId: null,
  auditTimer: null,
};

function catInfo(code) {
  return state.categories[code] || { code, name: code, color: '#667085' };
}

function catBadge(code) {
  const c = catInfo(code);
  return `<span class="badge badge-cat" style="background:${esc(c.color)}" title="${esc(c.hint || c.name)}">${esc(c.name)}</span>`;
}

function statusBadge(status) {
  const map = { pending: ['badge-pending', '待决定'], approved: ['badge-approved', '已通过'], rejected: ['badge-rejected', '已驳回'] };
  const [cls, label] = map[status] || ['badge-pending', status];
  return `<span class="badge ${cls}">${esc(label)}</span>`;
}

// Render text with hit fragments highlighted. Offsets are rune indices from
// the Go service; use Array.from so CJK/emoji code points stay aligned.
function highlightText(text, hits) {
  const runes = Array.from(text || '');
  const sorted = (hits || []).slice().sort((a, b) => a.start - b.start);
  let html = '';
  let prev = 0;
  for (const h of sorted) {
    const start = Math.max(0, h.start);
    const end = Math.min(runes.length, h.end);
    if (start > prev) html += esc(runes.slice(prev, start).join(''));
    const color = catInfo(h.category).color;
    html += `<mark class="hit" style="background:${esc(color)}" title="${esc(h.ruleId)}｜${esc(catInfo(h.category).name)}｜命中「${esc(h.matched || h.text)}」">${esc(runes.slice(start, end).join(''))}</mark>`;
    prev = Math.max(prev, end);
  }
  if (prev < runes.length) html += esc(runes.slice(prev).join(''));
  return html;
}

function ruleName(ruleId) {
  const rf = state.rules && state.rules.catalog;
  if (!rf) return ruleId;
  for (const v of rf.versions) {
    const r = v.rules.find((x) => x.id === ruleId);
    if (r) return r.name;
  }
  return ruleId;
}

async function loadHealth() {
  try {
    const h = await api('GET', '/api/health');
    $('#health-dot').className = 'dot dot-ok';
    $('#health-text').textContent = `服务正常 · ${h.goVersion}`;
  } catch (e) {
    $('#health-dot').className = 'dot dot-bad';
    $('#health-text').textContent = '服务不可用';
  }
}

async function loadCatalog() {
  const c = await api('GET', '/api/mock/catalog');
  state.categories = {};
  state.catalogOrder = [];
  for (const cat of c.categories || []) {
    state.categories[cat.code] = cat;
    state.catalogOrder.push(cat.code);
  }
}

function initTabs() {
  $$('.tab').forEach((btn) => {
    btn.addEventListener('click', () => {
      activateTab(btn.dataset.tab);
    });
  });
}

function activateTab(name) {
  const btn = $(`.tab[data-tab="${name}"]`);
  if (!btn) return;
  $$('.tab').forEach((b) => b.classList.toggle('active', b === btn));
  $$('.panel').forEach((p) => p.classList.toggle('active', p.id === 'tab-' + name));
  if (name === 'appeal') loadOutputs();
  if (name === 'review') loadAppeals();
  if (name === 'rules') loadRules();
  if (name === 'audit') loadAudit();
}

// Minimal hash deep links: #/output/<id>, #/appeal/<id>, #/tab/<name>.
async function applyDeepLink() {
  const hash = location.hash || '';
  let m = hash.match(/^#\/output\/(.+)$/);
  if (m) {
    activateTab('appeal');
    await loadOutputs();
    selectOutput(decodeURIComponent(m[1]));
    return;
  }
  m = hash.match(/^#\/appeal\/(.+)$/);
  if (m) {
    activateTab('review');
    await loadAppeals();
    selectAppeal(decodeURIComponent(m[1]));
    return;
  }
  m = hash.match(/^#\/tab\/(\w+)$/);
  if (m) activateTab(m[1]);
}

function initActor() {
  const input = $('#actor-name');
  input.value = localStorage.getItem('appealguard.actor') || '';
  input.addEventListener('input', () => localStorage.setItem('appealguard.actor', input.value.trim()));
}

document.addEventListener('DOMContentLoaded', async () => {
  initActor();
  initTabs();
  $('#btn-refresh-appeals').addEventListener('click', loadAppeals);
  $('#btn-refresh-audit').addEventListener('click', loadAudit);
  $('#audit-auto').addEventListener('change', (e) => {
    clearInterval(state.auditTimer);
    if (e.target.checked) state.auditTimer = setInterval(loadAudit, 5000);
  });
  await loadHealth();
  await loadCatalog();
  await loadRules().catch(() => {});
  await loadOutputs();
  await loadAppeals();
  await applyDeepLink();
  setInterval(loadHealth, 15000);
});
function appealStatusByOutput() {
  const map = {};
  for (const a of state.appeals) {
    const prev = map[a.originalOutputId];
    if (!prev || new Date(a.createdAt) > new Date(prev.createdAt)) map[a.originalOutputId] = a;
  }
  return map;
}

async function loadOutputs() {
  const box = $('#output-list');
  try {
    state.outputs = await api('GET', '/api/outputs');
    if (!state.appeals.length) { try { state.appeals = await api('GET', '/api/appeals'); } catch { /* ignore */ } }
  } catch (e) {
    box.innerHTML = `<div class="error-banner">加载原输出失败：${esc(e.message)}</div>`;
    return;
  }
  const linked = appealStatusByOutput();
  if (!state.outputs.length) { box.innerHTML = '<div class="empty">暂无拦截记录</div>'; return; }
  box.innerHTML = state.outputs.map((o) => {
    const ap = linked[o.id];
    const cats = (o.categories || []).map(catBadge).join(' ');
    return `<div class="item ${state.selectedOutputId === o.id ? 'selected' : ''}" data-output="${esc(o.id)}">
      <div class="title"><span>${esc(o.title || o.contentId)}</span>${ap ? statusBadge(ap.status) : ''}</div>
      <div class="meta">${esc(o.id)} ｜ 内容 ${esc(o.contentId)} ｜ 作者 ${esc(o.author)}</div>
      <div class="meta"><span class="badge badge-version">${esc(o.ruleVersion)}</span> ${cats} <span class="muted">｜ ${o.hits.length} 个命中片段 ｜ ${fmtTime(o.createdAt)}</span></div>
    </div>`;
  }).join('');
  $$('#output-list .item').forEach((el) => el.addEventListener('click', () => selectOutput(el.dataset.output)));
  if (state.selectedOutputId && state.outputs.some((o) => o.id === state.selectedOutputId)) {
    renderOutputDetail(state.outputs.find((o) => o.id === state.selectedOutputId));
  } else {
    state.selectedOutputId = null;
    $('#output-detail').innerHTML = '<div class="loading">请选择左侧记录</div>';
  }
}

function selectOutput(id) {
  state.selectedOutputId = id;
  $$('#output-list .item').forEach((el) => el.classList.toggle('selected', el.dataset.output === id));
  const o = state.outputs.find((x) => x.id === id);
  if (o) renderOutputDetail(o);
}

function renderOutputDetail(o) {
  const cats = (o.categories || []).map(catBadge).join(' ');
  const fragments = (o.hits || []).map((h, i) => `
    <div class="frag-card">
      <div class="frag-head">
        ${catBadge(h.category)}
        <span class="badge badge-version mono">${esc(h.ruleId)}</span>
        <span class="frag-orig" title="绑定的命中片段原文">${esc(h.text)}</span>
        <span class="small muted">片段 ${i + 1}/${o.hits.length} · 偏移 ${h.start}-${h.end}</span>
      </div>
      <div class="frag-context">上下文：…${esc(h.context)}…</div>
      <label class="field-label" for="rev-${esc(h.id)}">修改后的受影响片段（仅该片段会作为申诉内容提交）</label>
      <textarea id="rev-${esc(h.id)}" data-fragment="${esc(h.id)}" data-original="${esc(h.text)}">${esc(h.text)}</textarea>
      ${h.suggestion ? `<div><span class="mock-suggest">本地 mock 建议替换：${esc(h.suggestion)}
        <button type="button" class="link-btn" data-suggest="${esc(h.id)}" data-replace="${esc(h.suggestion)}">采用</button></span></div>` : ''}
    </div>`).join('');
  $('#output-detail').innerHTML = `
    <dl class="kv">
      <dt>原输出 ID</dt><dd class="mono">${esc(o.id)} <span class="muted">哈希 ${esc(shortHash(o.outputHash))}</span></dd>
      <dt>内容/作者</dt><dd>${esc(o.contentId)} ｜ ${esc(o.author)}${o.title ? ' ｜ ' + esc(o.title) : ''}</dd>
      <dt>绑定规则版本</dt><dd><span class="badge badge-version">${esc(o.ruleVersion)}</span> ｜ 检测器 ${esc(o.detector)}</dd>
      <dt>分类</dt><dd>${cats}</dd>
      <dt>拦截时间</dt><dd>${fmtTime(o.createdAt)}</dd>
    </dl>
    <label class="field-label">被拦截原文（高亮为绑定的命中片段）</label>
    <div class="orig-text">${highlightText(o.text, o.hits)}</div>
    <h3 style="margin:16px 0 4px;font-size:14px">可改片段（本地 mock 提供，${o.hits.length} 个）</h3>
    ${fragments}
    <label class="field-label" for="appeal-appellant">申诉人（操作人）</label>
    <input type="text" id="appeal-appellant" value="${esc(o.author)}" autocomplete="off">
    <label class="field-label" for="appeal-reason">申诉理由</label>
    <textarea id="appeal-reason" placeholder="说明该片段属于合规引用 / 语境误伤等情况…"></textarea>
    <div id="appeal-form-msg"></div>
    <div class="row-actions" style="margin-top:12px">
      <button class="btn btn-primary" id="btn-submit-appeal">提交申诉（仅提交已修改的受影响片段）</button>
      <span class="small muted">未修改的片段不会被提交；服务端会校验片段与绑定记录一致。</span>
    </div>
    <div id="appeal-result"></div>`;
  $$('[data-suggest]', $('#output-detail')).forEach((btn) => {
    btn.addEventListener('click', () => {
      const ta = $(`#rev-${CSS.escape(btn.dataset.suggest)}`);
      if (ta) ta.value = btn.dataset.replace;
    });
  });
  $('#btn-submit-appeal').addEventListener('click', () => submitAppeal(o.id));
}

async function submitAppeal(outputId) {
  const msg = $('#appeal-form-msg');
  const result = $('#appeal-result');
  msg.innerHTML = '';
  result.innerHTML = '';
  const edits = [];
  for (const ta of $$('textarea[data-fragment]', $('#output-detail'))) {
    const revised = ta.value;
    if (revised !== ta.dataset.original) {
      edits.push({ fragmentId: ta.dataset.fragment, original: ta.dataset.original, revised });
    }
  }
  if (!edits.length) {
    msg.innerHTML = '<div class="error-banner">请至少修改一个命中片段；未修改的部分不属于“受影响部分”，不能提交。</div>';
    return;
  }
  const appellant = $('#appeal-appellant').value.trim() || 'anonymous';
  const reason = $('#appeal-reason').value.trim();
  const btn = $('#btn-submit-appeal');
  btn.disabled = true;
  try {
    const appeal = await api('POST', '/api/appeals', { originalOutputId: outputId, appellant, reason, edits });
    state.appeals.unshift(appeal);
    toast(`申诉 ${appeal.id} 已提交，绑定 ${appeal.ruleVersion} / ${appeal.bindings.length} 个命中片段`, 'success');
    const recheck = (appeal.recheck || []).length
      ? appeal.recheck.map((h) => `${esc(h.ruleId)}「${esc(h.text)}」`).join('、')
      : '无残留命中';
    result.innerHTML = `<div class="ok-banner">申诉 <b class="mono">${esc(appeal.id)}</b> 已创建（状态：待决定，版本 v${appeal.version}）。
      服务端按受影响片段重建全文，复扫结果：${recheck}。
      <div style="margin-top:8px"><button class="btn btn-ghost" id="goto-review">前往审核台处理</button></div></div>`;
    $('#goto-review').addEventListener('click', () => {
      $$('.tab').find((b) => b.dataset.tab === 'review').click();
      selectAppeal(appeal.id);
    });
    loadOutputs();
  } catch (e) {
    msg.innerHTML = `<div class="error-banner">提交被拒绝（${e.code}）：${esc(e.message)}</div>`;
    toast('申诉提交失败', 'error');
  } finally {
    btn.disabled = false;
  }
}
async function loadAppeals() {
  const box = $('#appeal-list');
  try {
    state.appeals = await api('GET', '/api/appeals');
    state.outputs = await api('GET', '/api/outputs').catch(() => state.outputs);
  } catch (e) {
    box.innerHTML = `<div class="error-banner">加载申诉失败：${esc(e.message)}</div>`;
    return;
  }
  if (!state.appeals.length) { box.innerHTML = '<div class="empty">暂无申诉</div>'; return; }
  box.innerHTML = state.appeals.map((a) => `
    <div class="item ${state.selectedAppealId === a.id ? 'selected' : ''}" data-appeal="${esc(a.id)}">
      <div class="title"><span class="mono">${esc(a.id)}</span>${statusBadge(a.status)}</div>
      <div class="meta">原输出 <span class="mono">${esc(a.originalOutputId)}</span> ｜ 申诉人 ${esc(a.appellant)}</div>
      <div class="meta"><span class="badge badge-version">${esc(a.ruleVersion)}</span> v${a.version} ｜ ${a.revisions.length} 个受影响片段 ｜ ${fmtTime(a.createdAt)}</div>
    </div>`).join('');
  $$('#appeal-list .item').forEach((el) => el.addEventListener('click', () => selectAppeal(el.dataset.appeal)));
  if (state.selectedAppealId) {
    const cur = state.appeals.find((a) => a.id === state.selectedAppealId);
    if (cur) renderAppealDetail(cur);
    else $('#appeal-detail').innerHTML = '<div class="loading">请选择左侧申诉</div>';
  } else {
    $('#appeal-detail').innerHTML = '<div class="loading">请选择左侧申诉</div>';
  }
}

function selectAppeal(id) {
  state.selectedAppealId = id;
  $$('#appeal-list .item').forEach((el) => el.classList.toggle('selected', el.dataset.appeal === id));
  const a = state.appeals.find((x) => x.id === id);
  if (a) renderAppealDetail(a);
}

function bindingRows(a) {
  return (a.bindings || []).map((h) => `
    <tr><td class="mono">${esc(h.id)}</td><td>${catBadge(h.category)} <span class="mono small">${esc(h.ruleId)}</span><div class="small muted">${esc(ruleName(h.ruleId))}</div></td>
    <td class="mono">${esc(h.text)}</td><td class="small">${h.start}-${h.end}</td></tr>`).join('');
}

function revisionRows(a) {
  return (a.revisions || []).map((r) => `
    <tr><td class="mono small">${esc(r.fragmentId)}</td>
    <td class="mono" style="color:var(--bad)">${esc(r.original)}</td>
    <td class="mono" style="color:var(--ok)">${esc(r.revised)}</td>
    <td class="detail">${esc(r.reason || '')}</td></tr>`).join('');
}

function historyTimeline(a) {
  if (!a.history || !a.history.length) return '<p class="muted small">尚无决定记录（决定提交后追加到 JSON 历史，不可改写）。</p>';
  return `<ul class="timeline">${a.history.map((d) => `
    <li class="dec-${esc(d.verdict)}">
      <div><b>${d.verdict === 'approved' ? '✅ 申诉通过' : '❌ 申诉驳回'}</b>
        <span class="badge ${d.verdict === 'approved' ? 'badge-approved' : 'badge-rejected'}">${esc(d.verdict)}</span>
        <span class="small muted">操作人 ${esc(d.reviewer)} ｜ ${fmtTime(d.createdAt)} ｜ 决定 ${esc(d.id)}</span></div>
      ${d.scopeRuleIds && d.scopeRuleIds.length ? `<div class="small">撤销对应规则：${d.scopeRuleIds.map((r) => `<span class="kw">${esc(r)}</span>`).join('')}</div>` : ''}
      ${d.note ? `<div class="small">备注：${esc(d.note)}</div>` : ''}
    </li>`).join('')}</ul>`;
}

function renderAppealDetail(a) {
  const pending = a.status === 'pending';
  const scopeRules = Array.from(new Set((a.bindings || []).map((h) => h.ruleId)));
  const recheck = (a.recheck || []).length
    ? a.recheck.map((h) => `<span class="kw">${esc(h.ruleId)}「${esc(h.text)}」</span>`).join('')
    : '<span class="muted">重建文本按绑定规则复扫无残留命中</span>';
  const decisionPanel = pending ? `
    <label class="field-label" for="dec-note">决定备注</label>
    <textarea id="dec-note" placeholder="依据命中片段与修改情况填写…"></textarea>
    <label class="field-label">通过时撤销的对应规则（仅限本申诉绑定的规则，默认全部）</label>
    <div class="scope-list">${scopeRules.map((rid) => `
      <label class="scope-item"><input type="checkbox" class="scope-check" value="${esc(rid)}" checked>
        <span class="mono">${esc(rid)}</span> ${catBadge((a.bindings.find((h) => h.ruleId === rid) || {}).category || '')}
        <span class="small muted">${esc(ruleName(rid))}</span></label>`).join('')}</div>
    <div id="dec-msg"></div>
    <div class="row-actions" style="margin-top:10px">
      <button class="btn btn-ok" id="btn-approve">✔ 通过并撤销所选规则</button>
      <button class="btn btn-danger" id="btn-reject">✘ 驳回申诉</button>
      <span class="small muted">提交携带版本 v${a.version} 做乐观锁；多人并发时只有一份最终决定生效。</span>
    </div>` : `
    <div class="${a.status === 'approved' ? 'ok-banner' : 'error-banner'}">
      最终决定：<b>${a.status === 'approved' ? '申诉通过' : '申诉驳回'}</b>
      ｜ 操作人 ${esc(a.finalDecision && a.finalDecision.reviewer)} ｜ ${fmtTime(a.finalDecision && a.finalDecision.createdAt)}
      ${a.finalDecision && a.finalDecision.note ? '｜ ' + esc(a.finalDecision.note) : ''}
    </div>`;
  $('#appeal-detail').innerHTML = `
    <div class="row-actions">
      <h2 style="margin:0" class="mono">${esc(a.id)}</h2>${statusBadge(a.status)}
      <span class="badge badge-version">绑定规则版本 ${esc(a.ruleVersion)}</span>
      <span class="small muted">version ${a.version}</span>
    </div>
    <dl class="kv">
      <dt>原输出</dt><dd class="mono">${esc(a.originalOutputId)}</dd>
      <dt>申诉人</dt><dd>${esc(a.appellant)}</dd>
      <dt>申诉理由</dt><dd>${esc(a.reason || '（未填写）')}</dd>
      <dt>创建时间</dt><dd>${fmtTime(a.createdAt)}</dd>
    </dl>
    <h3 style="font-size:14px">绑定的命中片段（${a.bindings.length}）</h3>
    <div class="table-wrap"><table class="data-table"><thead><tr><th>片段 ID</th><th>分类/规则</th><th>原文片段</th><th>偏移</th></tr></thead>
      <tbody>${bindingRows(a)}</tbody></table></div>
    <h3 style="font-size:14px;margin-top:14px">用户提交的受影响部分（${a.revisions.length}）</h3>
    <div class="table-wrap"><table class="data-table"><thead><tr><th>片段</th><th>原片段</th><th>修改后</th><th>说明</th></tr></thead>
      <tbody>${revisionRows(a)}</tbody></table></div>
    <h3 style="font-size:14px;margin-top:14px">服务端按受影响片段重建的全文</h3>
    <div class="diff-box">${esc(a.reconstructedText)}</div>
    <p class="small" style="margin:8px 0">复扫提示：${recheck}</p>
    <h3 style="font-size:14px">决定历史（JSON 追加，回滚不改写）</h3>
    ${historyTimeline(a)}
    ${decisionPanel}`;
  if (pending) {
    $('#btn-approve').addEventListener('click', () => decideAppeal(a.id, 'approved'));
    $('#btn-reject').addEventListener('click', () => decideAppeal(a.id, 'rejected'));
  }
}

async function decideAppeal(id, verdict) {
  const a = state.appeals.find((x) => x.id === id);
  const reviewer = $('#actor-name').value.trim() || 'reviewer';
  const note = $('#dec-note').value.trim();
  const ruleIds = $$('.scope-check:checked').map((c) => c.value);
  if (verdict === 'approved' && ruleIds.length === 0) {
    $('#dec-msg').innerHTML = '<div class="error-banner">通过时至少选择一个对应规则。</div>';
    return;
  }
  if (verdict === 'approved' && !window.confirm(`确认以审核人「${reviewer}」通过 ${id}？将仅撤销规则：${ruleIds.join(', ')}。`)) return;
  if (verdict === 'rejected' && !window.confirm(`确认以审核人「${reviewer}」驳回 ${id}？`)) return;
  const buttons = [$('#btn-approve'), $('#btn-reject')];
  buttons.forEach((b) => { if (b) b.disabled = true; });
  try {
    await api('POST', `/api/appeals/${encodeURIComponent(id)}/decide`, {
      reviewer, verdict, note, ruleIds, expectedVersion: a.version,
    });
    toast(`${id} 已形成最终决定：${verdict === 'approved' ? '通过并撤销对应规则' : '驳回'}`, 'success');
    await loadAppeals();
    await loadRules();
  } catch (e) {
    $('#dec-msg').innerHTML = `<div class="error-banner">决定未生效（${e.code}）：${esc(e.message)}
      <div class="small" style="margin-top:6px">通常是其他审核人已抢先形成最终决定；列表已刷新为最新状态。</div></div>`;
    toast('并发决定冲突，本决定未生效', 'error');
    await loadAppeals();
  } finally {
    buttons.forEach((b) => { if (b) b.disabled = false; });
  }
}
async function loadRules() {
  const box = $('#rules-view');
  try {
    state.rules = await api('GET', '/api/rules');
  } catch (e) {
    box.innerHTML = `<div class="error-banner">加载规则失败：${esc(e.message)}</div>`;
    return;
  }
  const rv = state.rules;
  const revokes = rv.revocations || {};
  box.innerHTML = (rv.catalog.versions || []).map((v) => {
    const active = v.version === rv.activeVersion;
    const chips = v.rules.map((r) => {
      const rev = revokes[r.id];
      return `<div class="rule-chip ${rev ? 'revoked' : ''}">
        <div><span class="rid">${esc(r.id)}</span> ${catBadge(r.category)}
          ${rev ? '<span class="badge badge-revoked">已被申诉撤销</span>' : '<span class="badge badge-approved">生效中</span>'}</div>
        <div style="margin:3px 0">${esc(r.name)} · ${esc(r.severity)} · ${esc(r.action)}</div>
        <div>${(r.keywords || []).map((k) => `<span class="kw">${esc(k)}</span>`).join('')}</div>
        ${rev ? `<div class="small muted" style="margin-top:4px">撤销来源：申诉 <span class="mono">${esc(rev.appealId)}</span> ｜ 操作人 ${esc(rev.reviewer)} ｜ ${fmtTime(rev.createdAt)}</div>` : ''}
      </div>`;
    }).join('');
    return `<div class="rule-version ${active ? 'active' : ''}">
      <div class="row-actions" style="margin-bottom:4px">
        <h3 style="margin:0;font-size:15px">${esc(v.label)}</h3>
        <span class="badge badge-version mono">${esc(v.version)}</span>
        ${active ? '<span class="badge badge-approved">当前生效版本</span>' : '<span class="badge" style="background:#eef2ff;color:#475467">历史快照</span>'}
        <span class="small muted">发布于 ${fmtTime(v.publishedAt)} ｜ ${v.rules.length} 条规则 ｜ ${esc(v.detector)}</span>
      </div>
      <div class="rule-grid">${chips}</div>
    </div>`;
  }).join('');

  const targets = (rv.catalog.versions || []).filter((v) => v.version !== rv.activeVersion);
  $('#rollback-form').innerHTML = `
    <div>
      <label class="field-label" for="rb-target">回滚目标版本</label>
      <select id="rb-target">${targets.map((v) => `<option value="${esc(v.version)}">${esc(v.version)}（${esc(v.label)}）</option>`).join('') || '<option value="">无可回滚版本</option>'}</select>
    </div>
    <div>
      <label class="field-label" for="rb-actor">操作人</label>
      <input type="text" id="rb-actor" value="${esc($('#actor-name').value.trim() || 'admin-li')}">
    </div>
    <div style="flex:2">
      <label class="field-label" for="rb-reason">回滚原因</label>
      <input type="text" id="rb-reason" placeholder="例如：新版本误伤面扩大，临时回滚">
    </div>
    <div><button class="btn btn-danger" id="btn-rollback" ${targets.length ? '' : 'disabled'}>执行规则回滚</button></div>`;
  $('#btn-rollback').addEventListener('click', doRollback);

  const hb = $('#rollback-history');
  const rolls = rv.rollbacks || [];
  hb.innerHTML = rolls.length ? `
    <h3 style="font-size:14px">回滚记录（只追加）</h3>
    <div class="table-wrap"><table class="data-table"><thead><tr><th>时间</th><th>从</th><th>到</th><th>操作人</th><th>原因</th></tr></thead>
      <tbody>${rolls.slice().reverse().map((r) => `<tr><td>${fmtTime(r.createdAt)}</td><td class="mono">${esc(r.fromVersion)}</td><td class="mono">${esc(r.toVersion)}</td><td>${esc(r.actor)}</td><td class="detail">${esc(r.reason || '')}</td></tr>`).join('')}</tbody></table></div>`
    : '<p class="muted small">暂无回滚记录。回滚不会修改任何申诉的规则版本绑定与决定历史。</p>';
}

async function doRollback() {
  const toVersion = $('#rb-target').value;
  const actor = $('#rb-actor').value.trim() || 'admin';
  const reason = $('#rb-reason').value.trim();
  if (!toVersion) { toast('没有可回滚的目标版本', 'error'); return; }
  if (!window.confirm(`确认将生效规则版本从 ${state.rules.activeVersion} 回滚到 ${toVersion}？\n（申诉绑定与决定历史保持不变）`)) return;
  const btn = $('#btn-rollback');
  btn.disabled = true;
  try {
    await api('POST', '/api/rules/rollback', { actor, toVersion, reason });
    toast(`规则版本已回滚到 ${toVersion}；历史记录未改写`, 'success');
    await loadRules();
    await loadAppeals();
  } catch (e) {
    toast(`回滚失败（${e.code}）：${e.message}`, 'error');
    btn.disabled = false;
  }
}

async function loadAudit() {
  const tbody = $('#audit-table tbody');
  try {
    const entries = await api('GET', '/api/audit?limit=200');
    if (!entries.length) { tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无审计记录</td></tr>'; return; }
    tbody.innerHTML = entries.map((e) => `<tr>
      <td class="small nowrap">${fmtTime(e.at)}</td>
      <td><span class="kw">${esc(e.action)}</span></td>
      <td>${esc(e.actor)}</td>
      <td class="detail">${esc(e.detail ? JSON.stringify(e.detail) : '')}</td>
    </tr>`).join('');
  } catch (e) {
    tbody.innerHTML = `<tr><td colspan="4"><div class="error-banner">加载审计失败：${esc(e.message)}</div></td></tr>`;
  }
}

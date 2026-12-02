const state = {
  admin: false,
  layers: [],
  samples: [],
  currentId: null,
  chainData: null,
  rules: [],
  versions: [],
  sourceFilter: 'all',
  tab: 'chain'
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>"']/g, (char) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
  }[char]));
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...options
  });
  let data = null;
  try { data = await response.json(); } catch (_) { data = null; }
  if (!response.ok) {
    const message = data?.error?.message || `请求失败：HTTP ${response.status}`;
    const error = new Error(message);
    error.status = response.status;
    error.data = data;
    throw error;
  }
  return data;
}

let toastTimer = null;
function toast(message, isError = false) {
  const node = $('#toast');
  node.textContent = message;
  node.className = `toast${isError ? ' error' : ''}`;
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { node.hidden = true; }, 3600);
}

function decisionText(decision) {
  return { allow: '允许', deny: '拒绝', require: '需门禁' }[decision] || decision;
}

function chainStateText(stateName) {
  return {
    primary_veto: '最终否决',
    veto: '拒绝规则',
    co_veto: '共同否决',
    decision_gate: '最终门禁',
    gate_open: '门禁未满足',
    gate_passed: '门禁已满足',
    winner_permit: '最终允许',
    permit_candidate: '允许候选',
    parallel_permit: '并行允许',
    overridden: '被覆盖',
    guidance: '提示规则',
    unknown_effect: '未知效果'
  }[stateName] || stateName;
}

function layerInfo(layerKey) {
  return state.layers.find((layer) => layer.key === layerKey) || {
    key: layerKey, name: layerKey, color: '#475467'
  };
}

function formatTime(value) {
  if (!value) return '';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString('zh-CN', { hour12: false });
}

function updateRoleBadge() {
  const badge = $('#roleBadge');
  badge.textContent = state.admin ? '管理员视图' : '观察者视图';
  badge.dataset.role = state.admin ? 'admin' : 'viewer';
  $('#roleToggle').textContent = state.admin ? '退出管理员' : '切换管理员';
}

async function loadSession() {
  const session = await api('/api/session');
  state.admin = session.role === 'admin';
  updateRoleBadge();
}

async function loadPriority() {
  const data = await api('/api/priority');
  state.layers = data.layers || [];
  $('#priorityBar').innerHTML = state.layers.map((layer, index) => `
    <article class="priority-card" style="--layer-color:${escapeHTML(layer.color)}">
      <h3><span class="priority-rank">${index + 1}</span>${escapeHTML(layer.name)}</h3>
      <p>${escapeHTML(layer.description)}</p>
    </article>`).join('');
}

function renderSampleList() {
  $('#sampleCount').textContent = String(state.samples.length);
  $('#sampleList').innerHTML = state.samples.map((sample) => `
    <button type="button" class="sample-item ${sample.id === state.currentId ? 'active' : ''}" data-id="${escapeHTML(sample.id)}">
      <h3>${escapeHTML(sample.title)}</h3>
      <div class="tag-row">${(sample.tags || []).map((tag) => `<span class="tag">${escapeHTML(tag)}</span>`).join('')}</div>
      <div class="sample-meta">
        <span class="small muted">${escapeHTML(sample.id)}</span>
        <span class="decision-badge decision-${escapeHTML(sample.expected_decision)}">${decisionText(sample.expected_decision)}</span>
      </div>
    </button>`).join('');
  $$('.sample-item', $('#sampleList')).forEach((button) => {
    button.addEventListener('click', () => selectSample(button.dataset.id));
  });
}

async function loadSamples(selectFirst = true) {
  const dataset = await api('/api/conflict-samples');
  state.samples = dataset.samples || [];
  renderSampleList();
  if (selectFirst && state.samples.length && !state.currentId) {
    await selectSample(state.samples[0].id);
  }
}

async function selectSample(id) {
  state.currentId = id;
  renderSampleList();
  const panel = $('#tab-chain');
  panel.innerHTML = '<div class="loading">正在从本地 mock 读取样例并计算覆盖链…</div>';
  try {
    const data = await api(`/api/chain/${encodeURIComponent(id)}`);
    state.chainData = data;
    renderChain(data);
  } catch (error) {
    panel.innerHTML = `<div class="error-panel">覆盖链计算失败：${escapeHTML(error.message)}</div>`;
  }
}

function renderChain(data) {
  const { sample, evaluation } = data;
  const stampClass = evaluation.decision;
  const facts = [
    ['样例 ID', sample.id],
    ['动作', sample.request.action],
    ['租户', sample.request.tenant_id || '-'],
    ['角色', sample.request.user_role || '-'],
    ['工作流', sample.request.workflow_id || '-'],
    ['引擎版本', evaluation.engine_version]
  ];
  const relaxHTML = (evaluation.relaxations || []).map((item) => `
    <div class="relax-box ${item.allowed ? 'relax-applied' : 'relax-blocked'}">
      <strong>${item.allowed ? '降级项已模拟停用' : '降级被拦截'}：${escapeHTML(item.target_rule_id)} ${escapeHTML(item.target_name)}</strong>
      <p class="chain-reason">${escapeHTML(item.reason)}</p>
    </div>`).join('');
  const overridesHTML = (evaluation.overrides || []).map((item) => `
    <div class="override-box">
      <div class="override-flow">
        <span class="layer-pill" style="--layer-color:${escapeHTML(layerInfo(item.overridden_layer).color)}">${escapeHTML(item.overridden_rule_id)}</span>
        <span class="arrow">被覆盖</span>
        <span class="layer-pill" style="--layer-color:${escapeHTML(layerInfo(item.winning_layer).color)}">${escapeHTML(item.winning_rule_id)}</span>
        <span class="decision-badge decision-${item.winning_effect === 'deny' ? 'deny' : item.winning_effect === 'require' ? 'require' : 'allow'}">${escapeHTML(item.winning_effect)}</span>
      </div>
      <p class="chain-reason">${escapeHTML(item.explanation)}</p>
    </div>`).join('');
  const chainHTML = evaluation.chain.map((entry) => {
    const layer = layerInfo(entry.rule.layer);
    return `
      <div class="chain-item">
        <div class="chain-index">${entry.order}</div>
        <div class="chain-card ${entry.primary ? 'is-primary' : ''} state-${escapeHTML(entry.state)}">
          <div class="chain-head">
            <div>
              <p class="chain-rule-title">${escapeHTML(entry.rule.name)}${entry.primary ? ' <span class="tag">主裁决</span>' : ''}</p>
              <div class="chain-rule-id">${escapeHTML(entry.rule.id)} · ${escapeHTML(entry.rule.source)}</div>
            </div>
            <div style="display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end">
              <span class="layer-pill" style="--layer-color:${escapeHTML(layer.color)}">${escapeHTML(layer.name)}</span>
              <span class="state-pill state-${escapeHTML(entry.state)}">${escapeHTML(chainStateText(entry.state))}</span>
            </div>
          </div>
          <p class="chain-statement">${escapeHTML(entry.rule.statement)}</p>
          <p class="chain-reason">${escapeHTML(entry.reason || entry.rule.reason || '')} · 优先级 ${entry.rule.priority} · 效果 ${escapeHTML(entry.rule.effect)}${entry.rule.non_disableable ? ' · 不可关闭' : ''}${entry.rule.locked ? ' · 平台锁定' : ''}</p>
        </div>
      </div>`;
  }).join('');
  $('#tab-chain').innerHTML = `
    <article class="panel-section">
      <div class="hero-decision">
        <div>
          <h2 class="hero-title">${escapeHTML(sample.title)}</h2>
          <p class="hero-narrative">${escapeHTML(sample.narrative || sample.scenario)}</p>
        </div>
        <div class="decision-stamp ${stampClass}">${escapeHTML(evaluation.decisionLabel)}</div>
      </div>
      <div class="decision-reason"><strong>裁决理由：</strong>${escapeHTML(evaluation.decisionReason)}</div>
      <div class="fact-grid">${facts.map(([label, value]) => `
        <div class="fact"><label>${escapeHTML(label)}</label><span class="fact-value">${escapeHTML(value)}</span></div>
      `).join('')}</div>
      <details class="override-box" style="margin-top:12px">
        <summary><strong>查看请求上下文 JSON</strong></summary>
        <pre style="white-space:pre-wrap;word-break:break-word;margin-bottom:0">${escapeHTML(JSON.stringify(sample.request.context || {}, null, 2))}</pre>
      </details>
    </article>
    ${relaxHTML ? `<article class="panel-section"><div class="section-title-row"><h2>降级与关闭请求</h2></div>${relaxHTML}</article>` : ''}
    ${overridesHTML ? `<article class="panel-section"><div class="section-title-row"><h2>被覆盖规则解释</h2></div>${overridesHTML}</article>` : ''}
    <article class="panel-section">
      <div class="section-title-row"><h2>完整覆盖链</h2><span class="small muted">按优先级从高到低排列</span></div>
      <div class="chain">${chainHTML}</div>
    </article>`;
}

async function loadRules(force = false) {
  if (state.rules.length && !force) return;
  const data = await api('/api/rules');
  state.rules = data.rules || [];
}

function ruleConditionText(rule) {
  if (rule.conditions && Object.keys(rule.conditions).length) {
    return JSON.stringify(rule.conditions);
  }
  return rule.requirement ? `门禁：${rule.requirement}` : '-';
}

function renderSources() {
  const panel = $('#tab-sources');
  const filters = [{ key: 'all', name: '全部来源' }, ...state.layers.map((layer) => ({ key: layer.key, name: layer.name }))];
  const rules = state.sourceFilter === 'all'
    ? state.rules
    : state.rules.filter((rule) => rule.layer === state.sourceFilter);

  const rows = rules.map((rule) => {
    const layer = layerInfo(rule.layer);
    const baselineLocked = rule.layer === 'platform_baseline' || rule.locked;
    const manageable = state.admin && (rule.layer === 'tenant_rule' || rule.layer === 'workflow_permission');
    let actions = '<span class="small muted">只读来源</span>';
    if (baselineLocked) {
      actions = '<button type="button" class="btn btn-danger btn-small" disabled title="平台底线规则不可直接删除">删除被禁止</button>';
    } else if (manageable) {
      actions = `
        <div style="display:flex;gap:6px;flex-wrap:wrap">
          <button type="button" class="btn btn-secondary btn-small" data-action="toggle" data-id="${escapeHTML(rule.id)}">${rule.enabled ? '停用' : '启用'}</button>
          <button type="button" class="btn btn-secondary btn-small" data-action="edit" data-id="${escapeHTML(rule.id)}">编辑</button>
          <button type="button" class="btn btn-danger btn-small" data-action="delete" data-id="${escapeHTML(rule.id)}">删除</button>
        </div>`;
    } else if (state.admin) {
      actions = '<span class="small muted">该层级走版本发布</span>';
    } else {
      actions = '<span class="small muted">切换管理员后管理</span>';
    }
    return `
      <tr>
        <td>
          <div class="rule-name">${baselineLocked ? '<span class="icon-lock" title="锁定底线">🔒</span> ' : ''}${escapeHTML(rule.name)}</div>
          <div class="chain-rule-id">${escapeHTML(rule.id)} · ${escapeHTML(rule.source)}</div>
          <div class="rule-statement small" style="margin-top:6px">${escapeHTML(rule.statement)}</div>
        </td>
        <td><span class="layer-pill" style="--layer-color:${escapeHTML(layer.color)}">${escapeHTML(layer.name)}</span></td>
        <td><strong>${rule.priority}</strong><br><span class="decision-badge decision-${rule.effect === 'deny' ? 'deny' : rule.effect === 'require' ? 'require' : rule.effect === 'allow' ? 'allow' : 'require'}">${escapeHTML(rule.effect)}</span></td>
        <td class="small"><code>${escapeHTML(ruleConditionText(rule))}</code><br>${rule.non_disableable ? '<span class="tag">不可关闭</span>' : ''}${rule.enabled ? '' : '<span class="tag">已停用</span>'}</td>
        <td class="small">${escapeHTML(rule.version || '-')}</td>
        <td>${actions}</td>
      </tr>`;
  }).join('');

  panel.innerHTML = `
    <article class="panel-section">
      <div class="section-title-row">
        <div>
          <h2>冲突来源与规则</h2>
          <p class="muted small">管理员可查看每条规则的来源、条件和版本；平台底线删除请求会被服务端拒绝并记录。</p>
        </div>
        ${state.admin ? '<button type="button" class="btn btn-primary btn-small" id="addRuleBtn">新增规则</button>' : ''}
      </div>
      <div class="source-filters">
        ${filters.map((filter) => `
          <button type="button" class="filter-btn ${state.sourceFilter === filter.key ? 'active' : ''}" data-filter="${escapeHTML(filter.key)}">${escapeHTML(filter.name)}</button>
        `).join('')}
      </div>
      <div class="table-wrap">
        <table>
          <thead><tr><th>规则与陈述</th><th>来源层级</th><th>优先级/效果</th><th>条件/门禁</th><th>版本</th><th>管理员操作</th></tr></thead>
          <tbody>${rows || '<tr><td colspan="6" class="loading">没有匹配规则</td></tr>'}</tbody>
        </table>
      </div>
    </article>`;

  $$('[data-filter]', panel).forEach((button) => {
    button.addEventListener('click', () => {
      state.sourceFilter = button.dataset.filter;
      renderSources();
    });
  });
  $('#addRuleBtn', panel)?.addEventListener('click', () => openRuleDialog(null));
  $$('[data-action]', panel).forEach((button) => {
    button.addEventListener('click', () => handleRuleAction(button.dataset.action, button.dataset.id));
  });
}

async function handleRuleAction(action, id) {
  const rule = state.rules.find((item) => item.id === id);
  if (!rule) return;
  try {
    if (action === 'toggle') {
      await api(`/api/admin/rules/${encodeURIComponent(id)}/toggle`, {
        method: 'POST',
        body: JSON.stringify({ enabled: !rule.enabled, reason: '页面切换启用状态', actor: 'web-admin' })
      });
      toast(`规则 ${id} 状态已更新并写入版本记录`);
    } else if (action === 'edit') {
      openRuleDialog(rule);
      return;
    } else if (action === 'delete') {
      if (!window.confirm(`确认删除可变规则 ${id}？删除动作会追加版本记录。`)) return;
      await api(`/api/admin/rules/${encodeURIComponent(id)}`, {
        method: 'DELETE',
        body: JSON.stringify({ reason: '控制台页面删除规则', actor: 'web-admin' })
      });
      toast(`规则 ${id} 已删除，版本记录已保留`);
    }
    await refreshRuleData();
  } catch (error) {
    toast(error.message, true);
  }
}

async function refreshRuleData() {
  await Promise.all([loadRules(true), loadVersions()]);
  renderSources();
  if (state.tab === 'versions') renderVersions();
  if (state.currentId) selectSample(state.currentId);
}

async function loadVersions() {
  const data = await api('/api/versions');
  state.versions = data.records || [];
}

function renderVersions() {
  const panel = $('#tab-versions');
  const records = [...state.versions].reverse();
  const items = records.map((record) => {
    const layer = layerInfo(record.layer);
    const snapshot = record.before || record.after;
    return `
      <article class="version-item">
        <div class="version-top">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <span class="version-id">${escapeHTML(record.id)}</span>
            <span class="action-pill action-${escapeHTML(record.action)}">${escapeHTML(record.action)}</span>
            <span class="layer-pill" style="--layer-color:${escapeHTML(layer.color)}">${escapeHTML(layer.name)}</span>
          </div>
          <span class="version-meta">${escapeHTML(formatTime(record.at))} · ${escapeHTML(record.actor)}</span>
        </div>
        <p class="small" style="margin:8px 0 0"><strong>${escapeHTML(record.rule_id)}</strong> · ${escapeHTML(record.reason || record.summary || '')}</p>
        <p class="version-meta" style="margin:6px 0 0">版本 ${escapeHTML(record.version || '-')}${record.checksum ? ` · checksum ${escapeHTML(record.checksum)}` : ''}${record.file ? ` · ${escapeHTML(record.file)}` : ''}</p>
        ${snapshot ? `<details style="margin-top:8px"><summary class="small muted">查看规则快照</summary><pre style="white-space:pre-wrap;word-break:break-word;background:#f8fafc;border:1px solid var(--line);border-radius:10px;padding:10px">${escapeHTML(JSON.stringify(snapshot, null, 2))}</pre></details>` : ''}
      </article>`;
  }).join('');
  panel.innerHTML = `
    <article class="panel-section">
      <div class="section-title-row">
        <div>
          <h2>规则变更版本记录</h2>
          <p class="muted small">所有创建、更新、删除均写入 <code>data/rule_versions.json</code>；平台底线种子版本不可由页面删除。</p>
        </div>
        <a class="btn btn-secondary btn-small" href="/api/versions" target="_blank" rel="noreferrer">打开 JSON</a>
      </div>
      <div class="version-list">${items || '<div class="loading">暂无版本记录</div>'}</div>
    </article>`;
}

const ruleDialog = $('#ruleDialog');

function openRuleDialog(rule) {
  $('#ruleForm').reset();
  $('#ruleEditId').value = rule ? rule.id : '';
  $('#ruleDialogTitle').textContent = rule ? `编辑规则 ${rule.id}` : '新增租户/工作流规则';
  $('#formRuleId').value = rule ? rule.id : '';
  $('#formRuleId').disabled = Boolean(rule);
  $('#formLayer').value = rule ? rule.layer : 'tenant_rule';
  $('#formLayer').disabled = Boolean(rule);
  $('#formName').value = rule?.name || '';
  $('#formStatement').value = rule?.statement || '';
  $('#formActions').value = rule ? (rule.actions || []).join(', ') : '';
  $('#formActions').disabled = Boolean(rule);
  $('#formEffect').value = rule?.effect || 'allow';
  $('#formPriority').value = rule?.priority || '';
  $('#formRequirement').value = rule?.requirement || '';
  $('#formReason').value = '';
  ruleDialog.showModal();
}

function closeRuleDialog() {
  ruleDialog.close();
}

$('#ruleDialogClose').addEventListener('click', closeRuleDialog);
$('#ruleDialogCancel').addEventListener('click', closeRuleDialog);

$('#ruleForm').addEventListener('submit', async (event) => {
  event.preventDefault();
  const editId = $('#ruleEditId').value;
  const reason = $('#formReason').value.trim();
  if (!reason) {
    toast('请填写变更原因，用于版本记录。', true);
    return;
  }
  const common = {
    name: $('#formName').value.trim(),
    statement: $('#formStatement').value.trim(),
    effect: $('#formEffect').value,
    priority: Number($('#formPriority').value) || 0,
    requirement: $('#formRequirement').value.trim(),
    reason,
    actor: 'web-admin'
  };
  try {
    if (editId) {
      await api(`/api/admin/rules/${encodeURIComponent(editId)}`, {
        method: 'PUT',
        body: JSON.stringify(common)
      });
      toast('规则已更新，版本记录已追加');
    } else {
      const actions = $('#formActions').value.split(/[,，]/).map((value) => value.trim()).filter(Boolean);
      if (!common.name || !common.statement || !$('#formRuleId').value.trim() || actions.length === 0) {
        toast('请完整填写 ID、名称、陈述和动作。', true);
        return;
      }
      await api('/api/admin/rules', {
        method: 'POST',
        body: JSON.stringify({
          id: $('#formRuleId').value.trim(),
          layer: $('#formLayer').value,
          ...common,
          actions
        })
      });
      toast('规则已创建，版本记录已追加');
    }
    ruleDialog.close();
    await refreshRuleData();
  } catch (error) {
    toast(error.message, true);
  }
});

function switchTab(tab) {
  state.tab = tab;
  $$('.tab').forEach((button) => button.classList.toggle('active', button.dataset.tab === tab));
  $$('.tab-panel').forEach((panel) => panel.classList.toggle('active', panel.id === `tab-${tab}`));
  if (tab === 'sources') {
    loadRules().then(renderSources).catch((error) => toast(error.message, true));
  }
  if (tab === 'versions') {
    loadVersions().then(renderVersions).catch((error) => toast(error.message, true));
  }
}

$$('.tab').forEach((button) => {
  button.addEventListener('click', () => switchTab(button.dataset.tab));
});

$('#roleToggle').addEventListener('click', async () => {
  const nextRole = state.admin ? 'viewer' : 'admin';
  try {
    await api('/api/session', { method: 'POST', body: JSON.stringify({ role: nextRole }) });
    state.admin = nextRole === 'admin';
    updateRoleBadge();
    toast(state.admin
      ? '已进入管理员视图：可变更租户/工作流规则；平台底线删除仍由服务端禁止。'
      : '已退出管理员视图。');
    if (state.tab === 'sources') renderSources();
  } catch (error) {
    toast(error.message, true);
  }
});

async function init() {
  try {
    await loadSession();
    await loadPriority();
    await loadSamples();
    await loadVersions();
  } catch (error) {
    $('#tab-chain').innerHTML = `<div class="error-panel">初始化失败：${escapeHTML(error.message)}</div>`;
  }
}

init();

'use strict';

const $ = (id) => document.getElementById(id);
const data = { state: null, edit: null, review: null, owner: null };
const addedSuggestions = new Set();
let toastTimer = null;

function node(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text !== undefined && text !== null) element.textContent = String(text);
  return element;
}

function add(parent, ...children) {
  for (const child of children) {
    if (child !== null && child !== undefined) parent.append(child);
  }
  return parent;
}

function clear(element) {
  element.replaceChildren();
}

function short(value, length = 72) {
  const text = String(value || '');
  return text.length > length ? text.slice(0, length - 1) + '…' : text;
}

function formatTime(value, withDate = true) {
  if (!value) return '时间未记录';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat('zh-CN', {
    month: withDate ? '2-digit' : undefined,
    day: withDate ? '2-digit' : undefined,
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date);
}

function formatLocalInput(value) {
  const date = value ? new Date(value) : new Date();
  if (Number.isNaN(date.getTime())) return '';
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

async function request(path, options = {}) {
  const config = { method: options.method || 'GET', headers: {} };
  if (options.body !== undefined) {
    config.headers['Content-Type'] = 'application/json';
    config.body = JSON.stringify(options.body);
  }
  const response = await fetch(path, config);
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = { error: `服务返回了非 JSON 响应（HTTP ${response.status}）` };
  }
  if (!response.ok) {
    const error = new Error(payload.error || `请求失败（HTTP ${response.status}）`);
    error.status = response.status;
    error.payload = payload;
    throw error;
  }
  return payload;
}

function showToast(message, isError = false) {
  const toast = $('toast');
  toast.textContent = message;
  toast.classList.toggle('is-error', isError);
  toast.hidden = false;
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => { toast.hidden = true; }, 4300);
}

function finishError(error) {
  if (error.payload?.conflicts?.length) {
    document.querySelectorAll('dialog[open]').forEach((dialog) => dialog.close());
    renderConflicts(error.payload.conflicts);
    showToast(error.message, true);
    return;
  }
  showToast(error.message || '操作失败', true);
}

function adoptState(payload) {
  if (payload?.state) data.state = payload.state;
}

function statusBadge(review) {
  const status = review?.status || 'draft';
  const labels = { draft: '草稿', approved: '已批准', reopened: '已重开' };
  return node('span', `status-badge status-${status}`, labels[status] || status);
}

function hypothesisByID(id) {
  return data.state?.hypotheses.find((item) => item.ID === id || item.id === id);
}

function ownerFor(kind, id) {
  return data.state?.owners.find((item) => item.targetKind === kind && item.targetId === id);
}

function confidenceBars(level) {
  const wrap = node('span', 'confidence');
  const score = { low: 1, medium: 2, high: 3 }[level] || 0;
  for (let i = 0; i < 3; i += 1) {
    const bar = node('span', i < score ? 'on' : '');
    wrap.append(bar);
  }
  return wrap;
}

function evidenceLinksFor(hypothesis) {
  const supporting = new Set(hypothesis.supportingEvidenceIds || []);
  const conflicting = new Set(hypothesis.conflictingEvidenceIds || []);
  for (const evidence of data.state?.evidence || []) {
    if ((evidence.supports || []).includes(hypothesis.id)) supporting.add(evidence.id);
    if ((evidence.contradicts || []).includes(hypothesis.id)) conflicting.add(evidence.id);
  }
  return {
    supporting: [...supporting].sort(),
    conflicting: [...conflicting].sort(),
  };
}

function actionButton(label, action, dataset = {}, danger = false) {
  const button = node('button', `button button-tiny${danger ? ' button-danger' : ''}`, label);
  button.type = 'button';
  button.dataset.action = action;
  for (const [key, value] of Object.entries(dataset)) button.dataset[key] = value;
  return button;
}

function render() {
  if (!data.state) return;
  const state = data.state;
  $('revision-chip').textContent = `修订 #${state.revision}`;
  $('incident-title').textContent = state.incident.title;
  $('incident-severity').textContent = state.incident.severity;
  $('incident-meta').textContent = `${state.incident.id} · ${state.incident.status} · 开始于 ${formatTime(state.incident.startedAt)}`;
  $('incident-summary').textContent = state.incident.summary;
  $('review-owner').textContent = state.incident.reviewOwner;
  $('review-owner-avatar').textContent = state.incident.reviewOwner.slice(0, 1);
  $('stat-timeline').textContent = state.timeline.length;
  $('stat-hypotheses').textContent = state.hypotheses.length;
  $('stat-evidence').textContent = state.evidence.length;
  $('stat-actions').textContent = state.actions.filter((item) => item.status !== '已完成').length;
  $('timeline-count').textContent = state.timeline.length;
  $('hypothesis-count').textContent = state.hypotheses.length;
  $('evidence-count').textContent = state.evidence.length;
  $('approval-count').textContent = state.approvals.length;
  renderSources();
  renderTimeline();
  renderHypotheses();
  renderEvidence();
  renderMock();
  renderActions();
  renderApprovals();
}

function renderSources() {
  const claims = $('source-claims');
  const nodes = $('affected-nodes');
  const datalist = $('source-options');
  clear(claims);
  clear(nodes);
  clear(datalist);

  const claimsSorted = [...data.state.sourceClaims].sort((a, b) => a.source.localeCompare(b.source));
  for (const claim of claimsSorted) {
    const card = node('div', 'source-claim');
    add(card,
      node('strong', '', claim.source),
      node('code', '', `v${claim.version}`),
      node('span', '', `${claim.affectedNodes.length} 个直接节点 · ${claim.evidenceId}`),
    );
    claims.append(card);
    const option = document.createElement('option');
    option.value = claim.source;
    datalist.append(option);
  }
  const labels = new Map(data.state.services.map((item) => [item.id, item.label]));
  for (const item of data.state.affectedNodes) {
    const pill = node('span', 'node-pill', labels.get(item.nodeId) || item.nodeId);
    pill.append(node('small', '', item.depth === 0 ? '直接' : `深度 ${item.depth}`));
    pill.title = `${item.nodeId} · 来源 ${item.sources.join(', ')}`;
    nodes.append(pill);
  }
  if (!data.state.affectedNodes.length) {
    nodes.append(node('span', 'empty-state', '尚无可计算节点'));
  }
}

function renderTimeline() {
  const list = $('timeline-list');
  clear(list);
  for (const event of data.state.timeline) {
    const status = event.review?.status || 'draft';
    const card = node('section', `card ${status === 'reopened' ? 'is-reopened' : status === 'approved' ? 'is-approved' : ''}`);
    const heading = node('div', 'card-heading');
    add(heading, node('span', 'id-pill', event.id), node('h3', '', event.title));
    add(card, add(node('div', 'card-top'), heading, statusBadge(event.review)));
    card.append(node('div', 'time-label', formatTime(event.occurredAt)));
    card.append(node('p', '', event.detail));
    const chips = node('div', 'chips');
    for (const evidenceID of event.evidenceIds) chips.append(node('span', 'chip chip-source', evidenceID));
    if (event.evidenceIds.length) card.append(chips);
    if (status === 'reopened') {
      card.append(node('div', 'reopen-note', event.review.reopenReason || '新证据到达，等待复核。'));
    }
    card.append(ownerRow('timeline', event.id));
    card.append(reviewActions('timeline', event.id, event.version, status));
    list.append(card);
  }
  if (!data.state.timeline.length) list.append(node('p', 'empty-state', '暂无时间线记录'));
}

function ownerRow(kind, id) {
  const owner = ownerFor(kind, id);
  const row = node('div', 'owner-row');
  const label = node('div', 'owner-label');
  if (owner) {
    label.append(node('span', 'owner-dot', owner.name.slice(0, 1)));
    add(label, node('span', '', '负责人 '), node('strong', '', owner.name), node('span', '', ` · ${owner.role}`));
  } else {
    label.append(node('span', 'owner-dot', '?'), node('span', '', '未指定负责人'));
  }
  const actions = node('div', 'owner-actions');
  if (owner) actions.append(statusBadge(owner.review));
  if (!owner) {
    actions.append(actionButton('指派', 'owner-edit', { kind, id }));
  } else if (owner.review.status === 'approved') {
    actions.append(actionButton('重开负责人', 'review', { kind: 'owner', id: owner.id, mode: 'reopen' }));
  } else {
    actions.append(actionButton('编辑', 'owner-edit', { kind, id }));
    actions.append(actionButton('批准', 'review', { kind: 'owner', id: owner.id, mode: 'approve' }));
  }
  return add(row, label, actions);
}

function reviewActions(kind, id, version, status) {
  const wrap = node('div', 'card-actions');
  if (status === 'approved') {
    wrap.append(actionButton('显式重开', 'review', { kind, id, mode: 'reopen' }, true));
  } else {
    wrap.append(actionButton('批准此段', 'review', { kind, id, mode: 'approve' }));
    wrap.append(actionButton('编辑', 'edit', { kind, id, version }));
  }
  return wrap;
}

function renderHypotheses() {
  const list = $('hypothesis-list');
  clear(list);
  for (const hypothesis of data.state.hypotheses) {
    const status = hypothesis.review?.status || 'draft';
    const links = evidenceLinksFor(hypothesis);
    const card = node('section', `card ${status === 'reopened' ? 'is-reopened' : status === 'approved' ? 'is-approved' : ''}`);
    const heading = node('div', 'card-heading');
    add(heading, node('span', 'id-pill', hypothesis.id), node('h3', '', hypothesis.statement));
    add(card, add(node('div', 'card-top'), heading, statusBadge(hypothesis.review)));

    const score = node('div', 'score-row');
    add(score, node('span', 'score-label', '置信度'), confidenceBars(hypothesis.confidence),
      node('span', 'chip', hypothesis.confidence === 'high' ? '高' : hypothesis.confidence === 'medium' ? '中' : '低'));
    card.append(score);

    const chips = node('div', 'chips');
    for (const id of links.supporting) chips.append(node('span', 'chip chip-support', `支持 ${id}`));
    for (const id of links.conflicting) chips.append(node('span', 'chip chip-conflict', `反证 ${id}`));
    card.append(chips);

    if (links.supporting.length && links.conflicting.length) {
      const pair = node('div', 'conflict-pair');
      const support = node('div', 'conflict-pair-row');
      add(support, node('span', '', '支持'), node('p', '', links.supporting.join('、')));
      const conflict = node('div', 'conflict-pair-row');
      add(conflict, node('span', '', '反证'), node('p', '', links.conflicting.join('、')));
      add(pair, support, conflict);
      card.append(pair);
    }
    if (status === 'reopened') {
      card.append(node('div', 'reopen-note', hypothesis.review.reopenReason || '需要结合新证据重新核对。'));
    }
    card.append(ownerRow('hypothesis', hypothesis.id));
    card.append(reviewActions('hypothesis', hypothesis.id, hypothesis.version, status));
    list.append(card);
  }
  if (!data.state.hypotheses.length) list.append(node('p', 'empty-state', '暂无原因假设'));
}

function renderEvidence() {
  const focus = $('conflict-focus');
  const list = $('evidence-list');
  clear(focus);
  clear(list);

  for (const hypothesis of data.state.hypotheses) {
    const links = evidenceLinksFor(hypothesis);
    if (!links.supporting.length || !links.conflicting.length) continue;
    const item = node('div', 'conflict-focus-item');
    add(item,
      node('strong', '', `${hypothesis.id} 同时存在支持与反证`),
      node('div', '', `支持 ${links.supporting.join('、')}；反证 ${links.conflicting.join('、')}`),
    );
    focus.append(item);
  }

  const ordered = [...data.state.evidence].sort((a, b) => {
    const left = (b.contradicts?.length || 0) > 0 ? 1 : 0;
    const right = (a.contradicts?.length || 0) > 0 ? 1 : 0;
    if (left !== right) return left - right;
    return String(b.recordedAt).localeCompare(String(a.recordedAt));
  });
  for (const evidence of ordered) {
    const isConflict = (evidence.contradicts?.length || 0) > 0;
    const card = node('section', `card${isConflict ? ' is-conflict' : ''}${evidence.status === 'stale' ? ' is-reopened' : ''}`);
    const heading = node('div', 'card-heading');
    add(heading, node('span', 'id-pill', evidence.id), node('h3', '', evidence.title));
    const badge = node('span', `status-badge ${evidence.status === 'stale' ? 'status-stale' : isConflict ? 'status-stale' : 'status-active'}`,
      evidence.status === 'stale' ? '旧版本 · 仅存档' : isConflict ? '含反证' : '当前版本');
    add(card, add(node('div', 'card-top'), heading, badge));
    card.append(node('div', 'time-label', `观察 ${formatTime(evidence.observedAt)}`));
    card.append(node('p', '', evidence.detail));
    const meta = node('div', 'evidence-meta');
    add(meta, node('span', 'chip chip-source', `${evidence.source}@v${evidence.sourceVersion}`));
    for (const id of evidence.supports) meta.append(node('span', 'chip chip-support', `支持 ${id}`));
    for (const id of evidence.contradicts) meta.append(node('span', 'chip chip-conflict', `反驳 ${id}`));
    for (const id of evidence.timelineRefs) meta.append(node('span', 'chip', `时间点 ${id}`));
    card.append(meta);
    if (evidence.affectedNodes.length) {
      const nodeChips = node('div', 'chips');
      for (const id of evidence.affectedNodes) nodeChips.append(node('span', 'chip', `节点 ${id}`));
      card.append(nodeChips);
    }
    list.append(card);
  }
  if (!data.state.evidence.length) list.append(node('p', 'empty-state', '暂无证据'));
}

function renderMock() {
  const content = $('mock-content');
  clear(content);
  const summary = data.state.mock;
  if (!summary) {
    content.append(node('p', 'empty-state', '点击“生成 mock 摘要”，由本地规则生成摘要和建议动作。'));
    return;
  }
  content.append(node('p', 'mock-summary', summary.summary));
  if (summary.highlights?.length) {
    const list = node('ul', 'mock-highlights');
    for (const item of summary.highlights) list.append(node('li', '', item));
    content.append(list);
  }
  const suggestions = node('div', 'suggestion-list');
  (summary.suggestedActions || []).forEach((item, index) => {
    const row = node('div', 'suggestion');
    const copy = node('div');
    add(copy, node('strong', '', item.title), node('p', '', `${item.suggestedOwner} · ${item.priority}优先级 · ${item.detail}`));
    const button = actionButton(addedSuggestions.has(index) ? '已加入' : '加入行动项', 'add-suggestion', { index });
    button.disabled = addedSuggestions.has(index);
    add(row, copy, button);
    suggestions.append(row);
  });
  content.append(suggestions);
  content.append(node('p', 'form-note', `生成器 ${summary.source} · ${formatTime(summary.generatedAt)}`));
}

function renderActions() {
  const list = $('action-list');
  clear(list);
  for (const action of data.state.actions) {
    const status = action.review?.status || 'draft';
    const card = node('section', `action-item${status === 'reopened' ? ' is-reopened' : ''}`);
    const top = node('div', 'action-top');
    add(top, node('strong', '', `${action.id} · ${action.title}`), statusBadge(action.review));
    card.append(top);
    if (action.detail) card.append(node('p', '', action.detail));
    const meta = node('div', 'action-meta');
    meta.append(node('span', 'status-pill', action.status));
    meta.append(node('span', '', `负责人 ${action.owner || '未指定'}`));
    meta.append(node('span', '', action.dueDate ? `截止 ${action.dueDate}` : '未设截止日'));
    if (action.hypothesisId) meta.append(node('span', '', `关联 ${action.hypothesisId}`));
    card.append(meta);
    if (status === 'reopened') {
      card.append(node('div', 'reopen-note', action.review.reopenReason || '该行动项等待重新确认。'));
    }
    card.append(reviewActions('action', action.id, action.version, status));
    list.append(card);
  }
  if (!data.state.actions.length) list.append(node('p', 'empty-state', '暂无行动项'));
}

function renderApprovals() {
  const list = $('approval-list');
  clear(list);
  const labels = { hypothesis: '假设', timeline: '时间线', owner: '负责人', action: '行动项' };
  const records = [...data.state.approvals].reverse().slice(0, 8);
  for (const approval of records) {
    const item = node('div', 'approval-item');
    add(item,
      node('strong', '', `${labels[approval.targetKind] || approval.targetKind} ${approval.targetId} · ${short(approval.targetLabel, 42)}`),
      node('span', '', `${approval.approvedBy} 批准于 ${formatTime(approval.approvedAt)} · 版本 ${approval.itemVersion}`),
      node('code', '', `${approval.id} · ${approval.contentHash.slice(0, 14)}…`),
    );
    item.title = Object.entries(approval.contentSnapshot || {})
      .map(([key, value]) => `${key}: ${value}`).join('\n');
    list.append(item);
  }
  if (!records.length) list.append(node('p', 'empty-state', '尚无批准记录'));
}

function conflictValue(value) {
  if (value === null || value === undefined) return '—';
  if (typeof value === 'string') return value;
  return JSON.stringify(value);
}

function renderConflicts(conflicts) {
  const panel = $('conflict-panel');
  const list = $('conflict-list');
  clear(list);
  for (const conflict of conflicts) {
    const group = node('div', 'conflict-group');
    group.append(node('h3', '', `${conflict.kind} · ${conflict.id} · ${conflict.label}`));
    const table = node('table', 'conflict-table');
    const head = document.createElement('thead');
    const headRow = document.createElement('tr');
    for (const title of ['字段', '本次提交', '当前最新', '原因']) {
      headRow.append(node('th', '', title));
    }
    head.append(headRow);
    const body = document.createElement('tbody');
    for (const field of conflict.fields) {
      const row = document.createElement('tr');
      add(row,
        node('td', '', field.field),
        node('td', '', conflictValue(field.submitted)),
        node('td', '', conflictValue(field.current)),
        node('td', '', field.reason),
      );
      body.append(row);
    }
    add(table, head, body);
    group.append(table);
    list.append(group);
  }
  panel.hidden = false;
  panel.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function hideConflicts() {
  $('conflict-panel').hidden = true;
}

function itemFor(kind, id) {
  if (kind === 'hypothesis') return data.state.hypotheses.find((item) => item.id === id);
  if (kind === 'timeline') return data.state.timeline.find((item) => item.id === id);
  if (kind === 'owner') return data.state.owners.find((item) => item.id === id);
  if (kind === 'action') return data.state.actions.find((item) => item.id === id);
  return null;
}

function itemLabel(kind, item) {
  if (kind === 'hypothesis') return `${item.id} · ${short(item.statement, 70)}`;
  if (kind === 'timeline') return `${item.id} · ${item.title}`;
  if (kind === 'owner') return `${item.name} · ${item.role}`;
  if (kind === 'action') return `${item.id} · ${item.title}`;
  return '';
}

function openEvidenceDialog() {
  const form = $('evidence-form');
  form.reset();
  form.elements.observedAt.value = formatLocalInput();
  fillChecks($('evidence-supports'), data.state.hypotheses.map((item) => [item.id, `${item.id} ${short(item.statement, 36)}`]));
  fillChecks($('evidence-contradicts'), data.state.hypotheses.map((item) => [item.id, `${item.id} ${short(item.statement, 36)}`]));
  fillChecks($('evidence-timeline'), data.state.timeline.map((item) => [item.id, `${item.id} ${item.title}`]));
  fillChecks($('evidence-nodes'), data.state.services.map((item) => [item.id, item.label]));
  $('evidence-dialog').showModal();
}

function fillChecks(container, options) {
  clear(container);
  for (const [value, label] of options) {
    const wrapper = node('label', 'check-option');
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.value = value;
    wrapper.append(input, node('span', '', label));
    container.append(wrapper);
  }
}

function checkedValues(container) {
  return [...container.querySelectorAll('input[type="checkbox"]:checked')].map((input) => input.value);
}

function addFormField(container, config) {
  const field = node('label', `field${config.span ? ' field-span-2' : ''}`);
  field.append(node('span', '', config.label));
  let input;
  if (config.type === 'textarea') {
    input = document.createElement('textarea');
    input.rows = config.rows || 3;
  } else if (config.type === 'select') {
    input = document.createElement('select');
    for (const [value, label] of config.options) {
      const option = document.createElement('option');
      option.value = value;
      option.textContent = label;
      input.append(option);
    }
  } else {
    input = document.createElement('input');
    input.type = config.type || 'text';
  }
  input.name = config.name;
  input.required = Boolean(config.required);
  if (config.maxlength) input.maxLength = config.maxlength;
  if (config.value !== undefined && config.value !== null) input.value = config.value;
  field.append(input);
  container.append(field);
}

function openEditDialog(kind, id) {
  const item = itemFor(kind, id);
  if (!item) return;
  if (item.review?.status === 'approved') {
    showToast('已批准内容不能直接编辑，请先显式重开。', true);
    return;
  }
  data.edit = { kind, id, version: item.version };
  const fields = $('edit-fields');
  clear(fields);
  $('edit-title').textContent = `编辑 ${itemLabel(kind, item)}`;
  $('edit-version-note').textContent = `条目版本 ${item.version}。保存时按此版本检测并发冲突。`;

  if (kind === 'timeline') {
    addFormField(fields, { name: 'occurredAt', label: '发生时间', type: 'datetime-local', value: formatLocalInput(item.occurredAt), required: true, span: true });
    addFormField(fields, { name: 'title', label: '标题', value: item.title, required: true, span: true, maxlength: 160 });
    addFormField(fields, { name: 'detail', label: '详情', type: 'textarea', value: item.detail, span: true, maxlength: 2000 });
  } else if (kind === 'hypothesis') {
    addFormField(fields, { name: 'statement', label: '假设陈述', type: 'textarea', value: item.statement, required: true, span: true, maxlength: 1000 });
    addFormField(fields, { name: 'confidence', label: '置信度', type: 'select', value: item.confidence, required: true, span: true,
      options: [['low', '低'], ['medium', '中'], ['high', '高']] });
  } else if (kind === 'owner') {
    addFormField(fields, { name: 'name', label: '姓名', value: item.name, required: true, maxlength: 80 });
    addFormField(fields, { name: 'role', label: '职责', value: item.role, required: true, maxlength: 120 });
  } else if (kind === 'action') {
    addFormField(fields, { name: 'title', label: '标题', value: item.title, required: true, span: true, maxlength: 160 });
    addFormField(fields, { name: 'detail', label: '说明', type: 'textarea', value: item.detail, span: true, maxlength: 1000 });
    addFormField(fields, { name: 'owner', label: '负责人', value: item.owner, maxlength: 80 });
    addFormField(fields, { name: 'dueDate', label: '截止日期', type: 'date', value: item.dueDate });
    addFormField(fields, { name: 'status', label: '状态', type: 'select', value: item.status,
      options: [['待开始', '待开始'], ['进行中', '进行中'], ['已完成', '已完成'], ['已阻塞', '已阻塞']] });
    addFormField(fields, { name: 'hypothesisId', label: '关联假设', type: 'select', value: item.hypothesisId || '',
      options: [['', '不关联'], ...data.state.hypotheses.map((h) => [h.id, h.id])] });
  }
  $('edit-dialog').showModal();
}

function openReviewDialog(kind, id, mode) {
  const item = itemFor(kind, id);
  if (!item) return;
  data.review = { kind, id, version: item.version, mode };
  const dialog = $('review-dialog');
  const form = $('review-form');
  form.reset();
  form.elements.approvedBy.value = data.state.incident.reviewOwner;
  dialog.classList.toggle('mode-reopen', mode === 'reopen');
  dialog.classList.toggle('mode-approve', mode === 'approve');
  $('review-title').textContent = mode === 'reopen' ? '显式重开条目' : '批准条目';
  $('review-target').textContent = `${mode === 'reopen' ? '重开' : '批准'}：${itemLabel(kind, item)} · 当前版本 ${item.version}`;
  $('review-submit').textContent = mode === 'reopen' ? '确认重开' : '确认批准';
  form.elements.reason.required = mode === 'reopen';
  form.elements.approvedBy.required = mode === 'approve';
  dialog.showModal();
}

function openOwnerDialog(kind, id) {
  const owner = ownerFor(kind, id);
  if (owner?.review?.status === 'approved') {
    showToast('已批准负责人不能直接替换，请先显式重开。', true);
    return;
  }
  data.owner = { kind, id, version: owner?.version || 0 };
  const form = $('owner-form');
  form.reset();
  form.elements.name.value = owner?.name || '';
  form.elements.role.value = owner?.role || '';
  $('owner-title').textContent = owner ? `调整负责人 · ${id}` : `指派负责人 · ${id}`;
  $('owner-dialog').showModal();
}

function openActionDialog() {
  const form = $('action-form');
  form.reset();
  form.elements.owner.value = data.state.incident.reviewOwner;
  const select = $('action-hypothesis');
  clear(select);
  const none = document.createElement('option');
  none.value = '';
  none.textContent = '不关联';
  select.append(none);
  for (const hypothesis of data.state.hypotheses) {
    const option = document.createElement('option');
    option.value = hypothesis.id;
    option.textContent = `${hypothesis.id} · ${short(hypothesis.statement, 50)}`;
    select.append(option);
  }
  $('action-dialog').showModal();
}

function toISO(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toISOString();
}

$('evidence-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const observedAt = toISO(form.elements.observedAt.value);
  const body = {
    title: form.elements.title.value,
    detail: form.elements.detail.value,
    source: form.elements.source.value,
    sourceVersion: Number(form.elements.sourceVersion.value),
    observedAt,
    supports: checkedValues($('evidence-supports')),
    contradicts: checkedValues($('evidence-contradicts')),
    timelineRefs: checkedValues($('evidence-timeline')),
    affectedNodes: checkedValues($('evidence-nodes')),
  };
  try {
    const payload = await request('/api/evidence', { method: 'POST', body });
    adoptState(payload);
    hideConflicts();
    render();
    $('evidence-dialog').close();
    const reopened = payload.reopened || [];
    const reopenedText = reopened.length ? `；仅重开 ${reopened.map((item) => item.id).join('、')}` : '';
    const warningText = payload.warnings?.length ? `。${payload.warnings.join(' ')}` : '';
    showToast(`已记录证据 ${payload.evidence.id}${reopenedText}${warningText}`);
  } catch (error) {
    finishError(error);
  }
});

$('edit-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  if (!data.edit) return;
  const fields = {};
  const formData = new FormData(event.currentTarget);
  for (const [name, value] of formData.entries()) fields[name] = String(value);
  if (fields.occurredAt) fields.occurredAt = toISO(fields.occurredAt);
  try {
    const payload = await request('/api/edits', {
      method: 'POST',
      body: { updates: [{ ...data.edit, fields }] },
    });
    adoptState(payload);
    hideConflicts();
    render();
    $('edit-dialog').close();
    showToast('修改已保存，条目版本已递增。');
  } catch (error) {
    finishError(error);
  }
});

$('review-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  if (!data.review) return;
  const form = event.currentTarget;
  const isReopen = data.review.mode === 'reopen';
  const body = {
    kind: data.review.kind,
    id: data.review.id,
    expectedVersion: data.review.version,
  };
  if (isReopen) body.reason = form.elements.reason.value;
  else {
    body.approvedBy = form.elements.approvedBy.value;
    body.note = form.elements.note.value;
  }
  try {
    const payload = await request(isReopen ? '/api/reopen' : '/api/approvals', { method: 'POST', body });
    adoptState(payload);
    hideConflicts();
    render();
    $('review-dialog').close();
    showToast(isReopen ? '条目已显式重开，原批准快照仍保留。' : '条目已批准并写入 JSON 批准快照。');
  } catch (error) {
    finishError(error);
  }
});

$('owner-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  if (!data.owner) return;
  const form = event.currentTarget;
  try {
    const payload = await request('/api/owners', {
      method: 'POST',
      body: {
        targetKind: data.owner.kind,
        targetId: data.owner.id,
        name: form.elements.name.value,
        role: form.elements.role.value,
        expectedVersion: data.owner.version,
      },
    });
    adoptState(payload);
    hideConflicts();
    render();
    $('owner-dialog').close();
    showToast(`负责人已保存：${payload.owner.name} · ${payload.owner.role}`);
  } catch (error) {
    finishError(error);
  }
});

$('action-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  try {
    const payload = await request('/api/actions', {
      method: 'POST',
      body: {
        title: form.elements.title.value,
        detail: form.elements.detail.value,
        owner: form.elements.owner.value,
        dueDate: form.elements.dueDate.value,
        hypothesisId: form.elements.hypothesisId.value,
      },
    });
    adoptState(payload);
    hideConflicts();
    render();
    $('action-dialog').close();
    showToast(`行动项 ${payload.action.id} 已写入 JSON。`);
  } catch (error) {
    finishError(error);
  }
});

$('mock-button').addEventListener('click', async () => {
  try {
    const payload = await request('/api/mock-summary', { method: 'POST', body: {} });
    addedSuggestions.clear();
    adoptState(payload);
    render();
    showToast('已由本地 mock 规则生成过程摘要与待跟进动作。');
  } catch (error) {
    finishError(error);
  }
});

async function addSuggestion(index) {
  const suggestion = data.state.mock?.suggestedActions?.[index];
  if (!suggestion) return;
  const due = new Date();
  due.setDate(due.getDate() + 14);
  const dueDate = due.toISOString().slice(0, 10);
  try {
    const payload = await request('/api/actions', {
      method: 'POST',
      body: {
        title: suggestion.title,
        detail: suggestion.detail,
        owner: suggestion.suggestedOwner,
        dueDate,
        hypothesisId: suggestion.hypothesisId || '',
      },
    });
    addedSuggestions.add(index);
    adoptState(payload);
    render();
    showToast(`建议已转为行动项 ${payload.action.id}。`);
  } catch (error) {
    finishError(error);
  }
}

document.addEventListener('click', (event) => {
  const closeButton = event.target.closest('[data-close]');
  if (closeButton) {
    const dialog = $(closeButton.dataset.close);
    if (dialog?.open) dialog.close();
    return;
  }
  const button = event.target.closest('[data-action]');
  if (!button || button.disabled) return;
  const { action, kind, id, mode, index } = button.dataset;
  if (action === 'edit') openEditDialog(kind, id);
  if (action === 'review') openReviewDialog(kind, id, mode);
  if (action === 'owner-edit') openOwnerDialog(kind, id);
  if (action === 'add-suggestion') addSuggestion(Number(index));
});

$('add-evidence-button').addEventListener('click', openEvidenceDialog);
$('add-action-button').addEventListener('click', openActionDialog);
$('dismiss-conflicts').addEventListener('click', hideConflicts);

async function load() {
  try {
    data.state = await request('/api/state');
    render();
  } catch (error) {
    showToast(`无法载入复盘：${error.message}`, true);
    $('incident-title').textContent = '复盘载入失败';
  }
}

load();

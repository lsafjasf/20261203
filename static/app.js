let state = { mappings: { current: 0, versions: [] }, changes: [], impacts: [], gaps: [], manualChecks: [], naMarks: [], releases: [] };

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || 'GET',
    headers: { 'Content-Type': 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) {
    const err = new Error(data.error || (data.blockers || []).join('; ') || res.statusText);
    err.data = data;
    throw err;
  }
  return data;
}

function toast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.style.display = 'block';
  setTimeout(() => { el.style.display = 'none'; }, 3000);
}

function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
}

async function refresh() {
  state = await api('/api/state');
  renderAll();
}

function renderAll() {
  renderSources();
  renderImpacts();
  renderGaps();
  renderRelease();
  renderVersions();
  renderSuggestions();
}

async function renderSources() {
  const sources = await api('/api/mock/change-sources');
  const imported = new Set(state.changes.map(c => c.id));
  document.querySelector('#sources tbody').innerHTML = sources.map(s =>
    '<tr><td>' + esc(s.id) + '</td><td>' + esc(s.title) + '</td><td>' + esc(s.source) + '</td>' +
    '<td>' + esc((s.roles || []).join('、')) + '</td><td>' +
    (imported.has(s.id)
      ? '<span class="tag ok">已导入</span>'
      : '<button onclick="importChange(\'' + esc(s.id) + '\')">导入并计算影响</button>') +
    '</td></tr>').join('');
  window._sources = sources;
}

async function importChange(id) {
  const s = window._sources.find(x => x.id === id);
  try {
    await api('/api/changes', 'POST', { id: s.id, title: s.title, source: s.source, roles: s.roles });
    toast('已导入 ' + id);
    await refresh();
  } catch (e) { toast('导入失败：' + e.message); }
}

function renderImpacts() {
  const naKeys = new Set(state.naMarks.map(m => m.itemKey));
  const checksByItem = {};
  for (const c of state.manualChecks) {
    (checksByItem[c.itemKey] = checksByItem[c.itemKey] || []).push(c);
  }
  const rows = state.impacts.map(it => {
    const na = naKeys.has(it.key);
    const checks = (checksByItem[it.key] || []).map(c =>
      '<li><label><input type="checkbox" ' + (c.done ? 'checked' : '') +
      ' onchange="toggleCheck(\'' + esc(c.id) + '\', this.checked)"> ' + esc(c.text) + '</label></li>').join('');
    const srcs = it.sources.map(s => esc(s.role) + ' / ' + esc(s.process)).join('<br>');
    return '<tr><td>' + esc(it.changeId) + '</td>' +
      '<td>' + esc(it.asset) + (na ? ' <span class="tag na">不适用</span>' : '') + '</td>' +
      '<td>' + esc(it.config) + '</td><td>' + srcs + '</td><td>v' + it.mappingVersion + '</td>' +
      '<td><ul style="margin:0;padding-left:16px">' + checks + '</ul>' +
      '<button onclick="addCheck(\'' + esc(it.key) + '\')">+ 检查项</button></td>' +
      '<td>' + (na
        ? '<button onclick="removeNA(\'' + esc(it.key) + '\')">取消不适用</button>'
        : '<button onclick="markNA(\'' + esc(it.key) + '\')">标记不适用</button>') + '</td></tr>';
  });
  document.querySelector('#impacts tbody').innerHTML =
    rows.join('') || '<tr><td colspan="7" class="muted">暂无影响项，请先从变更来源导入。</td></tr>';
}

async function addCheck(itemKey) {
  const text = prompt('人工检查项内容：');
  if (!text) return;
  await api('/api/manual-checks', 'POST', { itemKey: itemKey, text: text });
  await refresh();
}

async function toggleCheck(id, done) {
  await api('/api/manual-checks/toggle', 'POST', { id: id, done: done });
  await refresh();
}

async function markNA(itemKey) {
  const reason = prompt('不适用原因：') || '';
  await api('/api/na-marks', 'POST', { itemKey: itemKey, reason: reason });
  await refresh();
}

async function removeNA(itemKey) {
  await api('/api/na-marks/remove', 'POST', { itemKey: itemKey });
  await refresh();
}

function renderGaps() {
  const rows = state.gaps.map(g =>
    '<tr><td>' + esc(g.changeId) + '</td><td>' + esc(g.kind) + '</td>' +
    '<td>' + esc(g.role) + '</td><td>' + esc(g.process || '-') + '</td>' +
    '<td><span class="tag ' + esc(g.status) + '">' +
    (g.status === 'open' ? '未处理' : '已确认例外') + '</span>' +
    (g.confirmedBy ? ' <span class="muted">by ' + esc(g.confirmedBy) + '</span>' : '') + '</td>' +
    '<td>' + (g.status === 'open'
      ? '<button onclick="confirmGap(\'' + esc(g.id) + '\')">确认例外</button>'
      : '') + '</td></tr>');
  document.querySelector('#gaps tbody').innerHTML =
    rows.join('') || '<tr><td colspan="6" class="muted">无缺口。</td></tr>';
}

async function confirmGap(id) {
  const by = prompt('确认人：');
  if (!by) return;
  await api('/api/gaps/confirm', 'POST', { id: id, confirmedBy: by });
  toast('已确认例外');
  await refresh();
}

function renderRelease() {
  const box = document.getElementById('release');
  box.innerHTML = state.changes.map(c => {
    const open = state.gaps.filter(g => g.changeId === c.id && g.status === 'open').length;
    return '<div style="margin:4px 0">' + esc(c.id) + ' ' + esc(c.title) +
      ' <button onclick="release(\'' + esc(c.id) + '\')">发布</button>' +
      (open > 0 ? ' <span class="tag blocked">' + open + ' 个未处理缺口</span>'
                : ' <span class="tag ok">可发布</span>') + '</div>';
  }).join('') || '<span class="muted">暂无变更。</span>';
  const rows = state.releases.map(r =>
    '<tr><td>' + esc(r.changeId) + '</td><td>' + esc(r.at) + '</td>' +
    '<td><span class="tag ' + (r.ok ? 'ok' : 'blocked') + '">' + (r.ok ? '成功' : '被阻断') + '</span></td>' +
    '<td>' + esc((r.blockers || []).join('；')) + '</td><td>v' + r.mappingVersion + '</td></tr>');
  document.querySelector('#releases tbody').innerHTML =
    rows.join('') || '<tr><td colspan="5" class="muted">暂无发布记录。</td></tr>';
}

async function release(changeId) {
  try {
    await api('/api/release', 'POST', { changeId: changeId });
    toast('发布成功');
  } catch (e) {
    toast('发布被阻断：' + ((e.data && e.data.blockers || []).join('；') || e.message));
  }
  await refresh();
}

function renderVersions() {
  const ms = state.mappings;
  document.getElementById('mappingMeta').textContent = '当前版本：v' + ms.current;
  const rows = (ms.versions || []).map(v =>
    '<tr><td>v' + v.version + (v.version === ms.current ? '（当前）' : '') + '</td>' +
    '<td>' + esc(v.createdAt || '') + '</td><td>' + esc(v.note) + '</td>' +
    '<td>' + (v.entries || []).length + '</td>' +
    '<td>' + (v.version === ms.current ? ''
      : '<button onclick="rollback(' + v.version + ')">回滚到此版本</button>') + '</td></tr>');
  document.querySelector('#versions tbody').innerHTML = rows.join('');
}

async function rollback(version) {
  if (!confirm('回滚到映射 v' + version + ' 并恢复对应影响？')) return;
  await api('/api/mappings/rollback', 'POST', { version: version });
  toast('已回滚到 v' + version);
  await refresh();
}

async function renderSuggestions() {
  const list = await api('/api/mock/config-suggestions');
  document.querySelector('#suggestions tbody').innerHTML = list.map(s =>
    '<tr><td>' + esc(s.role) + '</td><td>' + esc(s.process) + '</td>' +
    '<td>' + esc(s.config) + '</td><td>' + esc(s.asset) + '</td><td>' + esc(s.reason) + '</td></tr>').join('');
}

async function createMapping() {
  let entries;
  try {
    entries = JSON.parse(document.getElementById('newEntries').value);
  } catch (e) {
    toast('JSON 解析失败：' + e.message);
    return;
  }
  try {
    await api('/api/mappings', 'POST', { note: document.getElementById('newNote').value, entries: entries });
    toast('新映射版本已发布并重算影响');
    await refresh();
  } catch (e) { toast('失败：' + e.message); }
}

async function recalculate() {
  await api('/api/recalculate', 'POST', {});
  toast('已重新计算（已确认例外保留）');
  await refresh();
}

refresh().catch(e => toast('加载失败：' + e.message));

"use strict";

const state = {
  dashboard: null,
  selectedId: null,
  filter: "all",
  search: "",
  busy: false,
  autoExplained: new Set(),
};

const statusLabels = {
  fresh: "CACHE FRESH",
  stale: "AFFECTED",
  invalidated: "CACHE INVALID",
  missing: "NOT GENERATED",
};

const el = {
  snapshotLabel: document.getElementById("snapshot-label"),
  symbolCount: document.getElementById("symbol-count"),
  symbolList: document.getElementById("symbol-list"),
  search: document.getElementById("symbol-search"),
  detail: document.getElementById("detail-pane"),
  dependencyList: document.getElementById("dependency-list"),
  dependencyDigest: document.getElementById("dependency-digest"),
  upgradeName: document.getElementById("upgrade-name"),
  upgradeVersion: document.getElementById("upgrade-version"),
  upgradeForm: document.getElementById("upgrade-form"),
  affectedList: document.getElementById("affected-list"),
  affectedCount: document.getElementById("affected-count"),
  regenerate: document.getElementById("regenerate-button"),
  eventList: document.getElementById("event-list"),
  reindex: document.getElementById("reindex-button"),
  statFresh: document.getElementById("stat-fresh"),
  statStale: document.getElementById("stat-stale"),
  statNotes: document.getElementById("stat-notes"),
  toast: document.getElementById("toast"),
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", Accept: "application/json" },
    ...options,
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || `请求失败 (${response.status})`);
  }
  return payload;
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function shortHash(value, length = 10) {
  if (!value) return "—";
  return value.length > length ? `${value.slice(0, length)}…` : value;
}

function formatTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

function statusOf(item) {
  if (!item.explanation) return "missing";
  return item.explanation.status || "missing";
}

function statusLabel(status) {
  return statusLabels[status] || status.toUpperCase();
}

let toastTimer;
function toast(message, kind = "ok") {
  clearTimeout(toastTimer);
  el.toast.textContent = message;
  el.toast.className = `toast show ${kind === "error" ? "error" : ""}`;
  toastTimer = setTimeout(() => {
    el.toast.className = "toast";
  }, 3400);
}

async function refreshDashboard(options = {}) {
  const dashboard = await api("/api/dashboard");
  state.dashboard = dashboard;
  const symbols = dashboard.symbols || [];
  if (!state.selectedId || !symbols.some((item) => item.symbol.id === state.selectedId)) {
    state.selectedId = symbols.length ? symbols[0].symbol.id : null;
  }
  renderAll();
  if (options.autoExplain !== false) {
    await ensureSelectionExplained();
  }
}

function renderAll() {
  renderHeader();
  renderSidebar();
  renderDetail();
  renderInspector();
}

function renderHeader() {
  const dashboard = state.dashboard;
  if (!dashboard) return;
  const snapshot = dashboard.snapshot;
  const revision = snapshot ? snapshot.revision : 0;
  const snapshotId = snapshot ? snapshot.id : "—";
  el.snapshotLabel.textContent = `${snapshotId} · rev ${revision} · gen ${dashboard.generation}`;
  el.snapshotLabel.title = dashboard.workspace;
  el.symbolCount.textContent = dashboard.stats.symbols;
  el.statFresh.textContent = dashboard.stats.fresh;
  el.statStale.textContent = dashboard.stats.stale + dashboard.stats.invalidated;
  el.statNotes.textContent = dashboard.stats.manualNotes;
}

function renderSidebar() {
  if (!state.dashboard) return;
  const filter = state.filter;
  const query = state.search.trim().toLowerCase();
  const items = state.dashboard.symbols.filter((item) => {
    const status = statusOf(item);
    if (filter !== "all") {
      if (filter === "stale" && !(status === "stale" || status === "invalidated")) return false;
      if (filter !== "stale" && status !== filter) return false;
    }
    if (!query) return true;
    return [
      item.symbol.name,
      item.symbol.qualifiedName,
      item.symbol.file,
      item.symbol.id,
    ].join(" ").toLowerCase().includes(query);
  });

  let lastFile = "";
  const rendered = [];
  for (const item of items) {
    const symbol = item.symbol;
    if (symbol.file !== lastFile) {
      rendered.push(`<div class="symbol-group-label">${escapeHTML(symbol.file)}</div>`);
      lastFile = symbol.file;
    }
    const status = statusOf(item);
    rendered.push(`
      <button class="symbol-item ${symbol.id === state.selectedId ? "selected" : ""}"
        type="button" data-symbol-id="${escapeHTML(symbol.id)}"
        title="${escapeHTML(symbol.qualifiedName)}">
        <span class="symbol-dot ${status}"></span>
        <span class="symbol-copy">
          <span class="symbol-name">${escapeHTML(symbol.name)}</span>
          <span class="symbol-path">L${symbol.startLine}–${symbol.endLine} · ${escapeHTML(shortHash(symbol.id, 9))}</span>
        </span>
        <span class="symbol-state ${status}">${status === "fresh" ? "LIVE" : status === "missing" ? "NEW" : "STALE"}</span>
      </button>
    `);
  }
  el.symbolList.innerHTML = rendered.length
    ? rendered.join("")
    : `<div class="empty-mini">没有匹配的符号</div>`;
}

function selectedItem() {
  if (!state.dashboard || !state.selectedId) return null;
  return state.dashboard.symbols.find((item) => item.symbol.id === state.selectedId) || null;
}

async function ensureSelectionExplained() {
  const item = selectedItem();
  if (!item || item.explanation || state.autoExplained.has(item.symbol.id)) return;
  state.autoExplained.add(item.symbol.id);
  try {
    await api(`/api/symbols/${encodeURIComponent(item.symbol.id)}/explain`, {
      method: "POST",
      body: JSON.stringify({ force: false, reason: "打开工作台时生成" }),
    });
    await refreshDashboard({ autoExplain: false });
  } catch (error) {
    toast(error.message, "error");
  }
}

function renderDetail() {
  const item = selectedItem();
  if (!item) {
    el.detail.innerHTML = `
      <div class="empty-state">
        <div class="empty-glyph">{ }</div>
        <h2>选择符号查看解释</h2>
        <p>每份解释都绑定符号标识、文件版本和依赖快照。</p>
      </div>`;
    return;
  }
  const symbol = item.symbol;
  const explanation = item.explanation;
  const status = statusOf(item);
  const title = symbol.receiver ? `${symbol.receiver}.${symbol.name}` : symbol.name;

  el.detail.innerHTML = `
    <header class="detail-header">
      <div class="detail-kicker">
        <span class="breadcrumb">${escapeHTML(symbol.package)} / ${escapeHTML(symbol.file)}</span>
        <span class="status-pill ${status}"><i class="status-dot"></i>${statusLabel(status)}</span>
      </div>
      <div class="detail-title-row">
        <h2 class="detail-title">${escapeHTML(title)}</h2>
        <div class="detail-actions">
          <button class="small-icon-button" type="button" data-action="copy-id">复制 ID</button>
          <button class="small-icon-button" type="button" data-action="explain">
            ${explanation && explanation.auto ? "强制重算" : "生成说明"}
          </button>
        </div>
      </div>
      <div class="detail-subline">
        <span class="mono-chip">${escapeHTML(symbol.kind)}</span>
        <span class="mono-chip">L${symbol.startLine}–${symbol.endLine}</span>
        <span class="mono-chip" title="${escapeHTML(symbol.id)}">${escapeHTML(symbol.id)}</span>
        <span class="mono-chip">${escapeHTML(symbol.signature)}</span>
      </div>
    </header>
    <div class="detail-body">
      ${renderExplanationCard(item)}
      ${explanation ? renderBindingCard(explanation) : renderExpectedBinding(item)}
      ${renderNotes(item)}
      ${renderCode(symbol)}
      ${explanation && explanation.history && explanation.history.length ? renderHistory(explanation) : ""}
    </div>
  `;
}

function renderExplanationCard(item) {
  const explanation = item.explanation;
  if (!explanation || !explanation.auto) {
    return `
      <section class="explanation-card">
        <div class="card-label"><strong>本地 Mock 解释</strong><span class="generator-tag">local-mock/v1</span></div>
        <p class="purpose-text">该符号尚未生成说明。生成后，用途与注意事项会绑定当前文件版本和依赖快照。</p>
        <ul class="caveat-list">
          <li><span class="warning-dot">i</span><span>生成操作只写入自动解释，不覆盖任何人工补充。</span></li>
        </ul>
      </section>`;
  }
  const caveats = (explanation.auto.caveats || []).map((caveat) => `
    <li><span class="warning-dot">!</span><span>${escapeHTML(caveat)}</span></li>
  `).join("");
  return `
    <section class="explanation-card">
      <div class="card-label">
        <strong>函数用途与注意事项</strong>
        <span class="generator-tag">${escapeHTML(explanation.auto.generator)} · ${formatTime(explanation.auto.generatedAt)}</span>
      </div>
      <p class="purpose-text">${escapeHTML(explanation.auto.purpose)}</p>
      <ul class="caveat-list">${caveats}</ul>
    </section>`;
}

function renderBindingCard(explanation) {
  const binding = explanation.binding || {};
  const file = binding.fileVersion || {};
  const cache = explanation.cache || {};
  return `
    <section class="explanation-card">
      <div class="card-label">
        <strong>绑定与缓存</strong>
        <span class="generator-tag">v${explanation.version ?? 0} · ${formatTime(explanation.updatedAt)}</span>
      </div>
      <div class="binding-grid">
        <div class="binding-cell"><span>Symbol</span><code title="${escapeHTML(binding.symbolId)}">${escapeHTML(shortHash(binding.symbolId, 13))}</code></div>
        <div class="binding-cell"><span>File version</span><code>${escapeHTML(file.path || "—")} · v${file.version ?? 0}</code></div>
        <div class="binding-cell"><span>Dependency</span><code title="${escapeHTML(binding.dependencyDigest)}">${escapeHTML(shortHash(binding.dependencyDigest, 13))}</code></div>
        <div class="binding-cell"><span>Graph</span><code title="${escapeHTML(binding.graphDigest)}">${escapeHTML(shortHash(binding.graphDigest, 13))}</code></div>
      </div>
      <div class="cache-strip">
        <span>缓存键</span><strong title="${escapeHTML(cache.key)}">${escapeHTML(shortHash(cache.key, 18))}</strong>
        <span class="cache-badge ${escapeHTML(cache.status)}">${escapeHTML(cache.status || "unknown")}</span>
      </div>
      ${cache.reason ? `<div class="cache-strip"><span>${escapeHTML(cache.reason)}</span></div>` : ""}
    </section>`;
}

function renderExpectedBinding(item) {
  return `
    <section class="explanation-card">
      <div class="card-label"><strong>待绑定信息</strong><span class="generator-tag">not cached</span></div>
      <div class="binding-grid">
        <div class="binding-cell"><span>Symbol</span><code>${escapeHTML(shortHash(item.symbol.id, 13))}</code></div>
        <div class="binding-cell"><span>File</span><code>${escapeHTML(item.symbol.file)}</code></div>
        <div class="binding-cell"><span>Code digest</span><code>${escapeHTML(shortHash(item.symbol.codeDigest, 13))}</code></div>
        <div class="binding-cell"><span>Dependencies</span><code>${escapeHTML((item.symbol.dependencyRefs || []).join(", ") || "stdlib / none")}</code></div>
      </div>
    </section>`;
}

function renderNotes(item) {
  const notes = (item.explanation && item.explanation.manualNotes) || [];
  const noteHTML = notes.length
    ? notes.map((note) => `
      <div class="manual-note">
        <div>
          <p>${escapeHTML(note.text)}</p>
          <small>${escapeHTML(note.author)} · ${formatTime(note.updatedAt)} · 人工</small>
        </div>
        <button class="delete-note" type="button" title="删除人工说明"
          data-action="delete-note" data-note-id="${escapeHTML(note.id)}">×</button>
      </div>`).join("")
    : `<p class="note-empty">还没有人工补充。自动重算不会修改这里的内容。</p>`;
  return `
    <section class="notes-card explanation-card">
      <div class="card-label">
        <strong>人工补充说明</strong>
        <span class="generator-tag">${notes.length} 条 · protected</span>
      </div>
      <div class="notes-list">${noteHTML}</div>
      <form class="note-form" data-note-form>
        <textarea name="note" required maxlength="2400" placeholder="补充业务含义、调用约束或升级注意事项…"></textarea>
        <button class="primary-button small" type="submit">保存注释</button>
      </form>
    </section>`;
}

function renderCode(symbol) {
  const lines = (symbol.code || "").split("\n");
  const body = lines.map((line, index) => `
    <div class="code-line">
      <span class="line-no">${symbol.startLine + index}</span>
      <span class="line-text">${escapeHTML(line)}</span>
    </div>`).join("");
  return `
    <div>
      <div class="section-title-row">
        <h3>源码快照</h3>
        <span>${escapeHTML(symbol.file)} · L${symbol.startLine}–${symbol.endLine}</span>
      </div>
      <div class="code-card">
        <div class="code-toolbar">
          <span class="traffic" aria-hidden="true"><i></i><i></i><i></i></span>
          <span>${escapeHTML(symbol.qualifiedName)}</span>
          <span>SHA ${escapeHTML(shortHash(symbol.codeDigest, 8))}</span>
        </div>
        <div class="code-scroller">${body}</div>
      </div>
    </div>`;
}

function renderHistory(explanation) {
  const history = explanation.history.slice(-4).reverse();
  const canRollback = explanation.status !== "invalidated";
  const latestStoredVersion = history.length ? history[0].number : null;
  const rows = history.map((version) => {
    const showRollback = canRollback && latestStoredVersion !== null && version.number === latestStoredVersion;
    return `
      <div class="history-item">
        <span class="version-tag">v${version.number}</span>
        <div>
          <p>${escapeHTML(version.auto.purpose)}</p>
          <small>${escapeHTML(version.lines.file)} · L${version.lines.startLine}–${version.lines.endLine} · ${escapeHTML(version.reason)}</small>
        </div>
        ${showRollback ? `<button class="rollback-button" type="button" data-action="rollback" data-version="${version.number}">回滚</button>` : ""}
      </div>`;
  }).join("");
  return `
    <div>
      <div class="section-title-row">
        <h3>旧解释版本</h3>
        <span>JSON 审计记录 · ${explanation.history.length} 版</span>
      </div>
      <div class="history-list">${rows}</div>
    </div>`;
}

function renderInspector() {
  if (!state.dashboard) return;
  const snapshot = state.dashboard.snapshot;
  const deps = snapshot ? Object.values(snapshot.dependencies.dependencies || {}) : [];
  deps.sort((a, b) => a.name.localeCompare(b.name));
  el.dependencyDigest.textContent = snapshot ? shortHash(snapshot.dependencies.digest, 9) : "—";
  el.dependencyDigest.title = snapshot ? snapshot.dependencies.digest : "";
  el.dependencyList.innerHTML = deps.length
    ? deps.map((dep) => `
      <div class="dependency-row">
        <span class="dependency-name" title="${escapeHTML(dep.name)}">${escapeHTML(dep.name)}</span>
        <span class="dependency-version ${dep.source === "override" ? "override" : ""}">${escapeHTML(dep.version)}</span>
        <span class="dependency-source">${escapeHTML(dep.source)} · ${escapeHTML(shortHash(dep.checksum, 12))}</span>
      </div>`).join("")
    : `<div class="empty-mini">当前 go.mod 没有外部依赖</div>`;

  const selected = el.upgradeName.value;
  el.upgradeName.innerHTML = deps.map((dep) => `
    <option value="${escapeHTML(dep.name)}">${escapeHTML(dep.name)}</option>
  `).join("");
  if (deps.some((dep) => dep.name === selected)) {
    el.upgradeName.value = selected;
  }

  const affected = state.dashboard.affected || [];
  el.affectedCount.textContent = affected.length;
  el.regenerate.disabled = affected.length === 0 || state.busy;
  el.affectedList.innerHTML = affected.length
    ? affected.map((impact) => {
        const item = state.dashboard.symbols.find((candidate) => candidate.symbol.id === impact.symbolId);
        const name = item ? item.symbol.qualifiedName : impact.symbolId;
        return `
          <div class="affected-item">
            <strong>${escapeHTML(name)}</strong>
            <span>${escapeHTML((impact.reasons || []).join(" · "))}</span>
          </div>`;
      }).join("")
    : `<div class="empty-mini">当前没有受影响解释</div>`;

  const events = (state.dashboard.events || []).slice(-6).reverse();
  el.eventList.innerHTML = events.length
    ? events.map((event) => `
      <div class="event-row">
        <p>${escapeHTML(event.message)}</p>
        <small>${escapeHTML(event.type)} · ${formatTime(event.at)}</small>
      </div>`).join("")
    : `<div class="empty-mini">暂无事件</div>`;
}

async function runBusy(action) {
  if (state.busy) return;
  state.busy = true;
  renderInspector();
  try {
    await action();
  } catch (error) {
    toast(error.message, "error");
  } finally {
    state.busy = false;
    renderInspector();
  }
}

async function explainSelected(force) {
  const item = selectedItem();
  if (!item) return;
  await runBusy(async () => {
    const result = await api(`/api/symbols/${encodeURIComponent(item.symbol.id)}/explain`, {
      method: "POST",
      body: JSON.stringify({ force, reason: force ? "用户强制重算" : "生成缺失说明" }),
    });
    await refreshDashboard({ autoExplain: false });
    toast(result.cacheHit ? "缓存命中，未重复生成" : "解释已生成并写入 JSON");
  });
}

async function reindexWorkspace() {
  await runBusy(async () => {
    const result = await api("/api/reindex", {
      method: "POST",
      body: JSON.stringify({}),
    });
    await refreshDashboard({ autoExplain: false });
    toast(`已重索引 rev ${result.revision}，${result.affected.length} 个解释受影响`);
  });
}

async function upgradeDependency(event) {
  event.preventDefault();
  const name = el.upgradeName.value;
  const version = el.upgradeVersion.value.trim();
  if (!name || !version) {
    toast("请填写依赖版本", "error");
    return;
  }
  await runBusy(async () => {
    const result = await api("/api/dependencies/upgrade", {
      method: "POST",
      body: JSON.stringify({ name, version }),
    });
    await refreshDashboard({ autoExplain: false });
    const count = result.impact.affected.length;
    toast(`${name} ${result.impact.from} → ${result.impact.to}，${count} 个解释受影响`);
  });
}

async function regenerateAffected() {
  await runBusy(async () => {
    const result = await api("/api/regenerate-affected", {
      method: "POST",
      body: JSON.stringify({}),
    });
    await refreshDashboard({ autoExplain: false });
    toast(`已只重算 ${result.regenerated.length} 个受影响解释`);
  });
}

async function addManualNote(text) {
  const item = selectedItem();
  if (!item) return;
  await runBusy(async () => {
    await api(`/api/symbols/${encodeURIComponent(item.symbol.id)}/notes`, {
      method: "POST",
      body: JSON.stringify({ text, author: "local-editor" }),
    });
    await refreshDashboard({ autoExplain: false });
    toast("人工说明已保存，自动重算不会覆盖");
  });
}

async function deleteManualNote(noteId) {
  const item = selectedItem();
  if (!item) return;
  await runBusy(async () => {
    await api(`/api/symbols/${encodeURIComponent(item.symbol.id)}/notes/${encodeURIComponent(noteId)}`, {
      method: "DELETE",
    });
    await refreshDashboard({ autoExplain: false });
    toast("人工说明已删除");
  });
}

async function rollbackExplanation() {
  const item = selectedItem();
  if (!item) return;
  await runBusy(async () => {
    const explanation = await api(`/api/symbols/${encodeURIComponent(item.symbol.id)}/rollback`, {
      method: "POST",
      body: JSON.stringify({}),
    });
    await refreshDashboard({ autoExplain: false });
    toast(`已回滚到旧内容，缓存状态为 ${explanation.cache.status}`);
  });
}

async function copySymbolID() {
  const item = selectedItem();
  if (!item) return;
  try {
    await navigator.clipboard.writeText(item.symbol.id);
    toast("符号 ID 已复制");
  } catch {
    toast(`符号 ID：${item.symbol.id}`);
  }
}

el.symbolList.addEventListener("click", (event) => {
  const button = event.target.closest("[data-symbol-id]");
  if (!button) return;
  state.selectedId = button.dataset.symbolId;
  renderSidebar();
  renderDetail();
});

el.search.addEventListener("input", () => {
  state.search = el.search.value;
  renderSidebar();
});

document.querySelectorAll(".filter-chip").forEach((button) => {
  button.addEventListener("click", () => {
    state.filter = button.dataset.filter;
    document.querySelectorAll(".filter-chip").forEach((chip) => {
      chip.classList.toggle("active", chip === button);
    });
    renderSidebar();
  });
});

el.detail.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  switch (button.dataset.action) {
    case "explain":
      await explainSelected(Boolean(selectedItem()?.explanation?.auto));
      break;
    case "copy-id":
      await copySymbolID();
      break;
    case "rollback":
      await rollbackExplanation();
      break;
    case "delete-note":
      await deleteManualNote(button.dataset.noteId);
      break;
  }
});

el.detail.addEventListener("submit", async (event) => {
  const form = event.target.closest("[data-note-form]");
  if (!form) return;
  event.preventDefault();
  const text = new FormData(form).get("note");
  if (!text || !String(text).trim()) return;
  await addManualNote(String(text));
});

el.reindex.addEventListener("click", reindexWorkspace);
el.regenerate.addEventListener("click", regenerateAffected);
el.upgradeForm.addEventListener("submit", upgradeDependency);
el.upgradeName.addEventListener("change", () => {
  const snapshot = state.dashboard?.snapshot;
  const dep = snapshot?.dependencies?.dependencies?.[el.upgradeName.value];
  if (dep) el.upgradeVersion.placeholder = dep.version;
});

async function init() {
  try {
    await refreshDashboard();
  } catch (error) {
    el.detail.innerHTML = `
      <div class="empty-state">
        <div class="empty-glyph">!</div>
        <h2>无法连接解释服务</h2>
        <p>${escapeHTML(error.message)}</p>
      </div>`;
    toast(error.message, "error");
  }
}

init();

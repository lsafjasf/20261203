// Native review-page logic: no frameworks, no build step.
// Optimistic concurrency is expressed by sending each finding's last-seen
// revision; HTTP 409 means another reviewer changed it and a conflict shows.

const state = {
  findings: [],
  categories: [],
  severities: [],
  filters: { status: "", file: "", conflicts: false },
};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.body = body;
    throw err;
  }
  return body;
}

function reviewer() {
  return $("#reviewer").value.trim() || "anonymous";
}

function toast(message, isError = false) {
  let el = $(".toast");
  if (!el) {
    el = document.createElement("div");
    el.className = "toast";
    document.body.appendChild(el);
  }
  el.textContent = message;
  el.classList.toggle("error", isError);
  el.classList.add("show");
  clearTimeout(toast._timer);
  toast._timer = setTimeout(() => el.classList.remove("show"), 3200);
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function fmtTime(value) {
  if (!value) return "";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleString();
}

async function loadMeta() {
  const meta = await api("/api/meta");
  state.categories = meta.categories;
  state.severities = meta.severities;
}

async function loadFindings() {
  const params = new URLSearchParams();
  if (state.filters.status) params.set("status", state.filters.status);
  if (state.filters.file) params.set("file", state.filters.file);
  if (state.filters.conflicts) params.set("conflicts", "true");
  const data = await api(`/api/findings?${params.toString()}`);
  state.findings = data.findings;
  render();
}

function filteredFindings() {
  return state.findings;
}

function render() {
  const root = $("#findings");
  root.innerHTML = "";
  const list = filteredFindings();
  $("#empty").classList.toggle("hidden", list.length > 0);

  const openConflicts = list.filter((f) => f.conflict && f.conflict.open);
  const banner = $("#conflict-banner");
  if (openConflicts.length) {
    banner.classList.remove("hidden");
    banner.textContent = `${openConflicts.length} 项存在未处理的并发归类冲突，卡片内可查看分歧并确认。`;
  } else {
    banner.classList.add("hidden");
  }

  const template = $("#finding-template");
  for (const finding of list) {
    root.appendChild(renderCard(finding, template));
  }
}

function fillSelect(select, options, current) {
  select.innerHTML = options
    .map((opt) => `<option value="${escapeHTML(opt)}"${opt === current ? " selected" : ""}>${escapeHTML(opt)}</option>`)
    .join("");
}

function renderCard(finding, template) {
  const node = template.content.firstElementChild.cloneNode(true);
  node.dataset.id = finding.id;
  node.classList.toggle("has-conflict", Boolean(finding.conflict && finding.conflict.open));
  node.classList.toggle("resolved", finding.status === "resolved");

  $(".file", node).textContent = finding.file;
  $(".line", node).textContent = `:${finding.line}`;
  $(".revision", node).textContent = finding.revision;

  const statusBadge = $(".badge.status", node);
  statusBadge.textContent = finding.status === "resolved" ? "已解决" : "待处理";
  statusBadge.classList.add(finding.status);
  $(".badge.stale", node).classList.toggle("hidden", !finding.stale);
  $(".badge.lock", node).classList.toggle("hidden", !finding.severityLocked);
  const conflictBadge = $(".badge.conflict", node);
  conflictBadge.classList.toggle("hidden", !(finding.conflict && finding.conflict.open));

  $(".sug-category", node).textContent = finding.categorySuggested;
  $(".sug-severity", node).textContent = finding.severitySuggested;

  fillSelect($(".category-select", node), state.categories, finding.category);
  fillSelect($(".severity-select", node), state.severities, finding.severity);
  const severitySelect = $(".severity-select", node);
  severitySelect.disabled = finding.severityLocked;
  $(".lock-toggle", node).checked = finding.severityLocked;

  $(".comment", node).value = finding.comment;

  const resolveBtn = $(".resolve-btn", node);
  resolveBtn.textContent = finding.status === "resolved" ? "重新打开（人工）" : "标记解决";
  resolveBtn.classList.toggle("primary", finding.status !== "resolved");

  $(".source-count", node).textContent = finding.sources.length;
  $(".source-list", node).innerHTML = finding.sources.map((src) => `
    <li>
      <div>${escapeHTML(src.body)}</div>
      <div class="source-meta">#${escapeHTML(src.threadId)} · ${escapeHTML(src.author)} · ${fmtTime(src.updatedAt)}</div>
    </li>`).join("");

  renderHistory(node, finding);
  renderConflictPanel(node, finding);
  bindCardEvents(node, finding);
  return node;
}

function renderHistory(node, finding) {
  const entries = [
    ...finding.versions.map((v) => ({ ...v, kind: "field" })),
    ...finding.commentVersions.map((v) => ({ ...v, kind: "comment" })),
  ].sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt));
  $(".history-list", node).innerHTML = entries.length
    ? entries.map((v) => `
      <li>
        <strong>${escapeHTML(v.field)}</strong>: ${escapeHTML(v.oldValue)} → ${escapeHTML(v.newValue)}
        <span class="source-meta">· ${escapeHTML(v.author)} · ${fmtTime(v.createdAt)}${v.reason ? ` · ${escapeHTML(v.reason)}` : ""}</span>
      </li>`).join("")
    : "<li>暂无变更记录</li>";
}

function renderConflictPanel(node, finding) {
  const panel = $(".conflict-panel", node);
  if (!finding.conflict || !finding.conflict.open || !finding.conflict.attempts.length) {
    panel.classList.add("hidden");
    return;
  }
  panel.classList.remove("hidden");
  const rows = finding.conflict.attempts.map((a) => `
    <tr>
      <td>${escapeHTML(a.author)}</td>
      <td>${escapeHTML(a.field)}</td>
      <td>${escapeHTML(a.oldValue)}</td>
      <td>${escapeHTML(a.newValue)}</td>
      <td>${a.baseRev}</td>
      <td>${fmtTime(a.createdAt)}</td>
    </tr>`).join("");
  panel.innerHTML = `
    <strong>并发冲突：多人调整同一归类，值不一致。</strong>
    <table>
      <thead><tr><th>用户</th><th>字段</th><th>当前值</th><th>期望值</th><th>基于rev</th><th>时间</th></tr></thead>
      <tbody>${rows}</tbody>
    </table>
    <button class="resolve-conflict primary">确认并关闭冲突</button>`;
  $(".resolve-conflict", panel).addEventListener("click", () => resolveConflict(finding.id));
}

function bindCardEvents(node, finding) {
  $(".apply-suggest", node).addEventListener("click", () => {
    $(".category-select", node).value = finding.categorySuggested;
    if (!finding.severityLocked) {
      $(".severity-select", node).value = finding.severitySuggested;
    }
    toast("已填入本地 mock 建议，记得保存归类");
  });

  $(".save-classification", node).addEventListener("click", () => saveClassification(node, finding));
  $(".save-comment", node).addEventListener("click", () => saveComment(node, finding));
  $(".resolve-btn", node).addEventListener("click", () => toggleResolve(finding));

  $(".lock-toggle", node).addEventListener("change", async (event) => {
    try {
      await api(`/api/findings/${finding.id}/severity-lock`, {
        method: "PUT",
        body: JSON.stringify({ author: reviewer(), locked: event.target.checked }),
      });
      toast(event.target.checked ? "严重度已锁定" : "严重度已解锁");
      await loadFindings();
    } catch (err) {
      toast(err.message, true);
      event.target.checked = !event.target.checked;
    }
  });
}

async function saveClassification(node, finding) {
  const reason = $(".reason", node).value.trim();
  try {
    await api(`/api/findings/${finding.id}/category`, {
      method: "PUT",
      body: JSON.stringify({
        author: reviewer(),
        value: $(".category-select", node).value,
        baseRevision: finding.revision,
        reason,
      }),
    });
    await api(`/api/findings/${finding.id}/severity`, {
      method: "PUT",
      body: JSON.stringify({
        author: reviewer(),
        value: $(".severity-select", node).value,
        baseRevision: finding.revision,
        reason,
      }),
    });
    toast("归类已保存并写入 JSON");
    await loadFindings();
  } catch (err) {
    handleSaveError(err);
  }
}

async function saveComment(node, finding) {
  try {
    await api(`/api/findings/${finding.id}/comment`, {
      method: "PUT",
      body: JSON.stringify({
        author: reviewer(),
        value: $(".comment", node).value,
        baseRevision: finding.revision,
      }),
    });
    toast("评论版本已记录");
    await loadFindings();
  } catch (err) {
    handleSaveError(err);
  }
}

async function toggleResolve(finding) {
  const resolved = finding.status !== "resolved";
  try {
    await api(`/api/findings/${finding.id}/resolve`, {
      method: "PUT",
      body: JSON.stringify({ author: reviewer(), resolved }),
    });
    toast(resolved ? "已人工标记解决，后续扫描不会重开" : "已人工重新打开");
    await loadFindings();
  } catch (err) {
    toast(err.message, true);
  }
}

async function resolveConflict(id) {
  try {
    await api(`/api/findings/${id}/conflict/resolve`, {
      method: "PUT",
      body: JSON.stringify({ author: reviewer() }),
    });
    toast("冲突已确认关闭");
    await loadFindings();
  } catch (err) {
    toast(err.message, true);
  }
}

function handleSaveError(err) {
  if (err.status === 409) {
    toast("并发冲突：该归类已被他人修改，请刷新后核对", true);
    loadFindings();
    return;
  }
  if (err.status === 423) {
    toast("严重度已锁定，无法修改", true);
    return;
  }
  toast(err.message, true);
}

async function runScan(force) {
  const btn = force ? $("#force-scan-btn") : $("#scan-btn");
  btn.disabled = true;
  try {
    const report = await api("/api/scans", {
      method: "POST",
      body: JSON.stringify({ force }),
    });
    $("#scan-report").textContent =
      `扫描完成：新增 ${report.findingsAdded}，合并 ${report.findingsMerged}，` +
      `过期 ${report.findingsStale}，跳过已解决 ${report.skippedResolved}，耗时 ${report.durationMs}ms`;
    toast("扫描完成");
    await loadFindings();
  } catch (err) {
    toast(err.message, true);
  } finally {
    btn.disabled = false;
  }
}

function bindGlobalEvents() {
  $("#scan-btn").addEventListener("click", () => runScan(false));
  $("#force-scan-btn").addEventListener("click", () => runScan(true));
  $("#refresh-btn").addEventListener("click", loadFindings);

  $("#filter-status").addEventListener("change", (e) => {
    state.filters.status = e.target.value;
    loadFindings();
  });
  $("#filter-file").addEventListener("input", (e) => {
    state.filters.file = e.target.value.trim();
    loadFindings();
  });
  $("#filter-conflicts").addEventListener("change", (e) => {
    state.filters.conflicts = e.target.checked;
    loadFindings();
  });
}

async function init() {
  bindGlobalEvents();
  try {
    await loadMeta();
    await loadFindings();
  } catch (err) {
    toast(`初始化失败：${err.message}`, true);
  }
}

document.addEventListener("DOMContentLoaded", init);

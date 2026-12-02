const state = {
  groups: [],
  stats: {},
  buckets: [],
  selected: new Set(),
  loadTimer: null,
};

const byId = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      ...(options.body ? { "Content-Type": "application/json" } : {}),
      ...(options.headers || {}),
    },
  });
  const text = await response.text();
  let payload = {};
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = { error: text };
    }
  }
  if (!response.ok) {
    throw new Error(payload.error || `${response.status} ${response.statusText}`);
  }
  return payload;
}

function filters() {
  return {
    q: byId("search").value.trim(),
    exception_type: byId("filter-exception").value,
    source: byId("filter-source").value,
    category: byId("filter-category").value,
    merged: byId("filter-merged").value,
    sort: byId("sort").value,
  };
}

async function loadGroups() {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters())) {
    if (value) params.set(key, value);
  }
  try {
    const payload = await api(`/api/groups?${params.toString()}`);
    state.groups = payload.groups || [];
    state.stats = payload.stats || {};
    state.buckets = payload.buckets || [];
    state.selected = new Set(
      [...state.selected].filter((id) => state.groups.some((group) => group.id === id)),
    );
    renderStats();
    renderFilterOptions();
    renderGroups();
  } catch (error) {
    toast(error.message, true);
  }
}

function renderStats() {
  byId("stat-groups").textContent = state.stats.Groups ?? state.stats.groups ?? 0;
  byId("stat-events").textContent = state.stats.Events ?? state.stats.events ?? 0;
  byId("stat-fingerprints").textContent =
    state.stats.Fingerprints ?? state.stats.fingerprints ?? 0;
  byId("stat-merges").textContent = state.stats.ActiveMerges ?? state.stats.active_merges ?? 0;
  byId("stat-base").textContent =
    `${state.stats.BaseGroups ?? state.stats.base_groups ?? 0} 个基础组`;
}

function renderFilterOptions() {
  const exceptionSelect = byId("filter-exception");
  const sourceSelect = byId("filter-source");
  const exceptionValue = exceptionSelect.value;
  const sourceValue = sourceSelect.value;
  const exceptions = [...new Set(state.buckets.map((bucket) => bucket.exception_type))];
  const sources = [...new Set(state.buckets.map((bucket) => bucket.source))];

  exceptionSelect.innerHTML =
    '<option value="">全部异常</option>' +
    exceptions.map((value) => `<option value="${esc(value)}">${esc(value)}</option>`).join("");
  sourceSelect.innerHTML =
    '<option value="">全部来源</option>' +
    sources.map((value) => `<option value="${esc(value)}">${esc(value)}</option>`).join("");
  if (exceptions.includes(exceptionValue)) exceptionSelect.value = exceptionValue;
  if (sources.includes(sourceValue)) sourceSelect.value = sourceValue;
}

function renderGroups() {
  const list = byId("group-list");
  const empty = byId("empty-state");
  empty.hidden = state.groups.length > 0;
  if (!state.groups.length) {
    list.innerHTML = "";
  } else {
    list.innerHTML = state.groups.map(groupCard).join("");
  }
  updateSelection();
}

function groupCard(group) {
  const checked = state.selected.has(group.id);
  const classification = group.classification || {};
  const currentFingerprint =
    group.primary_fingerprint ||
    (group.fingerprints || []).find((record) => record.current)?.fingerprint ||
    "unknown";
  const fingerprints = (group.fingerprints || [])
    .map((record) => {
      const label = record.current ? "current" : "old";
      return `<span class="fingerprint ${datasetClass(label)}" title="${esc(
        `${record.count} logs · first ${formatDate(record.first_seen)}`,
      )}">${esc(record.fingerprint)}</span>`;
    })
    .join("");
  const merged = group.merged
    ? `<span class="pill merged" title="${esc((group.merged_from || []).join(", "))}">人工合并 ×${
        (group.merged_from || []).length
      }</span>`
    : "";
  const arrival = group.latest_arrival
    ? `<span class="pill arrival-${esc(group.latest_arrival)}">${esc(
        arrivalLabel(group.latest_arrival),
      )}</span>`
    : "";
  const representative = group.representative_log?.message || "无代表日志";
  const confidence = numberOr(classification.confidence, 0);
  const splitButton = group.merged
    ? `<button class="mini-button" type="button" data-action="split" data-merge-id="${esc(
        group.merge_id || "",
      )}">拆分恢复</button>`
    : "";

  return `
    <article class="group-card ${checked ? "selected" : ""}" data-group-id="${esc(group.id)}">
      <input class="group-check" type="checkbox" aria-label="选择 ${esc(group.exception_type)} 分组"
        data-select-group="${esc(group.id)}" ${checked ? "checked" : ""}>
      <div class="group-main">
        <div class="group-topline">
          <span class="pill exception">${esc(group.exception_type)}</span>
          <span class="pill source">${esc(group.source)}</span>
          <span class="pill category">${esc(classification.category || "unknown")}</span>
          ${merged}${arrival}
        </div>
        <h3 class="group-title">${esc(classification.title || group.summary || group.template)}</h3>
        <p class="group-summary">${esc(group.summary || group.template)}</p>
        <div class="group-metrics">
          <span><strong>${group.count}</strong> 条日志</span>
          <span>首次 <strong>${esc(formatDate(group.first_seen))}</strong></span>
          <span>最近 <strong>${esc(formatDate(group.last_seen))}</strong></span>
          <span>置信 ${esc((confidence * 100).toFixed(0))}%</span>
        </div>
        <pre class="representative">${esc(representative)}</pre>
        <div class="fingerprints">
          <span class="classification">指纹</span>
          ${fingerprints || `<span class="fingerprint current">${esc(currentFingerprint)}</span>`}
        </div>
        <div class="group-footer">
          <span class="classification">${esc(classification.generator || "local mock")} · ${
            esc(classification.evidence || "")
          }</span>
          <div class="card-actions">
            <button class="mini-button" type="button" data-action="events">原始日志</button>
            ${splitButton}
          </div>
        </div>
      </div>
    </article>`;
}

function updateSelection() {
  const button = byId("merge-selected");
  button.disabled = state.selected.size < 2;
  byId("selection-hint").textContent = state.selected.size
    ? `已选 ${state.selected.size} 个分组；以列表中第一个勾选项作为合并目标。`
    : "勾选两个及以上分组；第一个勾选项作为合并目标。";
}

function arrivalLabel(value) {
  return {
    new_issue: "新问题",
    known_issue: "已知问题",
    fingerprint_changed: "指纹变化",
    duplicate: "重复重试",
  }[value] || value;
}

function datasetClass(value) {
  return value === "current" ? "current" : "old";
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

function numberOr(value, fallback) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function esc(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

async function showEvents(groupId) {
  const group = state.groups.find((item) => item.id === groupId);
  if (!group) return;
  try {
    const payload = await api(`/api/groups/${encodeURIComponent(groupId)}/events?limit=200`);
    byId("dialog-title").textContent =
      `${group.exception_type} · ${group.source} · ${group.count} 条原始日志`;
    const events = payload.events || [];
    byId("event-list").innerHTML = events.length
      ? events.map(eventItem).join("")
      : '<div class="empty-state"><p>没有可显示的原始日志。</p></div>';
    byId("event-dialog").showModal();
  } catch (error) {
    toast(error.message, true);
  }
}

function eventItem(event) {
  return `
    <article class="event-item">
      <div class="event-meta">
        <span class="pill arrival-${esc(event.arrival)}">${esc(arrivalLabel(event.arrival))}</span>
        <span>${esc(formatDate(event.timestamp))}</span>
        <span>${esc(event.level)}</span>
        <span>${esc(event.event_id || event.id)}</span>
        ${event.event_id ? `<span>${esc(event.id)}</span>` : ""}
        <span>base ${esc(event.group_id)}</span>
      </div>
      <pre>${esc(event.message)}${event.stack_trace ? `\n\n${esc(event.stack_trace)}` : ""}</pre>
    </article>`;
}

async function mergeSelected() {
  const selected = state.groups.filter((group) => state.selected.has(group.id));
  if (selected.length < 2) return;
  const target = selected[0];
  const sources = selected.slice(1);
  if (
    !window.confirm(
      `将 ${sources.length} 个分组合并到“${target.exception_type} · ${target.source}”？`,
    )
  ) {
    return;
  }
  try {
    await api("/api/merges", {
      method: "POST",
      body: JSON.stringify({
        target_group_id: target.id,
        source_group_ids: sources.map((group) => group.id),
      }),
    });
    state.selected.clear();
    toast("已合并；原始分组信息已写入人工合并记录。");
    await loadGroups();
  } catch (error) {
    toast(error.message, true);
  }
}

async function splitGroup(mergeId) {
  if (!mergeId || !window.confirm("拆分该人工合并并恢复原始分组与首次出现时间？")) return;
  try {
    await api(`/api/merges/${encodeURIComponent(mergeId)}/split`, { method: "POST" });
    state.selected.clear();
    toast("已拆分，原始分组和首次出现时间已恢复。");
    await loadGroups();
  } catch (error) {
    toast(error.message, true);
  }
}

function isoTimestampLocal(value) {
  if (!value) return undefined;
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return undefined;
  return parsed.toISOString();
}

async function ingest(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const data = new FormData(form);
  const payload = {
    event_id: String(data.get("event_id") || "").trim(),
    exception_type: String(data.get("exception_type") || "").trim(),
    source: String(data.get("source") || "").trim(),
    message: String(data.get("message") || "").trim(),
    stack_trace: String(data.get("stack_trace") || "").trim(),
    fingerprint: String(data.get("fingerprint") || "").trim(),
    level: String(data.get("level") || "error"),
  };
  const timestamp = isoTimestampLocal(String(data.get("timestamp") || ""));
  if (timestamp) payload.timestamp = timestamp;

  try {
    const response = await api("/api/logs", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    const result = response.result?.results?.[0];
    if (result?.duplicate) {
      toast("重复重试已忽略，没有重复计数。");
    } else {
      toast(`已写入：${arrivalLabel(result?.arrival)}`);
    }
    await loadGroups();
  } catch (error) {
    toast(error.message, true);
  }
}

async function loadDemo() {
  const now = Date.now();
  const timeoutStack =
    "at payment.Client.Do (/srv/checkout/payment.go:42)\nat checkout.Service.Confirm (/srv/checkout/service.go:118)";
  const jsonStack =
    "encoding/json.(*decodeState).object\nat checkout.Request.Decode (/srv/checkout/request.go:66)";
  const base = {
    exception_type: "TimeoutError",
    source: "checkout-api",
    level: "error",
    message: "upstream payment request timed out after 30s",
    stack_trace: timeoutStack,
  };
  const late = {
    ...base,
    event_id: "demo-late-1",
    timestamp: new Date(now - 25 * 60_000).toISOString(),
    message: "upstream payment request timed out after 9s",
  };
  const logs = [
    {
      ...base,
      event_id: "demo-timeout-1",
      timestamp: new Date(now - 6 * 60_000).toISOString(),
    },
    {
      ...base,
      event_id: "demo-timeout-2",
      timestamp: new Date(now - 60_000).toISOString(),
      fingerprint: "fp-payment-rotated",
      message: "upstream payment request timed out after 12s",
    },
    late,
    late,
    {
      exception_type: "JSONDecodeError",
      source: "checkout-api",
      level: "warning",
      message: "invalid character 'x' looking for beginning of value",
      stack_trace: jsonStack,
      event_id: "demo-json-1",
      timestamp: new Date(now - 2 * 60_000).toISOString(),
    },
  ];
  try {
    const response = await api("/api/logs", {
      method: "POST",
      body: JSON.stringify(logs),
    });
    toast(
      `示例已写入 ${response.result.accepted} 条，忽略 ${response.result.duplicates} 条重复重试。`,
    );
    await loadGroups();
  } catch (error) {
    toast(error.message, true);
  }
}

function toast(message, isError = false) {
  const element = byId("toast");
  element.textContent = message;
  element.className = `toast${isError ? " error" : ""}`;
  element.hidden = false;
  window.clearTimeout(toast.timer);
  toast.timer = window.setTimeout(() => {
    element.hidden = true;
  }, 4200);
}

async function checkHealth() {
  const element = byId("health");
  try {
    await api("/api/health");
    element.className = "service-state ok";
    element.innerHTML = "<i></i> 服务正常";
  } catch {
    element.className = "service-state bad";
    element.innerHTML = "<i></i> 服务不可用";
  }
}

byId("group-list").addEventListener("change", (event) => {
  const checkbox = event.target.closest("[data-select-group]");
  if (!checkbox) return;
  if (checkbox.checked) state.selected.add(checkbox.dataset.selectGroup);
  else state.selected.delete(checkbox.dataset.selectGroup);
  checkbox.closest(".group-card")?.classList.toggle("selected", checkbox.checked);
  updateSelection();
});

byId("group-list").addEventListener("click", (event) => {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  const card = button.closest("[data-group-id]");
  if (!card) return;
  if (button.dataset.action === "events") showEvents(card.dataset.groupId);
  if (button.dataset.action === "split") splitGroup(button.dataset.mergeId);
});

byId("merge-selected").addEventListener("click", mergeSelected);
byId("ingest-form").addEventListener("submit", ingest);
byId("load-demo").addEventListener("click", loadDemo);
byId("refresh").addEventListener("click", loadGroups);
byId("close-dialog").addEventListener("click", () => byId("event-dialog").close());
byId("event-dialog").addEventListener("click", (event) => {
  if (event.target === event.currentTarget) event.currentTarget.close();
});

for (const id of ["filter-exception", "filter-source", "filter-category", "filter-merged", "sort"]) {
  byId(id).addEventListener("change", loadGroups);
}
byId("search").addEventListener("input", () => {
  window.clearTimeout(state.loadTimer);
  state.loadTimer = window.setTimeout(loadGroups, 260);
});

checkHealth();
loadGroups();

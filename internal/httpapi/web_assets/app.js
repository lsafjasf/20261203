/* Native browser JavaScript only — no framework, no build step. */

const state = {
  entries: [],
  processes: [],
  errorCodes: [],
  editingId: null,
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  if (!res.ok) {
    throw new Error(data && data.error ? data.error : `HTTP ${res.status}`);
  }
  return data;
}

const $ = (id) => document.getElementById(id);

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

document.querySelectorAll(".tabs button").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tabs button").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    btn.classList.add("active");
    $(`tab-${btn.dataset.tab}`).classList.add("active");
    if (btn.dataset.tab === "review") loadReviewQueue();
    if (btn.dataset.tab === "changelog") loadChangelog();
    if (btn.dataset.tab === "catalog") loadCatalog();
  });
});

function statusBadge(status) {
  return `<span class="badge ${esc(status)}">${esc(status)}</span>`;
}

function flagsCell(entry) {
  const flags = [];
  if (entry.needsReview) flags.push(`<span class="badge review">待重审</span>`);
  if (entry.manualOverride) flags.push(`<span class="badge manual">人工修改</span>`);
  return flags.join(" ");
}

async function loadEntries() {
  const params = new URLSearchParams();
  const processId = $("filter-process").value;
  const locale = $("filter-locale").value;
  if (processId) params.set("processId", processId);
  if (locale) params.set("locale", locale);
  state.entries = await api(`/api/entries?${params}`);
  const tbody = $("entries-table").querySelector("tbody");
  tbody.innerHTML = state.entries.map((entry) => `
    <tr>
      <td>${esc(entry.id)}</td>
      <td>${esc(entry.errorCode)}</td>
      <td>${esc(entry.processId)} v${entry.processVersion}</td>
      <td>${esc(entry.locale)}</td>
      <td>${statusBadge(entry.status)}</td>
      <td>${flagsCell(entry)}</td>
      <td>${esc(entry.supportTicket || "—")}</td>
      <td class="row-actions">
        <button onclick="openEditor('${esc(entry.id)}')">编辑</button>
        <button class="secondary" onclick="quickPublish('${esc(entry.id)}')">发布</button>
      </td>
    </tr>`).join("");
}

async function loadProcessFilter() {
  state.processes = await api("/api/processes");
  const select = $("filter-process");
  const current = select.value;
  select.innerHTML = `<option value="">全部流程</option>` +
    state.processes.map((p) =>
      `<option value="${esc(p.id)}">${esc(p.id)} v${p.version}</option>`).join("");
  select.value = current;
}

window.quickPublish = async function quickPublish(id) {
  try {
    await api(`/api/entries/${encodeURIComponent(id)}/publish`, { method: "POST" });
    await loadEntries();
  } catch (err) {
    alert(err.message);
  }
};

$("btn-reload").addEventListener("click", refreshAll);
$("filter-process").addEventListener("change", loadEntries);
$("filter-locale").addEventListener("change", loadEntries);
$("btn-new-entry").addEventListener("click", () => openEditor(null));

async function refreshAll() {
  await Promise.all([loadProcessFilter(), loadEntries()]);
}

async function openEditor(id) {
  state.editingId = id;
  $("candidate-box").innerHTML = "";
  $("history-box").textContent = "";
  if (id) {
    const entry = await api(`/api/entries/${encodeURIComponent(id)}`);
    $("editor-title").textContent = `编辑文案 ${entry.id}`;
    $("ed-code").value = entry.errorCode;
    $("ed-process").value = entry.processId;
    $("ed-version").value = entry.processVersion;
    $("ed-locale").value = entry.locale;
    $("ed-title").value = entry.title || "";
    $("ed-message").value = entry.message || "";
    $("ed-note").value = entry.userNote || "";
    $("ed-ticket").value = entry.supportTicket || "";
    $("ed-recovery").value = JSON.stringify(entry.recovery || [], null, 2);
    $("history-box").textContent = JSON.stringify(entry.history || [], null, 2);
    ["ed-code", "ed-process", "ed-version", "ed-locale"].forEach((field) => {
      $(field).disabled = true;
    });
  } else {
    $("editor-title").textContent = "新建文案条目";
    ["ed-code", "ed-process", "ed-version", "ed-locale"].forEach((field) => {
      $(field).disabled = false;
    });
    ["ed-title", "ed-message", "ed-note", "ed-ticket", "ed-recovery"].forEach((field) => {
      $(field).value = field === "ed-recovery" ? "[]" : "";
    });
    $("ed-version").value = "1";
  }
  $("editor").classList.remove("hidden");
}

window.openEditor = openEditor;

function readEditorForm() {
  let recovery = [];
  const rawRecovery = $("ed-recovery").value.trim();
  if (rawRecovery) {
    recovery = JSON.parse(rawRecovery);
    if (!Array.isArray(recovery)) throw new Error("恢复动作必须是 JSON 数组");
  }
  return {
    errorCode: $("ed-code").value.trim(),
    processId: $("ed-process").value.trim(),
    processVersion: Number($("ed-version").value),
    locale: $("ed-locale").value.trim(),
    title: $("ed-title").value,
    message: $("ed-message").value,
    userNote: $("ed-note").value,
    supportTicket: $("ed-ticket").value,
    recovery,
  };
}

$("btn-cancel").addEventListener("click", () => $("editor").classList.add("hidden"));

$("btn-save").addEventListener("click", async () => {
  try {
    const body = readEditorForm();
    if (state.editingId) {
      await api(`/api/entries/${encodeURIComponent(state.editingId)}`, {
        method: "PUT",
        headers: { "X-Edited-By": "web-editor" },
        body,
      });
    } else {
      await api("/api/entries", { method: "POST", body });
    }
    $("editor").classList.add("hidden");
    await loadEntries();
  } catch (err) {
    alert(`保存失败：${err.message}`);
  }
});

$("btn-publish").addEventListener("click", async () => {
  if (!state.editingId) {
    alert("请先保存条目，再发布。");
    return;
  }
  try {
    const updated = await api(`/api/entries/${encodeURIComponent(state.editingId)}/publish`, {
      method: "POST",
      headers: { "X-Edited-By": "web-editor" },
    });
    $("history-box").textContent = JSON.stringify(updated.history, null, 2);
    await loadEntries();
  } catch (err) {
    alert(`发布失败：${err.message}`);
  }
});

$("btn-archive").addEventListener("click", async () => {
  if (!state.editingId) return;
  try {
    const updated = await api(`/api/entries/${encodeURIComponent(state.editingId)}/archive`, {
      method: "POST",
      headers: { "X-Edited-By": "web-editor" },
    });
    $("history-box").textContent = JSON.stringify(updated.history, null, 2);
    $("editor").classList.add("hidden");
    await loadEntries();
  } catch (err) {
    alert(`归档失败：${err.message}`);
  }
});

$("btn-candidates").addEventListener("click", async () => {
  if (!state.editingId) {
    alert("请先保存条目，再生成候选。");
    return;
  }
  try {
    const candidates = await api(
      `/api/entries/${encodeURIComponent(state.editingId)}/candidates`,
    );
    $("candidate-box").innerHTML = candidates.map((candidate) => `
      <div class="candidate">
        <strong>${esc(candidate.style)}（${esc(candidate.locale)}）</strong>
        <p>${esc(candidate.content)}</p>
        <button onclick='applyCandidate(${JSON.stringify(candidate.content)})'>套用到用户说明</button>
      </div>`).join("");
  } catch (err) {
    alert(`候选生成失败：${err.message}`);
  }
});

window.applyCandidate = function applyCandidate(content) {
  $("ed-note").value = content;
};

async function loadReviewQueue() {
  const queue = await api("/api/review-queue");
  const latestVersion = {};
  state.processes.forEach((p) => {
    latestVersion[p.id] = Math.max(latestVersion[p.id] || 0, p.version);
  });
  $("review-table").querySelector("tbody").innerHTML = queue.map((entry) => {
    const target = latestVersion[entry.processId] || entry.processVersion;
    return `
      <tr>
        <td>${esc(entry.id)}</td>
        <td>${esc(entry.errorCode)}</td>
        <td>${esc(entry.processId)} v${entry.processVersion} → v${target}</td>
        <td>${esc(entry.locale)}</td>
        <td class="row-actions">
          <button onclick='portEntry("${esc(entry.id)}", ${target})'>移植到 v${target} 重审</button>
          <button class="secondary" onclick="dismissReview('${esc(entry.id)}')">标记已复核</button>
        </td>
      </tr>`;
  }).join("");
}

window.portEntry = async function portEntry(id, targetVersion) {
  try {
    await api(`/api/entries/${encodeURIComponent(id)}/port`, {
      method: "POST",
      headers: { "X-Edited-By": "web-editor" },
      body: { targetVersion },
    });
    await Promise.all([loadProcessFilter(), loadReviewQueue(), loadEntries()]);
  } catch (err) {
    alert(`移植失败：${err.message}`);
  }
};

window.dismissReview = async function dismissReview(id) {
  try {
    await api(`/api/entries/${encodeURIComponent(id)}/clear-review`, { method: "POST" });
    await loadReviewQueue();
  } catch (err) {
    alert(err.message);
  }
};

$("btn-resolve").addEventListener("click", async () => {
  const params = new URLSearchParams({
    errorCode: $("rs-code").value.trim(),
    processId: $("rs-process").value.trim(),
    processVersion: $("rs-version").value,
    locale: $("rs-locale").value.trim(),
  });
  try {
    const result = await api(`/api/resolve?${params}`);
    $("resolve-output").textContent = JSON.stringify(result, null, 2);
  } catch (err) {
    $("resolve-output").textContent =
      `解析被拒绝（缺译时禁止跨流程版本混用）：\n${err.message}`;
  }
});

$("btn-batch").addEventListener("click", async () => {
  const locales = $("ba-locales").value
    .split(",").map((x) => x.trim()).filter(Boolean);
  const body = {
    errorCode: $("ba-code").value.trim(),
    processId: $("ba-process").value.trim(),
    processVersion: Number($("ba-version").value) || 0,
    locales,
    patch: {
      title: $("ba-title").value,
      message: $("ba-message").value,
      supportTicket: $("ba-ticket").value,
    },
    editedBy: "web-batch",
    reason: $("ba-reason").value,
  };
  try {
    const result = await api("/api/batch", { method: "POST", body });
    $("batch-output").textContent =
      `已更新 ${result.updated.length} 条；跳过人工修改 ${result.skippedManualOverride.length} 条\n` +
      JSON.stringify(result, null, 2);
    await loadEntries();
  } catch (err) {
    alert(`批量更新失败：${err.message}`);
  }
});

async function loadCatalog() {
  const [processes, codes] = await Promise.all([
    api("/api/processes"),
    api("/api/error-codes"),
  ]);
  state.processes = processes;
  const grouped = {};
  processes.forEach((p) => {
    (grouped[p.id] ||= []).push(p);
  });
  $("process-list").innerHTML = Object.entries(grouped).map(([id, rows]) => {
    const latest = rows[rows.length - 1];
    return `
      <div class="process-card">
        <strong>${esc(id)}</strong> — ${esc(latest.name)}
        （版本：${rows.map((p) => `v${p.version}`).join(" → ")}）
        <div class="row-actions" style="margin-top:6px">
          <button onclick='bumpProcess("${esc(id)}")'>发布新版本并触发重审</button>
        </div>
      </div>`;
  }).join("");
  $("code-list").innerHTML = codes.map((code) =>
    `<div class="code-card"><strong>${esc(code.code)}</strong> — ${esc(code.name)}</div>`).join("");
}

window.bumpProcess = async function bumpProcess(id) {
  const reason = prompt(`为流程 ${id} 发布新版本的原因？`, "支持流程更新");
  if (reason === null) return;
  try {
    await api(`/api/processes/${encodeURIComponent(id)}/versions`, {
      method: "POST",
      body: { reason },
    });
    await Promise.all([loadCatalog(), loadProcessFilter(), loadEntries()]);
    alert("新版本已创建，关联旧版本的文案已进入重审队列。");
  } catch (err) {
    alert(`流程更新失败：${err.message}`);
  }
};

$("btn-create-process").addEventListener("click", async () => {
  try {
    await api("/api/processes", {
      method: "POST",
      body: {
        id: $("pc-id").value.trim(),
        name: $("pc-name").value,
        description: $("pc-desc").value,
      },
    });
    $("pc-id").value = "";
    await loadCatalog();
  } catch (err) {
    alert(`创建流程失败：${err.message}`);
  }
});

$("btn-create-code").addEventListener("click", async () => {
  try {
    await api("/api/error-codes", {
      method: "POST",
      body: { code: $("ec-code").value.trim(), name: $("ec-name").value },
    });
    $("ec-code").value = "";
    await loadCatalog();
  } catch (err) {
    alert(`登记错误码失败：${err.message}`);
  }
});

async function loadChangelog() {
  const records = await api("/api/changelog");
  $("changelog-table").querySelector("tbody").innerHTML = records
    .slice().reverse().map((record) => `
      <tr>
        <td>${esc(new Date(record.at).toLocaleString())}</td>
        <td>${esc(record.type)}</td>
        <td>${esc(record.processId || "—")}</td>
        <td>${record.fromVersion || ""} → ${record.toVersion || ""}</td>
        <td>${esc(record.entryId || "—")}</td>
        <td>${esc(record.reason || "")}</td>
      </tr>`).join("");
}

refreshAll();

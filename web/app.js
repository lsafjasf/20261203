"use strict";

const state = { contract: null, fixtures: null, mockState: null };

async function getJSON(url) {
  const resp = await fetch(url);
  if (!resp.ok) throw new Error(url + " -> " + resp.status);
  return resp.json();
}

async function refresh() {
  [state.contract, state.fixtures, state.mockState] = await Promise.all([
    getJSON("/mock/contract"),
    getJSON("/mock/fixtures"),
    getJSON("/mock/state"),
  ]);
  document.getElementById("contract-meta").textContent =
    "契约版本 " + state.contract.version +
    " · 来源 " + state.mockState.contract.sourcePath +
    " · sha256 " + state.mockState.contract.sha256.slice(0, 12);
  renderResources();
  renderErrors();
  renderConflicts();
}

function entryIndex() {
  const map = new Map();
  for (const entry of state.fixtures) map.set(entry.id, entry);
  return map;
}

function renderResources() {
  const entries = entryIndex();
  const panel = document.getElementById("tab-resources");
  panel.innerHTML = "";
  for (const res of state.contract.resources) {
    const card = document.createElement("div");
    card.className = "resource";
    const title = document.createElement("h3");
    title.innerHTML = '<span class="method ' + res.method + '">' + res.method +
      "</span><code>" + res.path + "</code> " + escapeHTML(res.name);
    card.appendChild(title);

    const row = document.createElement("div");
    row.className = "responses";
    for (const resp of res.responses) {
      const id = res.method + " " + res.path + " -> " + resp.status;
      const entry = entries.get(id);
      const pill = document.createElement("button");
      pill.type = "button";
      pill.className = "pill kind-" + resp.kind +
        (entry && entry.invalid ? " invalid" : "");
      pill.textContent = resp.status + " " + resp.kind;
      pill.addEventListener("click", () => showFixture(id));
      row.appendChild(pill);
    }
    card.appendChild(row);
    card.appendChild(metaLine(res));
    panel.appendChild(card);
  }
}

function metaLine(res) {
  const div = document.createElement("div");
  div.className = "meta-line";
  const related = [];
  for (const resp of res.responses) {
    for (const link of resp.related || []) {
      related.push(link.rel + " -> " + link.method + " " + link.path);
    }
  }
  div.textContent = related.length
    ? "关联资源: " + related.join("; ")
    : "无关联资源";
  return div;
}

async function showFixture(id) {
  const data = await getJSON("/mock/fixture?id=" + encodeURIComponent(id));
  const body = {
    id: data.fixture.id,
    status: data.fixture.status,
    kind: data.fixture.kind,
    fingerprint: data.fixture.fingerprint,
    manual: data.fixture.manual,
    provenance: data.fixture.provenance,
    body: data.fixture.body,
  };
  openDetail(JSON.stringify(body, null, 2));
}

function renderErrors() {
  const panel = document.getElementById("tab-errors");
  let html = "<table><thead><tr><th>状态码</th><th>错误码</th><th>消息</th><th>说明</th></tr></thead><tbody>";
  for (const e of state.contract.errors) {
    html += "<tr><td>" + e.status + "</td><td><code>" + escapeHTML(e.code) +
      "</code></td><td>" + escapeHTML(e.message) +
      "</td><td>" + escapeHTML(e.description || "") + "</td></tr>";
  }
  panel.innerHTML = html + "</tbody></table>";
}

async function renderSnapshotsPanel() {
  const panel = document.getElementById("tab-snapshots");
  panel.innerHTML = '<p class="empty">选择一个夹具查看版本快照…</p>';
  const select = document.createElement("select");
  for (const entry of state.fixtures) {
    const opt = document.createElement("option");
    opt.value = entry.id;
    opt.textContent = entry.id;
    select.appendChild(opt);
  }
  const table = document.createElement("div");
  select.addEventListener("change", async () => {
    const snaps = await getJSON("/mock/snapshots?id=" + encodeURIComponent(select.value));
    if (!snaps.length) {
      table.innerHTML = '<p class="empty">暂无快照</p>';
      return;
    }
    table.innerHTML = "<table><thead><tr><th>版本</th><th>原因</th><th>时间</th></tr></thead><tbody>" +
      snaps.map((s) => "<tr><td>v" + String(s.sequence).padStart(3, "0") +
        "</td><td>" + escapeHTML(s.reason) +
        "</td><td>" + s.timestamp + "</td></tr>").join("") + "</tbody></table>";
  });
  panel.innerHTML = "";
  panel.appendChild(select);
  panel.appendChild(table);
  if (state.fixtures.length) select.dispatchEvent(new Event("change"));
}

function renderConflicts() {
  const panel = document.getElementById("tab-conflicts");
  const conflicts = state.mockState.conflicts || [];
  if (!conflicts.length) {
    panel.innerHTML = '<p class="empty">暂无失效的人工修改。</p>';
    return;
  }
  panel.innerHTML = "<table><thead><tr><th>夹具</th><th>失效原因</th><th>检测时间</th><th>备份文件</th></tr></thead><tbody>" +
    conflicts.map((c) => "<tr><td><code>" + escapeHTML(c.id) + "</code></td><td>" +
      escapeHTML(c.reason) + "</td><td>" + c.detectedAt +
      "</td><td><code>" + escapeHTML(c.backupFile) + "</code></td></tr>").join("") +
    "</tbody></table>";
}

function openDetail(text) {
  document.getElementById("detail-body").textContent = text;
  document.getElementById("detail").hidden = false;
}

function escapeHTML(value) {
  return String(value)
    .replaceAll("&", "&amp;").replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;").replaceAll('"', "&quot;");
}

document.getElementById("detail-close").addEventListener("click", () => {
  document.getElementById("detail").hidden = true;
});
document.querySelectorAll(".tabs button").forEach((button) => {
  button.addEventListener("click", () => {
    document.querySelectorAll(".tabs button").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab-panel").forEach((p) => { p.hidden = true; p.classList.remove("active"); });
    button.classList.add("active");
    const panel = document.getElementById("tab-" + button.dataset.tab);
    panel.hidden = false;
    panel.classList.add("active");
    if (button.dataset.tab === "snapshots") renderSnapshotsPanel();
  });
});

refresh().catch((err) => {
  document.getElementById("contract-meta").textContent = "加载失败: " + err.message;
});

const api = async (path, options = {}) => {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || `请求失败 ${response.status}`);
  return data;
};

const escapeHTML = (value) =>
  String(value ?? "").replace(/[&<>"']/g, (ch) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));

const shortKey = (key) => `<span class="mono" title="${escapeHTML(key)}">${escapeHTML(key.slice(0, 12))}…</span>`;

async function loadCoverage() {
  const view = await api("/api/coverage");
  document.getElementById("coverage-percent").textContent = `${view.coverage_percent}%`;
  document.getElementById("covered-count").textContent =
    `${view.covered_tag_count}/${view.total_tag_count}`;
  document.getElementById("active-count").textContent = view.active_samples;
  document.getElementById("coverage-bar").style.width = `${view.coverage_percent}%`;
  document.getElementById("coverage-rows").innerHTML = view.tags
    .map((item) => `<tr><td>${escapeHTML(item.tag)}</td><td>${item.count}</td>
      <td><span class="badge ${item.covered ? "ok" : "miss"}">${item.covered ? "已覆盖" : "未覆盖"}</span></td></tr>`)
    .join("");
}

async function loadSamples() {
  const samples = await api("/api/samples");
  document.getElementById("sample-rows").innerHTML = samples.map((sample) => {
    const withdrawn = sample.status === "withdrawn";
    const action = withdrawn
      ? `<span class="badge off">已撤回</span>`
      : `<button class="danger" data-withdraw="${sample.id}">撤回</button>`;
    return `<tr>
      <td class="mono">${escapeHTML(sample.id)}</td>
      <td class="truncate" title="${escapeHTML(sample.content)}">${escapeHTML(sample.content)}</td>
      <td>${sample.tags.map(escapeHTML).join("、")}</td>
      <td>${escapeHTML(sample.source_name)} / ${escapeHTML(sample.source_version)}</td>
      <td>${shortKey(sample.dedup_key)}</td>
      <td><span class="badge ${withdrawn ? "off" : "ok"}">${withdrawn ? "已撤回" : "有效"}</span></td>
      <td>${action}</td>
    </tr>`;
  }).join("");

  document.querySelectorAll("[data-withdraw]").forEach((button) => {
    button.addEventListener("click", () => withdraw(button.dataset.withdraw));
  });
}

async function loadSnapshots() {
  const snapshots = await api("/api/snapshots");
  document.getElementById("snapshot-rows").innerHTML = snapshots.map((snap) => {
    const delta = snap.coverage_percent - snap.prev_percent;
    const deltaText = `${snap.prev_percent}% → ${snap.coverage_percent}% (${delta >= 0 ? "+" : ""}${delta.toFixed(2)})`;
    return `<tr>
      <td class="mono">${escapeHTML(snap.id)}</td>
      <td>${escapeHTML(snap.reason)}${snap.locked ? ' <span class="badge ok">已锁定</span>' : ""}</td>
      <td>${escapeHTML(snap.created_at)}</td>
      <td>${snap.sample_ids.length}</td>
      <td>${deltaText}</td>
      <td class="mono">${escapeHTML(snap.parent_id || "—")}</td>
    </tr>`;
  }).join("");
}

async function loadWithdrawals() {
  const records = await api("/api/withdrawals");
  document.getElementById("withdrawal-rows").innerHTML = records.length
    ? records.map((record) => `<tr>
        <td class="mono">${escapeHTML(record.id)}</td>
        <td class="mono">${escapeHTML(record.sample_id)}</td>
        <td>${escapeHTML(record.reason)}</td>
        <td>${record.affected_snapshot_ids.map(escapeHTML).join("<br>")}</td>
        <td class="mono">${escapeHTML(record.new_snapshot_id)}</td>
      </tr>`).join("")
    : `<tr><td colspan="5" class="badge off">暂无撤回记录</td></tr>`;
}

async function loadSuggestions() {
  const suggestions = await api("/api/suggestions?limit=5");
  document.getElementById("suggestion-list").innerHTML = suggestions
    .map((item) => `<li><strong>${escapeHTML(item.tag)}</strong>：${escapeHTML(item.content)}
      <span class="badge miss">${escapeHTML(item.reason)}</span></li>`)
    .join("");
}

async function withdraw(sampleId) {
  const reason = prompt("请输入撤回原因：");
  if (!reason) return;
  try {
    const record = await api(`/api/samples/${sampleId}/withdraw`, {
      method: "POST",
      body: JSON.stringify({ reason }),
    });
    alert(`撤回成功，派生快照 ${record.new_snapshot_id}`);
    refreshAll();
  } catch (err) {
    alert(err.message);
  }
}

function parseItems(raw) {
  return raw.split("\n").map((line) => line.trim()).filter(Boolean).map((line) => {
    const tags = [];
    const content = line.replace(/#([^\s#]+)/g, (_, tag) => {
      tags.push(tag);
      return "";
    }).trim();
    return { content, tags };
  }).filter((item) => item.content);
}

function showResult(payload) {
  const box = document.getElementById("import-result");
  box.classList.remove("hidden");
  box.textContent = JSON.stringify(payload, null, 2);
}

document.getElementById("import-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const body = {
    source: document.getElementById("source").value,
    version: document.getElementById("version").value,
    items: parseItems(document.getElementById("items").value),
  };
  try {
    const result = await api("/api/imports", { method: "POST", body: JSON.stringify(body) });
    showResult(result);
    event.target.reset();
    refreshAll();
  } catch (err) {
    alert(err.message);
  }
});

document.getElementById("scan-btn").addEventListener("click", async () => {
  const lines = parseItems(document.getElementById("items").value);
  const scans = await Promise.all(lines.map((item) => api("/api/privacy-scan", {
    method: "POST",
    body: JSON.stringify({ content: item.content }),
  })));
  showResult(scans);
});

document.getElementById("refresh-suggestions").addEventListener("click", loadSuggestions);

async function refreshAll() {
  await Promise.all([loadCoverage(), loadSamples(), loadSnapshots(), loadWithdrawals(), loadSuggestions()]);
}

refreshAll().catch((err) => alert(err.message));

"use strict";

const $ = (sel) => document.querySelector(sel);

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.hidden = false;
  clearTimeout(toast._t);
  toast._t = setTimeout(() => { el.hidden = true; }, 4000);
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

async function loadContracts() {
  const contracts = await api("/api/contracts");
  const tbody = $("#contracts-table tbody");
  tbody.innerHTML = "";
  const filter = $("#case-filter");
  const current = filter.value;
  filter.innerHTML = '<option value="">全部契约</option>';
  for (const c of contracts) {
    const tr = document.createElement("tr");
    tr.innerHTML =
      `<td class="mono">${esc(c.id)}</td>` +
      `<td class="mono">${esc(c.method)} ${esc(c.path)}</td>` +
      `<td>${esc(c.framework)} @ ${esc(c.frameworkVersion)}</td>` +
      `<td class="mono">${esc(c.snapshot)}</td>` +
      `<td></td>`;
    const td = tr.lastElementChild;
    const genBtn = document.createElement("button");
    genBtn.className = "small";
    genBtn.textContent = "生成 / 重试";
    genBtn.onclick = () => generate(c.id);
    const delBtn = document.createElement("button");
    delBtn.className = "small ghost";
    delBtn.textContent = "删除";
    delBtn.onclick = () => removeContract(c.id);
    td.append(genBtn, " ", delBtn);
    tbody.appendChild(tr);

    const opt = document.createElement("option");
    opt.value = c.id;
    opt.textContent = c.id;
    filter.appendChild(opt);
  }
  filter.value = current;
}

async function loadCoverage() {
  const list = await api("/api/coverage");
  const box = $("#coverage");
  box.innerHTML = "";
  for (const cov of list) {
    const div = document.createElement("div");
    div.className = "cov-contract";
    const fields = cov.fields.map((f) =>
      `<span class="cov-field ${f.covered ? "ok" : "miss"}">${esc(f.field)}${f.covered ? "" : "（未覆盖）"}</span>`
    ).join("");
    div.innerHTML =
      `<strong class="mono">${esc(cov.contractId)}</strong> ` +
      `<span class="mono">${esc(cov.framework)} @ ${esc(cov.frameworkVersion)}</span> · ` +
      `覆盖 ${cov.coveredCount}/${cov.totalCount} 字段 · ` +
      `active ${cov.activeCases} / stale ${cov.staleCases} / failed ${cov.failedCases} · ` +
      `上次去重 ${cov.dedupedLastRun} 条` +
      (cov.fullyCovered ? ' · <span class="badge active">全覆盖</span>'
                        : ' · <span class="badge failed">未全覆盖，不计通过</span>') +
      `<div class="cov-fields">${fields}</div>`;
    box.appendChild(div);
  }
  if (list.length === 0) box.textContent = "暂无契约。";
}

async function loadCases() {
  const contractId = $("#case-filter").value;
  const q = contractId ? `?contractId=${encodeURIComponent(contractId)}` : "";
  const cases = await api("/api/cases" + q);
  const tbody = $("#cases-table tbody");
  tbody.innerHTML = "";
  for (const tc of cases) {
    const tr = document.createElement("tr");
    const assertions = tc.assertions.map((a) => `<li>${esc(a)}</li>`).join("");
    tr.innerHTML =
      `<td class="mono">${esc(tc.id)}</td>` +
      `<td>${esc(tc.title)}${tc.manualEdited ? ' <span class="badge manual">人工</span>' : ""}</td>` +
      `<td class="mono">${esc(tc.source)}</td>` +
      `<td><span class="badge ${esc(tc.status)}">${esc(tc.status)}</span>` +
      (tc.lastError ? `<div class="mono" title="${esc(tc.lastError)}">⚠ ${esc(tc.lastError)}</div>` : "") +
      `<div class="mono">snap ${esc(tc.contractSnapshot)}</div></td>` +
      `<td><ul class="assertions">${assertions}</ul></td>` +
      `<td class="mono">${tc.fieldsCovered.map(esc).join(", ")}</td>` +
      `<td></td>`;
    const td = tr.lastElementChild;
    const editBtn = document.createElement("button");
    editBtn.className = "small warn";
    editBtn.textContent = "人工修改";
    editBtn.onclick = () => editCase(tc);
    td.appendChild(editBtn);
    tbody.appendChild(tr);
  }
}

async function generate(contractId) {
  try {
    const res = await api(`/api/generate/${encodeURIComponent(contractId)}`, { method: "POST" });
    toast(`生成 ${res.created.length} 条，复活过期 ${res.revived.length} 条，重试恢复 ${res.retried.length} 条，` +
          `去重 ${res.deduped} 条，失败 ${res.failed.length} 条，跳过人工 ${res.skippedManual} 条`);
    await refresh();
  } catch (e) { toast("生成失败：" + e.message); }
}

async function removeContract(id) {
  if (!confirm(`删除契约 ${id} 及其全部用例？`)) return;
  await api(`/api/contracts/${encodeURIComponent(id)}`, { method: "DELETE" });
  await refresh();
}

async function editCase(tc) {
  const title = prompt("标题（留空保持不变）", tc.title);
  if (title === null) return;
  const assertions = prompt("断言（每行一条，留空保持不变）", tc.assertions.join("\n"));
  if (assertions === null) return;
  const body = { title: title || "", assertions: assertions ? assertions.split("\n").filter(Boolean) : null };
  await api(`/api/cases/${encodeURIComponent(tc.id)}/manual`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  toast("已标记为人工修改，重跑不会覆盖");
  await refresh();
}

async function saveContract(ev) {
  ev.preventDefault();
  const form = ev.target;
  let fields = [];
  const raw = form.fields.value.trim();
  if (raw) {
    try { fields = JSON.parse(raw); }
    catch { toast("字段 JSON 解析失败"); return; }
  }
  const body = {
    id: form.id.value.trim(),
    method: form.method.value.trim(),
    path: form.path.value.trim(),
    framework: "go test",
    frameworkVersion: form.frameworkVersion.value.trim() || "go1.24",
    fields,
    mockFlaky: form.mockFlaky.checked,
  };
  try {
    const res = await api("/api/contracts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    toast(res.changed
      ? `契约已更新，快照 ${res.snapshot}，${res.staleMarked} 条相关用例标记过期`
      : `契约已保存，快照 ${res.snapshot}，无变更`);
    await refresh();
  } catch (e) { toast("保存失败：" + e.message); }
}

async function refresh() {
  await Promise.all([loadContracts(), loadCases(), loadCoverage()]);
}

$("#contract-form").addEventListener("submit", saveContract);
$("#refresh").addEventListener("click", refresh);
$("#case-filter").addEventListener("change", loadCases);
refresh().catch((e) => toast("加载失败：" + e.message));

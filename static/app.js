"use strict";

const $ = (id) => document.getElementById(id);
let currentDataset = null;

async function api(method, url, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    if (typeof body === "string") {
      opts.body = body;
    } else {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
  }
  const resp = await fetch(url, opts);
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    const err = new Error(data.error || ("HTTP " + resp.status));
    err.payload = data;
    throw err;
  }
  return data;
}

function esc(s) {
  return String(s == null ? "" : s)
    .replace(/&/g, "&amp;").replace(/</g, "&lt;")
    .replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

async function loadDatasets() {
  const list = await api("GET", "/api/datasets");
  const sel = $("dsSelect");
  sel.innerHTML = "";
  for (const d of list) {
    const opt = document.createElement("option");
    opt.value = d.id;
    opt.textContent = d.name + " (v" + d.version + ", " + d.id + ")";
    sel.appendChild(opt);
  }
  if (list.length > 0) {
    const keep = currentDataset && list.some((d) => d.id === currentDataset.id);
    sel.value = keep ? currentDataset.id : list[0].id;
    await selectDataset(sel.value);
  }
}

async function selectDataset(id) {
  currentDataset = await api("GET", "/api/datasets/" + id);
  $("dsMeta").textContent =
    "版本 v" + currentDataset.version + " · " +
    currentDataset.fields.length + " 个字段 · 采样 " +
    currentDataset.samples.length + " 行";
  $("fieldCard").hidden = false;
  $("mappingCard").hidden = false;
  $("assetCard").hidden = false;
  renderFields();
  renderMappingFieldOptions();
  await Promise.all([renderMappings(), renderAssets()]);
}

function renderFields() {
  const tbody = $("fieldTable").querySelector("tbody");
  tbody.innerHTML = "";
  for (const f of currentDataset.fields) {
    const tr = document.createElement("tr");
    const srcCls = f.source === "manual" ? "manual" : (f.source === "mock" ? "mock" : "");
    const conf = f.lowConfidence
      ? '<span class="lowconf">⚠ ' + f.confidence + "</span>"
      : String(f.confidence);
    tr.innerHTML =
      "<td>" + esc(f.name) + (f.locked ? " 🔒" : "") + "</td>" +
      '<td><select data-k="type">' + typeOptions(f.type) + "</select></td>" +
      '<td><input type="text" data-k="unit" value="' + esc(f.unit) + '" size="5"></td>' +
      '<td><input type="checkbox" data-k="isPrimaryKey"' + (f.isPrimaryKey ? " checked" : "") + "></td>" +
      '<td><select data-k="sensitivity">' + sensOptions(f.sensitivity) + "</select></td>" +
      "<td>" + conf + "</td>" +
      '<td><span class="badge ' + srcCls + '">' + esc(f.source) + "</span></td>" +
      '<td><input type="text" data-k="description" value="' + esc(f.description) + '" size="18"></td>' +
      '<td><button class="saveField">保存</button></td>';
    tr.querySelector(".saveField").addEventListener("click", () => saveField(f.name, tr));
    tbody.appendChild(tr);
  }
}

function typeOptions(cur) {
  return ["string", "int", "float", "bool", "date"]
    .map((t) => "<option" + (t === cur ? " selected" : "") + ">" + t + "</option>")
    .join("");
}

function sensOptions(cur) {
  const all = ["", "email", "phone", "idcard", "bankcard", "name", "address"];
  return all
    .map((t) => '<option value="' + t + '"' + (t === (cur || "") ? " selected" : "") + ">" +
      (t || "无") + "</option>")
    .join("");
}

async function saveField(name, tr) {
  const val = (k) => {
    const el = tr.querySelector('[data-k="' + k + '"]');
    return el.type === "checkbox" ? el.checked : el.value;
  };
  try {
    await api("PUT", "/api/datasets/" + currentDataset.id + "/fields/" + encodeURIComponent(name), {
      type: val("type"),
      unit: val("unit"),
      sensitivity: val("sensitivity"),
      description: val("description"),
      isPrimaryKey: val("isPrimaryKey"),
      lock: true,
    });
    await selectDataset(currentDataset.id);
  } catch (e) {
    alert("保存失败: " + e.message);
  }
}

function renderMappingFieldOptions() {
  const sel = $("mapField");
  sel.innerHTML = "";
  for (const f of currentDataset.fields) {
    const opt = document.createElement("option");
    opt.value = f.name;
    opt.textContent = f.name + " (" + f.type + ")";
    sel.appendChild(opt);
  }
}

async function renderMappings() {
  const list = await api("GET", "/api/datasets/" + currentDataset.id + "/mappings");
  const tbody = $("mappingTable").querySelector("tbody");
  tbody.innerHTML = "";
  for (const m of list) {
    const changes = m.changes
      .map((c) => c.field +
        (c.newName ? " → " + c.newName : "") +
        (c.newType ? " : " + c.newType : ""))
      .join("; ");
    const tr = document.createElement("tr");
    tr.innerHTML =
      "<td>" + esc(m.id) + "</td>" +
      "<td>v" + m.fromVersion + " → v" + m.toVersion + "</td>" +
      "<td>" + esc(changes) + (m.error ? '<br><span class="status-failed">' + esc(m.error) + "</span>" : "") + "</td>" +
      "<td>" + (m.affectedAssets && m.affectedAssets.length ? esc(m.affectedAssets.join(", ")) : "无") + "</td>" +
      '<td class="status-' + esc(m.status) + '">' + esc(m.status) + "</td>" +
      "<td></td>";
    if (m.status === "applied") {
      const btn = document.createElement("button");
      btn.textContent = "回退";
      btn.className = "danger";
      btn.addEventListener("click", () => rollback(m.id));
      tr.lastElementChild.appendChild(btn);
    }
    tbody.appendChild(tr);
  }
}

async function rollback(mid) {
  if (!confirm("确认回退映射 " + mid + "？")) return;
  try {
    await api("POST", "/api/datasets/" + currentDataset.id + "/mappings/" + mid + "/rollback");
    await selectDataset(currentDataset.id);
  } catch (e) {
    alert("回退失败: " + e.message);
  }
}

async function renderAssets() {
  const list = await api("GET", "/api/assets");
  const tbody = $("assetTable").querySelector("tbody");
  tbody.innerHTML = "";
  for (const a of list) {
    if (a.datasetId !== currentDataset.id) continue;
    const tr = document.createElement("tr");
    tr.innerHTML =
      "<td>" + esc(a.id) + "</td><td>" + esc(a.name) + "</td>" +
      "<td>" + esc(a.kind) + "</td><td>" + esc((a.fields || []).join(", ")) + "</td>";
    tbody.appendChild(tr);
  }
}

$("uploadBtn").addEventListener("click", async () => {
  const file = $("csvFile").files[0];
  if (!file) { $("uploadMsg").textContent = "请选择 CSV 文件"; return; }
  const text = await file.text();
  const name = $("dsName").value.trim() || file.name.replace(/\.csv$/i, "");
  try {
    const ds = await api("POST", "/api/datasets?name=" + encodeURIComponent(name), text);
    $("uploadMsg").textContent = "已创建 " + ds.id + "，完成自动推断";
    await loadDatasets();
  } catch (e) {
    $("uploadMsg").textContent = "上传失败: " + e.message;
  }
});

$("refreshBtn").addEventListener("click", loadDatasets);
$("dsSelect").addEventListener("change", (e) => selectDataset(e.target.value));

$("reinferBtn").addEventListener("click", async () => {
  if (!currentDataset) return;
  try {
    const r = await api("POST", "/api/datasets/" + currentDataset.id + "/reinfer");
    $("dsMeta").textContent =
      "批量重跑完成：更新 " + r.updated + " 个未锁定字段，跳过 " + r.skipped + " 个已锁定字段";
    await selectDataset(currentDataset.id);
  } catch (e) {
    alert("重跑失败: " + e.message);
  }
});

$("applyMapBtn").addEventListener("click", async () => {
  if (!currentDataset) return;
  const change = { field: $("mapField").value };
  if ($("mapNewName").value.trim()) change.newName = $("mapNewName").value.trim();
  if ($("mapNewType").value) change.newType = $("mapNewType").value;
  if (!change.newName && !change.newType) {
    $("mapMsg").textContent = "请至少填写新名称或新类型";
    return;
  }
  try {
    const m = await api("POST", "/api/datasets/" + currentDataset.id + "/mappings", { changes: [change] });
    $("mapMsg").textContent =
      "映射 " + m.id + " 已应用，v" + m.fromVersion + " → v" + m.toVersion +
      "，受影响资产: " + (m.affectedAssets.length ? m.affectedAssets.join(", ") : "无");
    await selectDataset(currentDataset.id);
  } catch (e) {
    const p = e.payload || {};
    $("mapMsg").textContent = "映射失败（已记录 failed，可重试）: " + (p.error || e.message);
    await renderMappings();
  }
});

$("addAssetBtn").addEventListener("click", async () => {
  if (!currentDataset) return;
  const fields = $("assetFields").value.split(",").map((s) => s.trim()).filter(Boolean);
  try {
    await api("POST", "/api/assets", {
      name: $("assetName").value.trim(),
      kind: $("assetKind").value,
      datasetId: currentDataset.id,
      fields: fields,
    });
    $("assetName").value = "";
    $("assetFields").value = "";
    await renderAssets();
  } catch (e) {
    alert("注册失败: " + e.message);
  }
});

loadDatasets().catch(() => {});

"use strict";

const state = {
  tables: null,
  suggestion: null,
  config: null,
  preview: null,
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const text = await resp.text();
  const body = text ? JSON.parse(text) : {};
  if (!resp.ok) {
    throw new Error(body.error || `HTTP ${resp.status}`);
  }
  return body;
}

function toast(msg, kind = "info") {
  const el = document.createElement("div");
  el.className = `toast-item ${kind}`;
  el.textContent = msg;
  $("toast").appendChild(el);
  setTimeout(() => el.remove(), 4200);
}

function esc(v) {
  if (v === null || v === undefined) return "<em class=\"muted\">NULL</em>";
  return String(v).replace(/[&<>"]/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
}

function pill(text, kind) {
  return `<span class="pill ${kind}">${esc(text)}</span>`;
}

async function loadTables() {
  state.tables = await api("/api/tables");
  const { left, right } = state.tables;
  $("schema-badge").textContent =
    `${left.name} ${left.schemaVersion} / ${right.name} ${right.schemaVersion}`;
  $("schema-badge").classList.toggle(
    "drifted", left.schemaVersion.includes("drift") || right.schemaVersion.includes("drift"));

  fillKeySelect($("left-key"), left);
  fillKeySelect($("right-key"), right);
  renderTables();
}

function fillKeySelect(select, table) {
  select.innerHTML = "";
  for (const col of table.columns) {
    const opt = document.createElement("option");
    opt.value = col.name;
    opt.textContent = `${col.name}${col.isPK ? " (PK)" : ""}${col.unique ? " (unique)" : ""}`;
    select.appendChild(opt);
  }
}

function renderTables() {
  const { left, right } = state.tables;
  const rightNames = new Set(right.columns.map((c) => c.name));
  const leftNames = new Set(left.columns.map((c) => c.name));
  $("tables").innerHTML = [left, right].map((t, i) => {
    const otherNames = i === 0 ? rightNames : leftNames;
    const pks = t.pkCandidates.map((k) => k.join(", ")).join(" | ");
    const rows = t.columns.map((c) => `
      <tr>
        <td>${esc(c.name)}</td>
        <td>${esc(c.dataType)}</td>
        <td>${c.nullable ? "是" : "否"}</td>
        <td>${c.isPK ? pill("主键候选", "ok") : ""}</td>
        <td>${c.unique ? pill("唯一", "ok") : pill("非唯一", "warn")}</td>
        <td>${otherNames.has(c.name) ? pill("对侧重名", "bad") : ""}</td>
      </tr>`).join("");
    return `
      <h3>${esc(t.name)} <span class="muted">schema: ${esc(t.schemaVersion)} · 行数: ${t.rows.length} · 主键候选: ${esc(pks)}</span></h3>
      <div class="table-wrap"><table>
        <thead><tr><th>列</th><th>类型</th><th>可空</th><th>主键</th><th>唯一性</th><th>重名</th></tr></thead>
        <tbody>${rows}</tbody>
      </table></div>`;
  }).join("");
}

async function analyze() {
  const body = {
    leftKeys: [$("left-key").value],
    rightKeys: [$("right-key").value],
  };
  state.suggestion = await api("/api/suggestions", {
    method: "POST",
    body: JSON.stringify(body),
  });
  renderSuggestion();
}

function keyStatsBlock(stats) {
  const uniquePill = stats.unique ? pill("键唯一", "ok") : pill("键非唯一（有重复）", "bad");
  return `
    <div>
      ${uniquePill}
      ${stats.nullRows > 0 ? pill(`NULL 键 ${stats.nullRows} 行`, "bad") : pill("无 NULL 键", "ok")}
      <span class="muted">列: ${esc(stats.columns.join(", "))} · 总行 ${stats.totalRows} ·
      不同键 ${stats.distinctKeys} · 重复组 ${stats.dupeGroups} · 最大扇出 ${stats.maxFanOut}</span>
    </div>`;
}

function renderSuggestion() {
  const sug = state.suggestion;
  if (!sug) return;
  const rel = sug.relationship;
  const relKind = rel.conflicted ? "bad" : "ok";
  const riskRows = sug.risks.map((r) => `
    <tr>
      <td>${esc(r.joinType)}</td>
      <td>${r.lostLeftRows} (${r.lossPctLeft.toFixed(1)}%)</td>
      <td>${r.lostRightRows} (${r.lossPctRight.toFixed(1)}%)</td>
      <td>${r.nullKeyLeftRows} / ${r.nullKeyRightRows}</td>
      <td>${r.maxFanOut}</td>
      <td>${r.outputRows}</td>
      <td>${(r.warnings || []).map((w) => pill(w, "warn")).join("")}</td>
    </tr>`).join("");
  $("suggestion").innerHTML = `
    <h3>键唯一性</h3>
    <p><b>左表 ${esc(sug.leftName)}</b>: ${keyStatsBlock(sug.leftKey)}</p>
    <p><b>右表 ${esc(sug.rightName)}</b>: ${keyStatsBlock(sug.rightKey)}</p>
    <h3>关系判断 ${pill(rel.cardinality, relKind)}
      ${rel.conflicted ? pill("关系冲突: " + rel.conflictMsg, "bad") : pill("无冲突", "ok")}</h3>
    <div class="table-wrap"><table class="risk-table">
      <thead><tr>
        <th>连接类型</th><th>左表丢失</th><th>右表丢失</th>
        <th>NULL 键(左/右)</th><th>最大扇出</th><th>输出行数</th><th>风险提示</th>
      </tr></thead>
      <tbody>${riskRows}</tbody>
    </table></div>`;
}

async function createConfig() {
  const body = {
    leftKeys: [$("left-key").value],
    rightKeys: [$("right-key").value],
    joinType: $("join-type").value,
  };
  state.config = await api("/api/configs", {
    method: "POST",
    body: JSON.stringify(body),
  });
  state.preview = await api(`/api/configs/${state.config.id}/preview`);
  renderMapping();
  renderPreview();
  toast("配置已创建，已保留双侧字段映射", "ok");
}

async function updateConfig(payload) {
  if (!state.config) {
    toast("请先创建配置", "err");
    return;
  }
  state.preview = await api(`/api/configs/${state.config.id}`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
  state.config = await api(`/api/configs/${state.config.id}`);
  renderMapping();
  renderPreview();
}

async function recomputeAfterKeyChange() {
  try {
    await updateConfig({
      leftKeys: [$("left-key").value],
      rightKeys: [$("right-key").value],
      joinType: $("join-type").value,
    });
    toast("已按新键重算，已确认转换保持不变", "ok");
  } catch (err) {
    toast(err.message, "err");
  }
}

function renderMapping() {
  if (!state.config) {
    $("mapping").innerHTML = `<p class="muted">尚未创建配置。</p>`;
    return;
  }
  const rows = state.config.mappings.map((m, idx) => {
    const classes = ["mapping-row"];
    if (m.confirmed) classes.push("confirmed");
    if (m.collision) classes.push("collision");
    const source = [m.leftSource && `左:${m.leftSource}`, m.rightSource && `右:${m.rightSource}`]
      .filter(Boolean).join(" ｜ ");
    const disabled = m.confirmed ? "disabled" : "";
    return `
      <div class="${classes.join(" ")}">
        <label>输出别名<input data-alias="${esc(m.outputAlias)}" value="${esc(m.outputAlias)}"
          ${m.confirmed ? "disabled" : ""}></label>
        <span class="muted">${esc(source)}</span>
        <label>启用
          <input type="checkbox" data-role="enabled" data-idx="${idx}" ${m.enabled ? "checked" : ""}>
        </label>
        <label>转换
          <select data-role="transform" data-idx="${idx}" ${disabled}>
            <option value="none" ${m.transform.kind === "none" ? "selected" : ""}>none</option>
            <option value="upper" ${m.transform.kind === "upper" ? "selected" : ""}>upper</option>
            <option value="lower" ${m.transform.kind === "lower" ? "selected" : ""}>lower</option>
          </select>
        </label>
        <button data-role="confirm" data-idx="${idx}" ${m.confirmed ? "disabled" : ""}>
          ${m.confirmed ? "已确认（锁定）" : "确认映射"}
        </button>
        ${m.collision ? pill("列名重名，双侧均保留", "warn") : ""}
      </div>`;
  }).join("");
  $("mapping").innerHTML = rows;
}

function renderPreview() {
  const p = state.preview;
  if (!p) {
    $("preview-meta").innerHTML = `<p class="muted">尚无预览。</p>`;
    $("preview-table").innerHTML = "";
    return;
  }
  const warnings = [];
  if (p.lostLeftRows > 0) warnings.push(pill(`左表丢失 ${p.lostLeftRows} 行`, "bad"));
  if (p.lostRightRows > 0) warnings.push(pill(`右表丢失 ${p.lostRightRows} 行`, "bad"));
  if (p.duplicateGroups > 0) warnings.push(pill(`重复扇出组 ${p.duplicateGroups} 个`, "warn"));
  if (p.structurallyLocked) warnings.push(pill("表结构已锁定", "ok"));
  for (const f of p.overriddenFields || []) {
    warnings.push(pill(`字段覆盖风险: ${f}`, "warn"));
  }
  $("preview-meta").innerHTML = `
    <div>${warnings.join("") || pill("未检测到丢失/重复/覆盖风险", "ok")}</div>
    <p class="muted">连接类型 ${esc(p.joinType)} · 输出列 ${p.outputColumns.length} · 输出行 ${p.totalOutputRows}</p>`;

  const head = "<tr>" + p.outputColumns.map((c) => `<th>${esc(c)}</th>`).join("") + "</tr>";
  const body = p.rows.slice(0, 50).map((row) =>
    "<tr>" + p.outputColumns.map((c) => `<td>${esc(row[c])}</td>`).join("") + "</tr>").join("");
  $("preview-table").innerHTML = `<thead>${head}</thead><tbody>${body}</tbody>`;
}

async function saveMappings() {
  if (!state.config) return;
  await updateConfig({ mappings: state.config.mappings });
}

async function lockStructure() {
  try {
    const lock = await api(`/api/configs/${state.config.id}/lock`, { method: "POST" });
    state.config.lock = lock;
    toast("已锁定表结构版本与行标识", "ok");
    await refreshPreview();
  } catch (err) {
    toast(err.message, "err");
  }
}

async function merge() {
  try {
    const result = await api(`/api/configs/${state.config.id}/merge`, { method: "POST" });
    state.preview = result.preview;
    renderPreview();
    toast(`合并完成，回滚点 ${result.rollbackPoint.id} 已保存`, "ok");
    showMergeStatus();
  } catch (err) {
    toast("合并被拒绝: " + err.message, "err");
  }
}

async function rollback() {
  try {
    const result = await api("/api/rollback", { method: "POST" });
    toast(`已整批回滚至 ${result.rolledBackTo.id}`, "ok");
    showMergeStatus();
  } catch (err) {
    toast(err.message, "err");
  }
}

async function drift() {
  const table = state.tables.right.name;
  await api(`/api/dev/drift/${table}`, { method: "POST" });
  await loadTables();
  toast("已模拟表结构漂移，锁定后的合并将被拒绝", "info");
}

async function showMergeStatus() {
  const merged = await api("/api/merged");
  if (!merged.rows || merged.rows.length === 0) {
    $("merge-status").innerHTML = `<p class="muted">当前无合并数据。</p>`;
    return;
  }
  const rb = merged.rollback;
  $("merge-status").innerHTML = `
    <p>${pill(`合并数据 ${merged.rows.length} 行`, "ok")}
       ${rb ? pill(`回滚点 ${rb.id}${rb.replayed ? "（已消费）" : ""}`, rb.replayed ? "warn" : "ok") : ""}
       <span class="muted">类型 ${esc(merged.joinType)} · 时间 ${esc(merged.mergedAt)}</span></p>`;
}

async function refreshPreview() {
  if (!state.config) return;
  state.preview = await api(`/api/configs/${state.config.id}/preview`);
  renderPreview();
}

function bindMappingEvents() {
  $("mapping").addEventListener("change", async (ev) => {
    const role = ev.target.dataset.role;
    const idx = Number(ev.target.dataset.idx);
    if (!role || Number.isNaN(idx) || !state.config) return;
    const mapping = state.config.mappings[idx];
    if (role === "enabled") {
      mapping.enabled = ev.target.checked;
    } else if (role === "transform") {
      if (mapping.confirmed) {
        toast("已确认转换不可覆盖", "err");
        ev.target.value = mapping.transform.kind;
        return;
      }
      mapping.transform = { kind: ev.target.value };
    }
    try {
      await saveMappings();
      toast("映射已保存并刷新预览", "ok");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("mapping").addEventListener("click", async (ev) => {
    if (ev.target.dataset.role !== "confirm" || !state.config) return;
    const idx = Number(ev.target.dataset.idx);
    state.config.mappings[idx].confirmed = true;
    try {
      await saveMappings();
      renderMapping();
      toast("映射已确认，后续重算不会覆盖", "ok");
    } catch (err) {
      toast(err.message, "err");
    }
  });
}

function bind() {
  $("analyze-btn").addEventListener("click", () => analyze().catch((e) => toast(e.message, "err")));
  $("create-btn").addEventListener("click", () => createConfig().catch((e) => toast(e.message, "err")));
  $("recompute-btn").addEventListener("click", recomputeAfterKeyChange);
  $("join-type").addEventListener("change", () => {
    if (state.config) {
      updateConfig({ joinType: $("join-type").value }).catch((e) => toast(e.message, "err"));
    }
  });
  $("lock-btn").addEventListener("click", lockStructure);
  $("merge-btn").addEventListener("click", merge);
  $("rollback-btn").addEventListener("click", rollback);
  $("drift-btn").addEventListener("click", () => drift().catch((e) => toast(e.message, "err")));
  bindMappingEvents();
}

loadTables()
  .then(() => {
    bind();
    renderMapping();
    renderPreview();
    showMergeStatus();
    return analyze();
  })
  .catch((err) => toast("初始化失败: " + err.message, "err"));

const $ = (sel) => document.querySelector(sel);
let currentExp = null;
let currentValidation = null;

async function api(path, options) {
  const res = await fetch(path, options);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.style.display = "block";
  setTimeout(() => (el.style.display = "none"), 2600);
}

async function loadExperiments() {
  const list = await api("/api/experiments");
  const box = $("#expList");
  box.innerHTML = "";
  list.forEach((exp) => {
    const div = document.createElement("div");
    div.className = "exp-item";
    div.innerHTML = `<div>${exp.name}</div><div class="meta">${exp.id} · ${exp.groups.length} 组 · ${exp.metrics.length} 指标</div>`;
    div.onclick = () => selectExperiment(exp.id, div);
    box.appendChild(div);
  });
}

async function selectExperiment(id, el) {
  document.querySelectorAll(".exp-item").forEach((n) => n.classList.remove("active"));
  if (el) el.classList.add("active");
  currentExp = await api(`/api/experiments/${id}`);
  currentValidation = await api(`/api/experiments/${id}/validation`);
  renderOverview();
  await loadConclusions();
}

function renderOverview() {
  $("#overviewCard").style.display = "block";
  const v = currentValidation;
  const badges = [];
  badges.push(v.randomized
    ? `<span class="badge ok">已随机化</span>`
    : `<span class="badge bad">未随机化</span>`);
  badges.push(v.sample_sufficient
    ? `<span class="badge ok">样本充足</span>`
    : `<span class="badge warn">样本不足</span>`);
  (v.definition_changes || []).forEach((d) =>
    badges.push(`<span class="badge warn">口径变化</span>`));
  $("#validationBadges").innerHTML = badges.join("") +
    [v.randomization_issue, ...(v.sample_issues || []), ...(v.definition_changes || [])]
      .filter(Boolean).map((t) => `<div class="warn-list">⚠ ${t}</div>`).join("");

  $("#groupTable").innerHTML = `<table><tr><th>分组</th><th>角色</th><th>样本量</th></tr>` +
    currentExp.groups.map((g) =>
      `<tr><td>${g.name}</td><td>${g.is_control ? "对照组" : "实验组"}</td><td>${g.sample_size}</td></tr>`).join("") +
    `</table>`;

  $("#metricTable").innerHTML = `<table><tr><th>指标</th><th>对照组</th><th>实验组</th><th>p 值</th><th>口径</th></tr>` +
    currentExp.metrics.map((m) =>
      `<tr><td>${m.metric_name}</td><td>${m.control_value}${m.unit}</td><td>${m.treatment_value}${m.unit}</td><td>${m.p_value}</td><td>${m.definition_version}</td></tr>`).join("") +
    `</table>`;
}

async function loadConclusions() {
  const list = await api(`/api/conclusions?experiment_id=${currentExp.id}`);
  $("#conclCard").style.display = "block";
  const box = $("#conclList");
  box.innerHTML = list.length ? "" : `<div class="muted">暂无结论，点击「生成结论文本」。</div>`;
  list.forEach((c) => box.appendChild(renderConclusion(c)));
}

function renderConclusion(c) {
  const div = document.createElement("div");
  div.className = "concl" + (c.manually_edited ? " locked" : "");
  const conf = c.confidence === "low"
    ? `<span class="badge warn">低置信</span>` : `<span class="badge ok">高置信</span>`;
  const lock = c.manually_edited ? `<span class="badge ok">人工锁定</span>` : "";
  div.innerHTML = `
    <div>${conf}${lock}<span class="muted">${c.id} · v${c.version}</span></div>
    <div class="text">${c.text}</div>
    ${(c.warnings || []).map((w) => `<div class="warn-list">⚠ ${w}</div>`).join("")}
    <div class="evidence">证据（锁定）: ${(c.evidence || []).join(" | ")}</div>
    <div class="row" style="margin-top:8px">
      <button class="ghost" data-act="edit">人工修改</button>
      <button class="ghost" data-act="insight">风险与建议</button>
    </div>
    <div class="insight"></div>`;
  div.querySelector('[data-act="edit"]').onclick = () => editConclusion(c, div);
  div.querySelector('[data-act="insight"]').onclick = () => showInsight(c, div);
  return div;
}

function editConclusion(c, div) {
  const ta = document.createElement("textarea");
  ta.value = c.text;
  const save = document.createElement("button");
  save.textContent = "保存并锁定";
  save.onclick = async () => {
    await api(`/api/conclusions/${c.id}`, {
      method: "PUT",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({text: ta.value}),
    });
    toast("已保存，结论已锁定，回填不再重算");
    await loadConclusions();
  };
  const textEl = div.querySelector(".text");
  textEl.replaceWith(ta);
  div.insertBefore(save, div.querySelector(".row"));
}

async function showInsight(c, div) {
  const ins = await api(`/api/mock/insight?experiment_id=${c.experiment_id}&metric_id=${c.metric_id}`);
  div.querySelector(".insight").innerHTML =
    `<ul class="tight">${ins.risks.map((r) => `<li>风险：${r}</li>`).join("")}</ul>` +
    `<ul class="tight">${ins.suggestions.map((s) => `<li>建议：${s}</li>`).join("")}</ul>`;
}

$("#btnGenerate").onclick = async () => {
  await api(`/api/experiments/${currentExp.id}/conclusions/generate`, {method: "POST"});
  toast("结论文本已生成并写入 JSON");
  await loadConclusions();
};

$("#btnBackfill").onclick = async () => {
  const metrics = currentExp.metrics.map((m) => ({
    ...m,
    treatment_value: +(m.treatment_value * 1.01).toFixed(4),
    p_value: Math.max(0.001, +(m.p_value * 0.9).toFixed(4)),
  }));
  const rec = await api(`/api/experiments/${currentExp.id}/backfill`, {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify({metrics}),
  });
  toast(`回填完成：重算 ${rec.recomputed.length} 条，跳过锁定 ${rec.skipped_locked.length} 条`);
  currentExp = await api(`/api/experiments/${currentExp.id}`);
  renderOverview();
  await loadConclusions();
  await loadBackfills();
};

async function loadBackfills() {
  const list = await api("/api/backfill-records");
  const box = $("#backfillList");
  if (!list.length) { box.textContent = "暂无"; return; }
  box.innerHTML = list.slice(-5).reverse().map((r) =>
    `<div class="muted" style="margin-bottom:8px">${r.id}<br>实验 ${r.experiment_id} · 重算 ${r.recomputed.length} · 跳过 ${r.skipped_locked.length}<br>受影响段落: ${(r.affected_paragraphs || []).join(", ") || "无"}</div>`).join("");
}

loadExperiments();
loadBackfills();

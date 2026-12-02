const state = {
  catalog: null,
  briefing: null,
};

const TYPE_LABELS = {
  metric: "指标",
  conclusion: "结论",
  decision: "决策",
};

const SECTION_TYPE_LABELS = {
  goal: "目标",
  result: "结果",
  risk: "风险",
  owner: "负责人",
  decision: "待决策",
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `请求失败 (${res.status})`);
  }
  return body;
}

function toast(message) {
  let el = document.querySelector(".toast");
  if (!el) {
    el = document.createElement("div");
    el.className = "toast";
    document.body.appendChild(el);
  }
  el.textContent = message;
  el.classList.add("show");
  clearTimeout(el._timer);
  el._timer = setTimeout(() => el.classList.remove("show"), 2600);
}

function esc(value) {
  const div = document.createElement("div");
  div.textContent = value == null ? "" : String(value);
  return div.innerHTML;
}

function renderCatalog() {
  const { metrics, conclusions, risks, decisions } = state.catalog;

  document.getElementById("metric-list").innerHTML = metrics
    .map(
      (m) => `
      <label>
        <input type="checkbox" value="${esc(m.id)}" data-kind="metric" />
        <span>
          <strong>${esc(m.name)}</strong>
          <span class="meta">${esc(m.value)}${esc(m.unit)} ｜ 目标 ${esc(m.target)}${esc(m.unit)} ｜ 负责人 ${esc(m.owner)} ｜ v${m.version}</span>
        </span>
      </label>`
    )
    .join("");

  document.getElementById("conclusion-list").innerHTML = conclusions
    .map(
      (c) => `
      <label>
        <input type="checkbox" value="${esc(c.id)}" data-kind="conclusion" />
        <span>
          <strong>${esc(c.title)}</strong>
          <span class="meta">${esc(c.summary)}</span>
        </span>
      </label>`
    )
    .join("");

  const levelText = { high: "高", medium: "中", low: "低" };
  document.getElementById("risk-list").innerHTML = risks
    .map(
      (r) => `
      <div class="item ${esc(r.level)}">
        <strong>${esc(r.title)}（${levelText[r.level] || r.level}）</strong>
        <p>${esc(r.description)}</p>
      </div>`
    )
    .join("");

  document.getElementById("decision-list").innerHTML = decisions
    .map(
      (d) => `
      <div class="item">
        <strong>${esc(d.title)}</strong>
        <p>${esc(d.proposal)}</p>
      </div>`
    )
    .join("");
}

function selectedIDs(kind) {
  return Array.from(
    document.querySelectorAll(`input[data-kind="${kind}"]:checked`)
  ).map((input) => input.value);
}

async function loadCatalog() {
  state.catalog = await api("/api/catalog");
  renderCatalog();
}

async function loadBriefing() {
  try {
    state.briefing = await api("/api/briefing");
    renderBriefing();
  } catch (err) {
    state.briefing = null;
  }
}

function sourceChip(link) {
  const staleMark = link.stale ? "（已过期）" : "";
  return `
    <a class="source-chip ${link.stale ? "stale" : ""}"
       href="${esc(link.url)}" target="_blank" rel="noopener"
       title="来源版本 v${link.version}${staleMark}">
      <span class="kind">${esc(TYPE_LABELS[link.kind] || link.kind)}</span>
      ${esc(link.title)}
      <span>v${link.version}${staleMark}</span>
    </a>
    <button type="button" class="source-refresh"
            data-kind="${esc(link.kind)}" data-id="${esc(link.id)}"
            title="模拟该来源发布新版本，并只刷新依赖它的未锁定段落">
      模拟过期并刷新
    </button>`;
}

function renderBriefing() {
  const b = state.briefing;
  const listEl = document.getElementById("section-list");
  document.getElementById("briefing-title").textContent = b.title;
  document.getElementById("briefing-updated").textContent =
    "更新时间：" + new Date(b.updatedAt).toLocaleString("zh-CN");

  const sorted = [...b.sections].sort((x, y) => x.order - y.order);
  listEl.innerHTML = sorted
    .map(
      (sec) => `
      <article class="section-card ${sec.locked ? "locked" : ""}"
               data-id="${esc(sec.id)}" draggable="true">
        <div class="section-top">
          <span class="drag-handle" title="拖拽调整顺序">⠿</span>
          <span class="type-tag">${esc(SECTION_TYPE_LABELS[sec.type] || sec.type)}</span>
          <input class="section-title-input" value="${esc(sec.title)}"
                 data-field="title" ${sec.locked ? "disabled" : ""} />
          <div class="section-actions">
            <button type="button" class="btn-lock">
              ${sec.locked ? "解锁" : "锁定"}
            </button>
          </div>
        </div>
        <textarea class="section-content" data-field="content"
                  ${sec.locked ? "disabled" : ""}>${esc(sec.content)}</textarea>
        <div class="sources">
          ${sec.sources.map(sourceChip).join("")}
        </div>
      </article>`
    )
    .join("");

  bindSectionEvents(listEl);
}

function bindSectionEvents(listEl) {
  listEl.querySelectorAll(".section-card").forEach((card) => {
    const id = card.dataset.id;

    card.querySelector(".btn-lock").addEventListener("click", async () => {
      const current = state.briefing.sections.find((s) => s.id === id);
      await saveSection(id, { locked: !current.locked });
      toast(current.locked ? "段落已解锁" : "段落已锁定，来源刷新时将保留原文");
    });

    card.querySelectorAll("[data-field]").forEach((input) => {
      input.addEventListener("change", async () => {
        await saveSection(id, { [input.dataset.field]: input.value });
        toast("段落已保存");
      });
    });

    card.querySelectorAll(".source-refresh").forEach((btn) => {
      btn.addEventListener("click", async () => {
        await refreshSource(btn.dataset.kind, btn.dataset.id);
      });
    });

    bindDrag(card);
  });
}

async function saveSection(id, patch) {
  const updated = await api(`/api/briefing/sections/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(patch),
  });
  state.briefing = updated;
  renderBriefing();
}

async function refreshSource(kind, id) {
  const result = await api("/api/briefing/refresh", {
    method: "POST",
    body: JSON.stringify({ kind, id }),
  });
  state.briefing = result.briefing;
  const checked = {
    metric: selectedIDs("metric"),
    conclusion: selectedIDs("conclusion"),
  };
  await loadCatalog();
  checked.metric.forEach((v) => {
    const el = document.querySelector(`input[data-kind="metric"][value="${v}"]`);
    if (el) el.checked = true;
  });
  checked.conclusion.forEach((v) => {
    const el = document.querySelector(`input[data-kind="conclusion"][value="${v}"]`);
    if (el) el.checked = true;
  });
  renderBriefing();
  showRefreshReport(result.report);
}

function showRefreshReport(report) {
  const el = document.getElementById("refresh-report");
  const lines = [
    `来源 ${esc(TYPE_LABELS[report.sourceKind] || report.sourceKind)}/${esc(report.sourceID)} 已发布新版本。`,
    `受影响段落：${report.affectedSections.length ? report.affectedSections.join("、") : "无"}`,
    `已刷新：${report.refreshed.length ? report.refreshed.join("、") : "无"}`,
  ];
  if (report.skippedLocked.length) {
    lines.push(
      `<span class="warn">锁定保留：${report.skippedLocked.join("、")}（未覆盖人工编辑）</span>`
    );
  }
  el.innerHTML = lines.join("<br />");
  el.classList.remove("hidden");
}

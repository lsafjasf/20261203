"use strict";

document.querySelectorAll(".tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    tab.classList.add("active");
    document.getElementById(`tab-${tab.dataset.tab}`).classList.add("active");
    if (tab.dataset.tab === "reviewers") renderReviewers();
    if (tab.dataset.tab === "snapshots") renderSnapshots();
    if (tab.dataset.tab === "audit") renderAudit();
  });
});

async function refresh() {
  await loadAll();
  renderDispatch();
  if (document.getElementById("tab-reviewers").classList.contains("active")) renderReviewers();
  if (document.getElementById("tab-snapshots").classList.contains("active")) renderSnapshots();
  if (document.getElementById("tab-audit").classList.contains("active")) renderAudit();
}

document.getElementById("refreshBtn").addEventListener("click", () =>
  refresh().then(() => flash("已刷新")).catch((err) => flash(err.message)),
);

document.getElementById("contractList").addEventListener("click", async (event) => {
  const btn = event.target.closest("button[data-action]");
  if (!btn) return;
  const { action, contract, clause } = btn.dataset;
  try {
    if (action === "dispatch") {
      await api(`/api/contracts/${encodeURIComponent(contract)}/dispatch`, { method: "POST" });
      flash("分派完成");
    } else if (action === "confirm") {
      await api(`/api/contracts/${encodeURIComponent(contract)}/confirm`, {
        method: "POST",
        body: JSON.stringify({ clauseId: clause }),
      });
      flash("路径已确认，容量变化不再重算");
    } else if (action === "reassign") {
      openReassignDialog(contract, clause);
      return;
    } else if (action === "opinion") {
      const content = window.prompt("输入审阅意见");
      if (!content) return;
      const reviewerId = state.assignments.find(
        (a) => a.contractId === contract && a.clauseId === clause,
      )?.reviewerId || state.reviewers[0]?.id || "";
      await api(`/api/contracts/${encodeURIComponent(contract)}/opinions`, {
        method: "POST",
        body: JSON.stringify({ clauseId: clause, reviewerId, content }),
      });
      flash("意见已保存，重新解析不会覆盖");
    }
    await refresh();
  } catch (err) {
    flash(err.message);
  }
});

function openReassignDialog(contractId, clauseId) {
  const dialog = document.getElementById("reassignDialog");
  const form = document.getElementById("reassignForm");
  form.contractId.value = contractId;
  form.clauseId.value = clauseId;
  form.toUserId.innerHTML = state.reviewers
    .map((r) => `<option value="${esc(r.id)}">${esc(r.name)}（支持 ${esc(r.clauseVersions.join("/"))}）</option>`)
    .join("");
  dialog.showModal();
}

document.getElementById("reassignConfirmBtn").addEventListener("click", async (event) => {
  event.preventDefault();
  const form = document.getElementById("reassignForm");
  if (!form.reportValidity()) return;
  try {
    await api(`/api/contracts/${encodeURIComponent(form.contractId.value)}/reassign`, {
      method: "POST",
      body: JSON.stringify({
        clauseId: form.clauseId.value,
        toUserId: form.toUserId.value,
        operator: form.operator.value,
        note: form.note.value,
      }),
    });
    document.getElementById("reassignDialog").close();
    flash("人工改派已锁定，后续解析/重算不会覆盖");
    await refresh();
  } catch (err) {
    flash(err.message);
  }
});

function renderReviewers() {
  document.getElementById("reviewerRows").innerHTML = state.reviewers.map((r) => `
    <tr>
      <td>${esc(r.id)}</td>
      <td>${esc(r.name)}</td>
      <td>${esc(r.clauseVersions.join(", "))}</td>
      <td>${esc(r.specialties.join(", "))}</td>
      <td><input type="number" min="0" value="${r.capacity}" id="cap-${esc(r.id)}" style="width:80px" /></td>
      <td><button data-cap="${esc(r.id)}">更新容量并重算</button></td>
    </tr>`).join("");
}

document.getElementById("reviewerRows").addEventListener("click", async (event) => {
  const btn = event.target.closest("button[data-cap]");
  if (!btn) return;
  const id = btn.dataset.cap;
  const capacity = Number(document.getElementById(`cap-${id}`).value);
  try {
    await api(`/api/reviewers/${encodeURIComponent(id)}/capacity`, {
      method: "POST",
      body: JSON.stringify({ capacity }),
    });
    flash("容量已更新，仅未确认路径被重算");
    await refresh();
  } catch (err) {
    flash(err.message);
  }
});

async function renderSnapshots() {
  const data = await api("/api/snapshots");
  const snapshots = data.snapshots || [];
  document.getElementById("snapshotList").innerHTML = snapshots.slice().reverse().map((snap) => `
    <div class="card">
      <h3>${esc(snap.reason)} <span class="muted">${new Date(snap.takenAt).toLocaleString("zh-CN")}</span></h3>
      <table>
        <thead><tr><th>审阅人</th><th>自动</th><th>已确认</th><th>人工</th><th>总负载</th><th>容量</th><th>余量</th></tr></thead>
        <tbody>${snap.reviewers.map((l) => `
          <tr><td>${esc(l.name)}</td><td>${l.autoCount}</td><td>${l.confirmedCount}</td><td>${l.manualCount}</td><td>${l.totalAssigned}</td><td>${l.capacity}</td><td>${l.spare}</td></tr>
        `).join("")}</tbody>
      </table>
    </div>`).join("") || `<div class="card muted">暂无快照</div>`;
}

async function renderAudit() {
  const [reassignData, opinionData] = await Promise.all([
    api("/api/reassignments"),
    api("/api/opinions"),
  ]);
  document.getElementById("reassignList").innerHTML = (reassignData.reassignments || []).slice().reverse().map((r) => `
    <div class="card">${esc(r.contractId)} / ${esc(r.clauseId)}：${esc(r.fromUserId || "—")} → ${esc(r.toUserId)}
      <div class="muted">操作人 ${esc(r.operator)} · ${new Date(r.createdAt).toLocaleString("zh-CN")}</div>
      <div class="reason">${esc(r.note)}</div></div>`).join("") || `<div class="card muted">暂无改派记录</div>`;

  document.getElementById("opinionList").innerHTML = (opinionData.opinions || []).slice().reverse().map((o) => `
    <div class="card">${esc(o.contractId)} / ${esc(o.clauseId)}（${esc(o.reviewerId)}，条款修订号 ${o.revision}）
      <div class="reason">${esc(o.content)}</div>
      <div class="muted">${new Date(o.createdAt).toLocaleString("zh-CN")}</div></div>`).join("") || `<div class="card muted">暂无审阅意见</div>`;
}

function addClauseRow(clause = {}) {
  const row = document.createElement("div");
  row.className = "clause-row";
  row.innerHTML = `
    <input placeholder="条款 ID" value="${esc(clause.id || "")}" required />
    <input placeholder="标题/正文（用 | 分隔）" value="${esc(clause.titleText || "")}" required />
    <input placeholder="版本，如 v2" value="${esc(clause.version || "v2")}" required />
    <button type="button" class="danger">删除</button>`;
  row.querySelector("button").addEventListener("click", () => row.remove());
  document.getElementById("clauseInputs").appendChild(row);
}

const demoClauses = [
  { id: "cl-1", titleText: "付款方式|甲方按里程碑分期支付价款并取得发票", version: "v2" },
  { id: "cl-2", titleText: "违约责任|逾期交付按日支付滞纳金并赔偿损失", version: "v2" },
  { id: "cl-3", titleText: "知识产权|乙方授予甲方软件专利与著作权许可", version: "v3" },
  { id: "cl-4", titleText: "保密义务|双方对机密数据承担保密及披露限制", version: "v1" },
];

document.getElementById("addClauseBtn").addEventListener("click", () => addClauseRow());
demoClauses.forEach(addClauseRow);

document.getElementById("parseForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.target;
  const rows = [...document.querySelectorAll(".clause-row")];
  const clauses = rows.map((row) => {
    const inputs = row.querySelectorAll("input");
    const [title, text] = inputs[1].value.split("|");
    return { id: inputs[0].value, title: (title || "").trim(), text: (text || inputs[1].value).trim(), version: inputs[2].value.trim() };
  });
  try {
    await api("/api/contracts/parse", {
      method: "POST",
      body: JSON.stringify({
        contractId: form.contractId.value,
        name: form.name.value,
        clauses,
      }),
    });
    flash("解析并分派完成（人工改派与已审意见已保留）");
    await refresh();
  } catch (err) {
    flash(err.message);
  }
});

document.getElementById("reparseDemoBtn").addEventListener("click", async () => {
  document.querySelector('.tab[data-tab="parse"]').click();
  document.getElementById("parseForm").requestSubmit();
});

refresh().catch((err) => flash(err.message));

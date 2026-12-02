"use strict";

const state = {
  contracts: [],
  assignments: [],
  opinions: [],
  reviewers: [],
  risks: [],
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `请求失败 ${res.status}`);
  }
  return body;
}

function flash(message) {
  const el = document.getElementById("statusMsg");
  el.textContent = message;
  setTimeout(() => { el.textContent = ""; }, 3000);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function statusBadge(status) {
  const labels = {
    auto: "自动", confirmed: "已确认", manual: "人工改派", blocked: "阻塞",
  };
  return `<span class="badge badge-${esc(status)}">${labels[status] || esc(status)}</span>`;
}

function reviewerName(id) {
  const reviewer = state.reviewers.find((r) => r.id === id);
  return reviewer ? reviewer.name : (id || "—");
}

function riskFor(clauseId) {
  return state.risks.find((r) => r.clauseId === clauseId);
}

async function loadAll() {
  const [overview, reviewerData] = await Promise.all([
    api("/api/contracts"),
    api("/api/reviewers"),
  ]);
  state.contracts = overview.contracts || [];
  state.assignments = overview.assignments || [];
  state.opinions = overview.opinions || [];
  state.reviewers = reviewerData.reviewers || [];

  const riskPerContract = await Promise.all(
    state.contracts.map((c) => api(`/api/contracts/${encodeURIComponent(c.id)}/risks`)),
  );
  state.risks = riskPerContract.flatMap((r) => r.risks || []);
}

function renderDispatch() {
  const container = document.getElementById("contractList");
  if (state.contracts.length === 0) {
    container.innerHTML = `<div class="card muted">暂无合同，请在「解析合同」页提交。</div>`;
    return;
  }

  container.innerHTML = state.contracts.map((contract) => {
    const rows = contract.clauses.map((clause) => {
      const assignment = state.assignments.find(
        (a) => a.contractId === contract.id && a.clauseId === clause.id,
      );
      const risk = riskFor(clause.id);
      const opinion = state.opinions.find((o) => o.clauseId === clause.id);
      const riskHtml = risk
        ? `<span class="risk-${risk.level}">${risk.score} 分 / ${risk.level}</span>`
        : `<span class="muted">未计算</span>`;
      return `
        <tr>
          <td>${esc(clause.id)}<div class="muted">v${esc(clause.version)} · ${esc(clause.category)}${clause.revision ? ` · 修订${clause.revision}次` : ""}</div></td>
          <td>${esc(clause.title)}<div class="muted">截止 ${new Date(clause.dueDate).toLocaleString("zh-CN")}</div></td>
          <td>${riskHtml}${risk ? `<div class="reason">${risk.factors.map(esc).join("；")}</div>` : ""}</td>
          <td>${assignment ? `${esc(reviewerName(assignment.reviewerId))} ${statusBadge(assignment.status)}<div class="reason">${esc(assignment.reason)}</div>` : `<span class="muted">未分派</span>`}</td>
          <td>${opinion ? esc(opinion.content) : `<span class="muted">无意见</span>`}</td>
          <td>
            <button class="secondary" data-action="reassign" data-contract="${esc(contract.id)}" data-clause="${esc(clause.id)}">改派</button>
            ${assignment && assignment.status === "auto" ? `<button data-action="confirm" data-contract="${esc(contract.id)}" data-clause="${esc(clause.id)}">确认</button>` : ""}
            <button class="secondary" data-action="opinion" data-contract="${esc(contract.id)}" data-clause="${esc(clause.id)}">意见</button>
          </td>
        </tr>`;
    }).join("");

    return `
      <div class="card">
        <h3>${esc(contract.name)} <span class="muted">(${esc(contract.id)})</span>
          <button class="secondary" style="float:right" data-action="dispatch" data-contract="${esc(contract.id)}">重新分派</button>
        </h3>
        <table>
          <thead><tr><th>条款/版本</th><th>标题/截止</th><th>截止风险依据</th><th>审阅人/状态</th><th>已审意见</th><th>操作</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
  }).join("");
}

"use strict";

const api = {
  async get(path) {
    const res = await fetch(path);
    if (!res.ok) throw new Error((await res.json()).error || res.statusText);
    return res.json();
  },
  async post(path, body) {
    const res = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Actor": "reviewer" },
      body: JSON.stringify(body || {}),
    });
    if (!res.ok) throw new Error((await res.json()).error || res.statusText);
    return res.json();
  },
};

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  Object.entries(attrs).forEach(([k, v]) => {
    if (k === "class") node.className = v;
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v);
  });
  children.flat().forEach((c) => {
    if (c == null) return;
    node.append(c.nodeType ? c : document.createTextNode(c));
  });
  return node;
}

function toast(msg, isError) {
  const t = document.getElementById("toast");
  t.textContent = msg;
  t.className = "toast" + (isError ? " error" : "");
  setTimeout(() => t.classList.add("hidden"), 3200);
}

function pct(f) { return Math.round(f * 100) + "%"; }
function fmtTime(t) { return t ? new Date(t).toLocaleString("zh-CN") : ""; }

function badge(text, cls) {
  return el("span", { class: "badge " + cls }, text);
}

function reportBox(r) {
  const atts = (r.attachments || []).map((a) =>
    el("li", {},
      a.name + " (" + a.kind + ")",
      a.withdrawn ? badge("已撤回", "withdrawn") : null,
    ),
  );
  return el("div", { class: "report-box" },
    el("h4", {}, r.id, r.withdrawn ? badge("来源已撤回", "withdrawn") : null),
    el("div", { class: "kv" },
      el("div", {}, el("b", {}, "症状："), r.symptom),
      el("div", {}, el("b", {}, "版本："), r.version),
      el("div", {}, el("b", {}, "路径："), r.path),
      el("div", {}, el("b", {}, "来源："), r.source),
      el("div", {}, el("b", {}, "复现步骤："), r.repro.steps || "（缺失）"),
      el("div", {}, el("b", {}, "环境："), r.repro.env || "（缺失）"),
      el("div", {}, el("b", {}, "预期/实际："),
        (r.repro.expected || "—") + " / " + (r.repro.actual || "—")),
    ),
    el("div", { class: "attachments" },
      el("b", {}, "附件 (" + atts.length + ")："),
      el("ul", {}, ...atts)),
  );
}

// ---------- Candidates ----------

async function renderCandidates() {
  const panel = document.getElementById("tab-candidates");
  panel.replaceChildren(el("p", { class: "muted" }, "加载中…"));
  const [candidates, reports] = await Promise.all([
    api.get("/api/candidates"),
    api.get("/api/reports"),
  ]);
  const byId = Object.fromEntries(reports.map((r) => [r.id, r]));
  if (!candidates.length) {
    panel.replaceChildren(el("p", { class: "muted" },
      "暂无候选。点击右上角“运行增量扫描”生成候选匹配。"));
    return;
  }
  const cards = candidates.map((c) => {
    const a = byId[c.reportA];
    const b = byId[c.reportB];
    const reasons = el("ul", { class: "reasons" }, ...c.reasons.map((x) => el("li", {}, x)));
    const gaps = el("ul", { class: "gaps" }, ...c.evidenceGaps.map((x) => el("li", {}, x)));
    const status = badge(c.status, c.status);

    const mergeBtn = el("button", {
      onclick: async () => {
        const reason = c.reasons.join("；");
        try {
          await api.post("/api/clusters", {
            reportIds: [c.reportA, c.reportB],
            title: (a ? a.symptom : c.reportA).slice(0, 30),
            reason,
          });
          await api.post("/api/candidates/status", {
            reportA: c.reportA, reportB: c.reportB, status: "accepted",
          });
          toast("已人工合并，增量扫描不会覆盖该结果");
          refreshAll();
        } catch (e) { toast(e.message, true); }
      },
    }, "确认合并");

    const dismissBtn = el("button", {
      class: "secondary",
      onclick: async () => {
        try {
          await api.post("/api/candidates/status", {
            reportA: c.reportA, reportB: c.reportB, status: "dismissed",
          });
          refreshAll();
        } catch (e) { toast(e.message, true); }
      },
    }, "驳回候选");

    return el("div", { class: "card" },
      el("h3", {}, "候选 " + c.reportA + " ↔ " + c.reportB, status),
      el("div", { class: "scorebar" },
        el("span", {}, "综合分 ", el("b", {}, pct(c.score))),
        el("span", {}, "症状 ", el("b", {}, pct(c.symptomScore))),
        el("span", {}, "版本 ", el("b", {}, pct(c.versionScore))),
        el("span", {}, "路径 ", el("b", {}, pct(c.pathScore)))),
      el("div", { class: "grid" }, reportBox(a), reportBox(b)),
      el("div", { class: "kv", style: "margin-top:10px" },
        el("b", {}, "相似原因（本地 mock）："), reasons,
        el("b", {}, "证据缺口（本地 mock）："), gaps),
      el("div", { class: "actions" }, mergeBtn, dismissBtn),
    );
  });
  panel.replaceChildren(...cards);
}

// ---------- Clusters ----------

async function renderClusters() {
  const panel = document.getElementById("tab-clusters");
  panel.replaceChildren(el("p", { class: "muted" }, "加载中…"));
  const [clusters, reports] = await Promise.all([
    api.get("/api/clusters"),
    api.get("/api/reports"),
  ]);
  const byId = Object.fromEntries(reports.map((r) => [r.id, r]));
  if (!clusters.length) {
    panel.replaceChildren(el("p", { class: "muted" }, "还没有人工合并簇。"));
    return;
  }
  const cards = clusters.map((c) => {
    const memberBoxes = c.reportIds.map((id) => {
      const r = byId[id];
      if (!r) return el("div", { class: "report-box" }, "报告 " + id + " 已不存在");
      const splitBtn = el("button", {
        class: "danger",
        onclick: async () => {
          const reason = prompt("请填写拆分理由（将写入拆分快照 JSON）：", "人工审核后认为不属于同一缺陷");
          if (reason == null) return;
          try {
            await api.post("/api/splits", { reportId: id, reason });
            toast("已拆分，完整报告快照已写入 snapshots/");
            refreshAll();
          } catch (e) { toast(e.message, true); }
        },
      }, "拆分为独立反馈");
      return el("div", {}, reportBox(r), el("div", { class: "actions" }, splitBtn));
    });

    const comments = c.comments.map((cm) =>
      el("div", { class: "comment" },
        el("div", { class: "meta" }, cm.author + " · " + fmtTime(cm.createdAt)),
        el("div", {}, cm.body)));

    const commentInput = el("textarea", { rows: "2", placeholder: "写下审核评论…" });
    const addBtn = el("button", {
      onclick: async () => {
        if (!commentInput.value.trim()) return;
        try {
          await api.post("/api/clusters/" + c.id + "/comments", { body: commentInput.value });
          commentInput.value = "";
          refreshAll();
        } catch (e) { toast(e.message, true); }
      },
    }, "发表评论");

    return el("div", { class: "card" },
      el("h3", {}, c.title || c.id, badge("人工合并", "manual")),
      el("div", { class: "kv" },
        el("div", {}, el("b", {}, "合并理由："), c.reason || "（无）"),
        el("div", { class: "muted" },
          "创建 " + fmtTime(c.createdAt) + " · 更新 " + fmtTime(c.updatedAt))),
      el("div", { class: "grid", style: "margin-top:12px" }, ...memberBoxes),
      el("div", { style: "margin-top:14px" },
        el("b", { class: "kv" }, "评论 (" + comments.length + ")："),
        ...comments,
        el("label", {}, "新评论"),
        commentInput,
        el("div", { class: "actions" }, addBtn)),
    );
  });
  panel.replaceChildren(...cards);
}

// ---------- Reports ----------

async function renderReports() {
  const panel = document.getElementById("tab-reports");
  panel.replaceChildren(el("p", { class: "muted" }, "加载中…"));
  const reports = await api.get("/api/reports");

  const symptom = el("input", { placeholder: "症状，如：设置页白屏" });
  const version = el("input", { placeholder: "版本，如 v3.4.2", value: "v3.4.2" });
  const path = el("input", { placeholder: "路径，如 web/profile/settings/page.ts" });
  const source = el("input", { placeholder: "来源，如 portal", value: "portal" });
  const steps = el("textarea", { rows: "2", placeholder: "复现步骤" });
  const ingestBtn = el("button", {
    onclick: async () => {
      try {
        await api.post("/api/reports", {
          source: source.value, symptom: symptom.value, version: version.value,
          path: path.value, repro: { steps: steps.value },
          attachments: [],
        });
        toast("新反馈已入库，可被独立扫描与拆分");
        refreshAll();
      } catch (e) { toast(e.message, true); }
    },
  }, "并入新反馈");

  const sourceWithdraw = el("input", { placeholder: "撤回某个来源的全部证据，如 support-email" });
  const withdrawSrcBtn = el("button", {
    class: "danger",
    onclick: async () => {
      if (!sourceWithdraw.value.trim()) return;
      try {
        const r = await api.post("/api/withdrawals/source", { source: sourceWithdraw.value });
        toast("来源 " + r.source + " 的 " + r.reportsAffected + " 份报告证据已撤回，其他证据不受影响");
        refreshAll();
      } catch (e) { toast(e.message, true); }
    },
  }, "按来源撤回");

  const rows = reports.map((r) => {
    const attBtns = r.attachments.map((a) =>
      el("button", {
        class: a.withdrawn ? "secondary" : "danger",
        disabled: a.withdrawn ? "" : null,
        onclick: () => api.post("/api/withdrawals/attachment", {
          reportId: r.id, attachmentId: a.id,
        }).then(refreshAll).catch((e) => toast(e.message, true)),
      }, a.withdrawn ? a.name + "（已撤回）" : "撤回 " + a.name));
    return el("tr", {},
      el("td", {}, r.id, r.withdrawn ? badge("来源撤回", "withdrawn") : null),
      el("td", {}, r.source),
      el("td", {}, r.version),
      el("td", {}, r.path),
      el("td", {}, r.symptom),
      el("td", {}, ...attBtns));
  });

  panel.replaceChildren(
    el("div", { class: "card" },
      el("h3", {}, "并入新反馈（不影响现有合并簇）"),
      el("label", {}, "来源"), source,
      el("label", {}, "症状"), symptom,
      el("label", {}, "版本"), version,
      el("label", {}, "路径"), path,
      el("label", {}, "复现步骤"), steps,
      el("div", { class: "actions" }, ingestBtn)),
    el("div", { class: "card" },
      el("h3", {}, "证据撤回（仅影响对应来源/附件）"),
      sourceWithdraw,
      el("div", { class: "actions" }, withdrawSrcBtn)),
    el("div", { class: "card" },
      el("h3", {}, "全部报告（" + reports.length + "）"),
      el("table", {},
        el("thead", {}, el("tr", {},
          ...["ID", "来源", "版本", "路径", "症状", "附件操作"].map((h) => el("th", {}, h)))),
        el("tbody", {}, ...rows))),
  );
}

// ---------- Snapshots & audit ----------

async function renderSnapshots() {
  const panel = document.getElementById("tab-snapshots");
  const snaps = await api.get("/api/snapshots");
  if (!snaps.length) {
    panel.replaceChildren(el("p", { class: "muted" }, "暂无拆分快照。拆分反馈时会把完整报告写入 data/snapshots/*.json。"));
    return;
  }
  const cards = snaps.map((s) =>
    el("div", { class: "card" },
      el("h3", {}, s.id),
      el("div", { class: "kv" },
        el("div", {}, el("b", {}, "原合并簇："), s.clusterId),
        el("div", {}, el("b", {}, "拆分理由："), s.reason),
        el("div", { class: "muted" }, fmtTime(s.takenAt))),
      el("div", { style: "margin-top:10px" }, reportBox(s.report))));
  panel.replaceChildren(...cards);
}

async function renderAudit() {
  const panel = document.getElementById("tab-audit");
  const entries = await api.get("/api/audit");
  const rows = entries.slice().reverse().map((e) =>
    el("tr", {},
      el("td", {}, fmtTime(e.createdAt)),
      el("td", {}, e.action),
      el("td", {}, e.actor),
      el("td", {}, JSON.stringify(e.detail || {}))));
  panel.replaceChildren(el("div", { class: "card" },
    el("h3", {}, "审计日志（" + entries.length + "）"),
    el("table", {},
      el("thead", {}, el("tr", {}, ...["时间", "动作", "操作者", "详情"].map((h) => el("th", {}, h)))),
      el("tbody", {}, ...rows))));
}

// ---------- Bootstrap ----------

const renderers = {
  candidates: renderCandidates,
  clusters: renderClusters,
  reports: renderReports,
  snapshots: renderSnapshots,
  audit: renderAudit,
};

function refreshAll() {
  Object.values(renderers).forEach((fn) => fn().catch((e) => toast(e.message, true)));
}

document.querySelectorAll(".tab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    btn.classList.add("active");
    document.getElementById("tab-" + btn.dataset.tab).classList.add("active");
    renderers[btn.dataset.tab]().catch((e) => toast(e.message, true));
  });
});

document.getElementById("btn-scan").addEventListener("click", async () => {
  const status = document.getElementById("scan-status");
  status.textContent = "扫描中…";
  try {
    const r = await api.post("/api/scan", {});
    status.textContent = "扫描完成，生成 " + r.count + " 个候选（人工合并簇未被修改）";
    refreshAll();
  } catch (e) {
    status.textContent = "";
    toast(e.message, true);
  }
});

refreshAll();

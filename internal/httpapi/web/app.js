const reasonText = {
  no_goal_match: "任务目标不匹配",
  permission_denied: "权限不足（权限已撤销或未授予）",
  version_too_new: "资源版本超出上下文版本",
  version_too_old: "资源版本过旧",
  resource_invalid: "资源已失效，服务端已过滤",
  project_paused: "项目已暂停",
  project_archived: "项目已归档",
  user_dismissed: "用户已忽略",
};

const typeText = { article: "文章", template: "模板", contact: "联系人" };

const state = { projectId: null, projects: [] };

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload.error || `请求失败 ${response.status}`);
  }
  return payload;
}

function toast(message) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2600);
}

async function loadState() {
  const full = await api("/api/state");
  state.projects = full.projects;
  if (!state.projectId || !full.projects.some((p) => p.id === state.projectId)) {
    state.projectId = full.projects[0]?.id || null;
  }
  renderProjects();
  renderProjectMeta();
  await renderRecommendations();
  await renderChanges();
}

function renderProjects() {
  const select = document.getElementById("projectSelect");
  select.innerHTML = "";
  for (const project of state.projects) {
    const option = document.createElement("option");
    option.value = project.id;
    option.textContent = `${project.name}（${project.status}）`;
    option.selected = project.id === state.projectId;
    select.appendChild(option);
  }
}

function currentProject() {
  return state.projects.find((p) => p.id === state.projectId);
}

function renderProjectMeta() {
  const project = currentProject();
  if (!project) return;
  const roles = Object.entries(project.roles)
    .map(([role, perms]) => `${role}: ${perms.join(", ") || "无权限"}`)
    .join("；");
  const cells = [
    ["项目状态", project.status],
    ["上下文版本", project.contextVersion],
    ["任务目标", project.goals.join("、")],
    ["角色权限", roles],
  ];
  document.getElementById("projectMeta").innerHTML = cells
    .map(([label, value]) => `<div class="cell"><span class="label">${label}</span>${value}</div>`)
    .join("");
}

async function renderRecommendations() {
  const recommendations = await api(
    `/api/recommendations?projectId=${encodeURIComponent(state.projectId)}`,
  );
  const container = document.getElementById("recommendationList");
  if (recommendations.length === 0) {
    container.innerHTML = '<p class="hint">当前项目没有候选资料。</p>';
    return;
  }
  container.innerHTML = recommendations.map(renderCard).join("");

  container.querySelectorAll("[data-action]").forEach((button) => {
    button.addEventListener("click", () => handleCardAction(button));
  });
}

function renderCard(rec) {
  const badges = [];
  badges.push(`<span class="badge">v${rec.resource.version}</span>`);
  if (rec.pinned) badges.push('<span class="badge pin">已固定</span>');
  if (!rec.active) {
    const reason = reasonText[rec.removedReason] || rec.removedReason;
    badges.push(`<span class="badge off">已撤下：${reason}</span>`);
  }
  if (rec.dismissed) {
    badges.push(`<span class="badge off">忽略理由：${rec.dismissReason}</span>`);
  }
  const evidence = rec.evidence || {};
  return `
    <article class="rec-card ${rec.active ? "" : "inactive"} ${rec.pinned ? "pinned" : ""}">
      <div class="rec-head">
        <span class="rec-title">${rec.resource.title}
          <span class="rec-type">${typeText[rec.resource.type] || rec.resource.type} · 评分 ${rec.resource.score}</span>
        </span>
      </div>
      <p class="hint">${rec.resource.summary}</p>
      <div class="badges">${badges.join("")}</div>
      <div class="evidence">
        依据快照（冻结于 ${new Date(evidence.frozenAt).toLocaleString()}）
        <ul>
          <li>资源版本 ${evidence.resourceVersion} / 状态 ${evidence.resourceStatus}，上下文版本 ${evidence.contextVersion}</li>
          <li>命中目标：${(evidence.matchedGoals || []).join("、") || "无"}</li>
          <li>满足权限：${(evidence.matchedPermissions || []).join("、") || "无"}</li>
          ${(evidence.reasons || []).map((r) => `<li>${r}</li>`).join("")}
        </ul>
      </div>
      <div class="rec-actions">
        <button data-action="pin" data-id="${rec.id}" data-pinned="${!rec.pinned}" class="secondary">
          ${rec.pinned ? "取消固定" : "固定"}
        </button>
        <button data-action="dismiss" data-id="${rec.id}" class="danger" ${rec.pinned ? "disabled" : ""}>
          忽略并记录理由
        </button>
      </div>
    </article>`;
}

async function handleCardAction(button) {
  const id = button.dataset.id;
  try {
    if (button.dataset.action === "pin") {
      await api(`/api/recommendations/${id}/pin`, {
        method: "POST",
        body: JSON.stringify({ pinned: button.dataset.pinned === "true" }),
      });
      toast("固定状态已更新并写入 JSON");
    } else {
      const reason = window.prompt("请输入忽略理由");
      if (!reason) return;
      await api(`/api/recommendations/${id}/dismiss`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      toast("忽略理由已记录，条目已撤下");
    }
    await loadState();
  } catch (err) {
    toast(err.message);
  }
}

async function renderChanges() {
  const changes = await api("/api/changes");
  const recent = changes.slice(-8).reverse();
  document.getElementById("changeList").innerHTML = recent
    .map(
      (change) => `
      <div class="change-item">
        <span class="trigger">${change.trigger}</span> · ${change.description}
        <div class="hint">新增 ${change.added?.length || 0} ／
          重算 ${change.recomputed?.length || 0} ／
          撤下 ${change.withdrawn?.length || 0} ／
          保留 ${change.kept?.length || 0}</div>
      </div>`,
    )
    .join("");
}

function bindEvents() {
  document.getElementById("switchBtn").addEventListener("click", async () => {
    const to = document.getElementById("projectSelect").value;
    if (to === state.projectId) return;
    try {
      await api("/api/projects/switch", {
        method: "POST",
        body: JSON.stringify({ fromProjectId: state.projectId, toProjectId: to }),
      });
      state.projectId = to;
      toast("项目切换完成，相关推荐已立即撤下并重算");
      await loadState();
    } catch (err) {
      toast(err.message);
    }
  });

  document.querySelectorAll("#projectPanel .actions button[data-status]").forEach((button) => {
    button.addEventListener("click", async () => {
      try {
        await api(`/api/projects/${state.projectId}/status`, {
          method: "POST",
          body: JSON.stringify({ status: button.dataset.status }),
        });
        toast("项目状态变化已触发即时重算");
        await loadState();
      } catch (err) {
        toast(err.message);
      }
    });
  });

  document.getElementById("revokeBtn").addEventListener("click", async () => {
    const role = document.getElementById("revokeRole").value.trim();
    const permission = document.getElementById("revokePerm").value.trim();
    if (!role || !permission) {
      toast("请填写角色与权限");
      return;
    }
    try {
      await api(`/api/projects/${state.projectId}/revoke`, {
        method: "POST",
        body: JSON.stringify({ role, permission }),
      });
      toast("权限已撤销，相关推荐立即撤下");
      document.getElementById("revokeRole").value = "";
      document.getElementById("revokePerm").value = "";
      await loadState();
    } catch (err) {
      toast(err.message);
    }
  });

  document.getElementById("resourceForm").addEventListener("submit", async (event) => {
    event.preventDefault();
    const split = (value) =>
      value.split(",").map((item) => item.trim()).filter(Boolean);
    try {
      await api("/api/resources", {
        method: "POST",
        body: JSON.stringify({
          type: document.getElementById("resType").value,
          title: document.getElementById("resTitle").value.trim(),
          version: document.getElementById("resVersion").value.trim(),
          minVersion: document.getElementById("resMinVersion").value.trim(),
          goals: split(document.getElementById("resGoals").value),
          permissions: split(document.getElementById("resPerms").value),
          score: Number(document.getElementById("resScore").value || 0),
        }),
      });
      toast("资料已加入，仅受影响条目参与重算");
      event.target.reset();
      await loadState();
    } catch (err) {
      toast(err.message);
    }
  });
}

bindEvents();
loadState().catch((err) => toast(err.message));

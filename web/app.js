import { get, post } from "./api.js";
import { renderGraph } from "./graph-view.js";
import { renderComparison, renderConflicts, escapeHtml } from "./compare-view.js";

const state = {
  sessions: [],
  sessionId: null,
  branches: [],
  activeBranchId: null,
  graph: { nodes: [], edges: [] },
  messages: [],
  pendingMergeId: null,
};

const $ = (id) => document.getElementById(id);

function toast(message) {
  const node = $("toast");
  node.textContent = message;
  node.classList.remove("hidden");
  setTimeout(() => node.classList.add("hidden"), 3200);
}

async function loadSessions(selectId = null) {
  state.sessions = await get("/api/sessions");
  const select = $("sessionSelect");
  select.innerHTML = state.sessions
    .map((session) => `<option value="${session.id}">${escapeHtml(session.title)}</option>`)
    .join("");
  if (selectId) select.value = selectId;
  state.sessionId = select.value || state.sessions[0]?.id;
}

async function refreshSession() {
  const session = await get(`/api/sessions/${state.sessionId}`);
  state.activeBranchId = session.activeBranchId;
  state.branches = await get(`/api/sessions/${state.sessionId}/branches`);
  state.graph = await get(`/api/sessions/${state.sessionId}/graph`);
  state.messages = await get(
    `/api/sessions/${state.sessionId}/branches/${state.activeBranchId}/messages`,
  );

  renderGraph($("branchGraph"), state.graph, state.activeBranchId, switchBranch);
  renderMessages();
  renderBranchSelectors();
  updateBranchHeader();
  await refreshConflicts();
}

function updateBranchHeader() {
  const branch = state.branches.find((item) => item.id === state.activeBranchId);
  if (!branch) return;
  $("branchTitle").textContent = `分支消息 · ${branch.name}`;
  const config = branch.modelConfig;
  $("configBadge").textContent =
    `${config.model} · v${config.version} · temp ${config.temperature}`;
}

function renderMessages() {
  const list = $("messageList");
  if (!state.messages.length) {
    list.innerHTML = '<p class="muted">暂无消息，发送第一条开始演示。</p>';
    return;
  }
  list.innerHTML = state.messages.map((message) => {
    const chips = [];
    if (message.retrievalId) chips.push("mock 检索");
    if (message.toolCallIds?.length) chips.push(`${message.toolCallIds.length} 个工具副作用`);
    if (message.candidateIds?.length) chips.push(`${message.candidateIds.length} 个回答候选`);
    return `
      <div class="message ${message.role}">
        <div class="role">${message.role} · ${new Date(message.createdAt).toLocaleString()}
          · 分支 ${escapeHtml(shortId(message.branchId))}</div>
        <pre>${escapeHtml(message.content)}</pre>
        <div class="chips">${chips.map((chip) => `<span class="chip">${chip}</span>`).join("")}</div>
      </div>`;
  }).join("");
  list.scrollTop = list.scrollHeight;
}

function shortId(id) {
  return id.length > 14 ? id.slice(-6) : id;
}

function renderBranchSelectors() {
  const options = state.branches
    .map((branch) => `<option value="${branch.id}">${escapeHtml(branch.name)}</option>`)
    .join("");
  $("compareSource").innerHTML = options;
  $("compareTarget").innerHTML = options;
  if (state.branches.length > 1) {
    $("compareTarget").selectedIndex = Math.min(1, state.branches.length - 1);
  }
}

async function switchBranch(branch) {
  if (branch.id === state.activeBranchId) return;
  const result = await post(
    `/api/sessions/${state.sessionId}/switch/${branch.id}`,
  );
  state.activeBranchId = branch.id;
  const banner = $("replayBanner");
  banner.classList.remove("hidden");
  $("replayCount").textContent = `已恢复 ${result.replayedEffects.length} 个副作用（replayed=true）`;
  await refreshSession();
  banner.classList.remove("hidden");
  toast(`已切换到 ${branch.name}，工具副作用未重复执行`);
}

async function sendMessage(event) {
  event.preventDefault();
  const content = $("messageInput").value.trim();
  if (!content) return;
  const effectTarget = $("effectTarget").value.trim();
  await post(`/api/sessions/${state.sessionId}/messages`, { content, effectTarget });
  $("messageInput").value = "";
  await refreshSession();
  toast("已生成 mock 检索结果、回答候选与工具副作用");
}

async function forkFromLatest() {
  const lastMessage = state.messages[state.messages.length - 1];
  const name = window.prompt("新分支名称", `fork-${Date.now() % 100000}`);
  if (!name) return;
  const branch = await post(`/api/sessions/${state.sessionId}/branches`, {
    name,
    messageId: lastMessage?.id || "",
  });
  await refreshSession();
  await switchBranch(branch);
}

async function startMerge() {
  const source = $("compareSource").value;
  const target = $("compareTarget").value;
  if (source === target) {
    toast("请选择两个不同的分支");
    return;
  }
  const preview = await post(`/api/sessions/${state.sessionId}/merges`, {
    sourceBranchId: source,
    targetBranchId: target,
  });
  state.pendingMergeId = preview.merge.id;
  await refreshConflicts();
  const conflictCount = preview.analysis?.conflicts?.length || 0;
  toast(conflictCount
    ? `检测到 ${conflictCount} 个共享副作用冲突`
    : "无冲突，可直接完成合并");
}

async function refreshConflicts() {
  const merges = await get(`/api/sessions/${state.sessionId}/merges`);
  const pending = merges.find((merge) => merge.status !== "resolved");
  state.pendingMergeId = pending?.id || null;
  const conflicts = pending
    ? await get(`/api/merges/${pending.id}/conflicts`)
    : [];
  renderConflicts($("conflictList"), conflicts, resolveConflict, completeMerge);
}

async function resolveConflict(conflictId, resolution, customValue) {
  await post(`/api/conflicts/${conflictId}/resolve`, { resolution, customValue });
  await refreshConflicts();
  toast("冲突解决已作为新副作用写入目标分支");
}

async function completeMerge() {
  if (!state.pendingMergeId) return;
  await post(`/api/merges/${state.pendingMergeId}/complete`);
  await refreshSession();
  toast("合并完成，分支图已加入合并边");
}

async function runCompare() {
  const source = $("compareSource").value;
  const target = $("compareTarget").value;
  const comparison = await get(`/api/compare?source=${source}&target=${target}`);
  renderComparison($("compareResult"), comparison);
}

async function exportBranch() {
  const url = `/api/sessions/${state.sessionId}/export/${state.activeBranchId}`;
  const response = await fetch(url);
  const blob = await response.blob();
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = `branch-${shortId(state.activeBranchId)}.json`;
  link.click();
  URL.revokeObjectURL(link.href);
}

async function createSession() {
  const title = window.prompt("新会话标题", "新的分支会话");
  if (!title) return;
  const result = await post("/api/sessions", { title });
  await loadSessions(result.session.id);
  await refreshSession();
  toast("会话已创建");
}

function bindEvents() {
  $("sessionSelect").addEventListener("change", async (event) => {
    state.sessionId = event.target.value;
    await refreshSession();
  });
  $("newSessionBtn").addEventListener("click", createSession);
  $("messageForm").addEventListener("submit", sendMessage);
  $("forkBtn").addEventListener("click", forkFromLatest);
  $("mergeBtn").addEventListener("click", startMerge);
  $("compareBtn").addEventListener("click", runCompare);
  $("exportBtn").addEventListener("click", exportBranch);
}

async function boot() {
  bindEvents();
  await loadSessions();
  if (state.sessionId) await refreshSession();
}

boot().catch((error) => toast(error.message));

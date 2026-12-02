"use strict";

const $ = (id) => document.getElementById(id);
const state = { handoff: null, lease: null, plan: null };

function show(outId, value) {
  $(outId).textContent = typeof value === "string" ? value : JSON.stringify(value, null, 2);
}

function csv(id) {
  return $(id).value.split(",").map((s) => s.trim()).filter(Boolean);
}

async function api(method, path, body) {
  const res = await fetch(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 204) return null;
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function wire(id, fn) {
  $(id).addEventListener("click", async () => {
    try {
      await fn();
    } catch (err) {
      alert(err.message);
    }
  });
}

wire("btn-plan", async () => {
  state.plan = await api("POST", "/mock/planner", {
    goal: $("goal").value,
    constraints: csv("constraints"),
  });
  show("plan-out", state.plan);
});

wire("btn-create", async () => {
  state.handoff = await api("POST", "/api/handoffs", {
    goal: $("goal").value,
    constraints: csv("constraints"),
    evidence: csv("evidence"),
    pending: csv("pending"),
    planHash: state.plan ? state.plan.planHash : "",
    owner: $("owner").value,
  });
  $("hid").value = state.handoff.id;
  show("create-out", state.handoff);
  refreshList();
});

wire("btn-lease", async () => {
  state.lease = await api("POST", `/api/handoffs/${$("hid").value}/lease`, {
    holder: $("holder").value,
    ttlSeconds: 60,
  });
  show("lease-out", state.lease);
});

wire("btn-release", async () => {
  await api("DELETE", `/api/handoffs/${$("hid").value}/lease`, { token: state.lease.token });
  state.lease = null;
  show("lease-out", "租约已释放");
});

wire("btn-checkpoint", async () => {
  const cp = await api("POST", `/api/handoffs/${$("hid").value}/checkpoint`, {
    token: state.lease.token,
    planHash: state.plan ? state.plan.planHash : "",
    owner: $("holder").value,
    note: $("note").value,
  });
  show("lease-out", cp);
});

wire("btn-perms", async () => {
  const snap = await api("POST", `/api/handoffs/${$("hid").value}/permissions`, {
    token: state.lease.token,
    agent: $("holder").value,
    allow: ["read:handoff", "write:checkpoint"],
    deny: ["delete:handoff"],
  });
  show("lease-out", snap);
});

wire("btn-mock-review", async () => {
  const review = await api("POST", "/mock/reviewer", { note: $("note").value });
  show("review-out", review);
});

wire("btn-review", async () => {
  const log = await api("POST", `/api/handoffs/${$("hid").value}/reviews`, {
    author: $("reviewer").value,
    body: $("review-body").value,
  });
  show("review-out", log);
});

wire("btn-execute", async () => {
  if (!state.handoff) {
    state.handoff = await api("GET", `/api/handoffs/${$("hid").value}`);
  }
  const result = await api("POST", "/api/execute", state.handoff);
  show("exec-out", result);
});

wire("btn-execute-bad", async () => {
  const forged = Object.assign({}, state.handoff || {}, { schemaVersion: "handoff/v99" });
  delete forged.goal;
  const result = await api("POST", "/api/execute", forged);
  show("exec-out", result);
});

async function refreshList() {
  const items = await api("GET", "/api/handoffs");
  const rows = items.map((h) =>
    `<tr><td>${h.id}</td><td>${h.goal}</td><td>${h.owner}</td><td>${h.status}</td></tr>`
  ).join("");
  $("list").innerHTML =
    "<table><thead><tr><th>ID</th><th>目标</th><th>负责人</th><th>状态</th></tr></thead>" +
    `<tbody>${rows}</tbody></table>`;
}

wire("btn-refresh", refreshList);
refreshList();

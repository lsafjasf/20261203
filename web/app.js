// 行程方案台前端：原生 JavaScript，无框架、无外部依赖。
"use strict";

const state = { plan: null, orders: [], expired: [], offers: [], now: null, planId: null };

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(data.error || `请求失败：${resp.status}`);
  }
  return data;
}

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.className = `toast${isError ? " error" : ""}`;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 4000);
}

function fmtTime(t) {
  if (!t) return "—";
  const d = new Date(t);
  const pad = (n) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function fmtRange(slot) {
  return `${fmtTime(slot.start)} → ${fmtTime(slot.end)}`;
}

function fmtMoney(v, currency) {
  return `${currency} ${Math.round(v)}`;
}

const kindLabel = { transport: "交通", lodging: "住宿", activity: "日程" };
const statusLabel = { draft: "草稿", confirmed: "已确认", expired: "已过期" };

async function loadState() {
  const data = await api("/api/state");
  state.now = data.now;
  state.orders = data.orders || [];
  state.expired = data.expired || [];
  state.plan = (data.plans || [])[0] || null;
  state.planId = state.plan ? state.plan.id : null;
  const offerData = await api("/api/offers");
  state.offers = offerData.offers || [];
  render();
}

function render() {
  renderClock();
  renderPlan();
  renderOrders();
  renderExpired();
  renderMockControls();
}

function renderClock() {
  $("mock-now").textContent = state.now ? fmtTime(state.now) : "—";
}

function itemTitle(id) {
  if (!state.plan) return id;
  const item = state.plan.items.find((it) => it.id === id);
  return item ? item.title : id;
}

function renderPlan() {
  const plan = state.plan;
  if (!plan) {
    $("plan-name").textContent = "暂无方案";
    return;
  }
  $("plan-name").textContent = plan.name;
  $("plan-meta").innerHTML =
    `目的地：${plan.destination} ｜ 预算：${fmtMoney(plan.budget, plan.currency)} ｜ 更新：${fmtTime(plan.updatedAt)}`;

  const total = plan.items.reduce((sum, it) => sum + it.price, 0);
  const bar = $("budget-bar");
  bar.className = `budget-bar${total > plan.budget ? " over" : ""}`;
  bar.innerHTML = `<span>当前价格合计</span><span>${fmtMoney(total, plan.currency)} / 预算 ${fmtMoney(plan.budget, plan.currency)}</span>`;

  const body = $("items-body");
  body.innerHTML = "";
  for (const item of plan.items) {
    body.appendChild(renderItemRow(item));
  }
}

function renderItemRow(item) {
  const tr = document.createElement("tr");

  const kindTd = document.createElement("td");
  kindTd.innerHTML = `<span class="badge kind-${item.kind}">${kindLabel[item.kind]}</span>`;
  tr.appendChild(kindTd);

  const titleTd = document.createElement("td");
  titleTd.innerHTML = `<div>${item.title}</div><div class="muted">${item.cancellationRule.description}</div>`;
  if (item.expiredReasons && item.expiredReasons.length) {
    const ul = document.createElement("ul");
    ul.className = "reasons";
    for (const reason of item.expiredReasons) {
      const li = document.createElement("li");
      li.textContent = reason;
      ul.appendChild(li);
    }
    titleTd.appendChild(ul);
  }
  tr.appendChild(titleTd);

  const slotTd = document.createElement("td");
  slotTd.textContent = fmtRange(item.slot);
  tr.appendChild(slotTd);

  const priceTd = document.createElement("td");
  priceTd.innerHTML =
    `<div>${fmtMoney(item.price, item.currency)}</div><div class="muted">报价有效至 ${fmtTime(item.validUntil)}</div>`;
  tr.appendChild(priceTd);

  const statusTd = document.createElement("td");
  statusTd.innerHTML = `<span class="badge ${item.status}">${statusLabel[item.status] || item.status}</span>`;
  if (item.orderId) {
    statusTd.innerHTML += `<div class="muted">订单 ${item.orderId}</div>`;
  }
  tr.appendChild(statusTd);

  const depTd = document.createElement("td");
  depTd.textContent = item.dependsOn && item.dependsOn.length
    ? item.dependsOn.map(itemTitle).join("、")
    : "—";
  tr.appendChild(depTd);

  const actionTd = document.createElement("td");
  actionTd.appendChild(renderItemActions(item));
  tr.appendChild(actionTd);

  return tr;
}

function renderItemActions(item) {
  const wrap = document.createElement("div");
  wrap.className = "actions";

  if (item.status !== "confirmed") {
    const confirmBtn = document.createElement("button");
    confirmBtn.textContent = "确认订单";
    confirmBtn.className = "primary";
    confirmBtn.disabled = item.status === "expired";
    confirmBtn.addEventListener("click", () => confirmItem(item.id));
    wrap.appendChild(confirmBtn);
  } else {
    const cancelBtn = document.createElement("button");
    cancelBtn.textContent = "取消订单";
    cancelBtn.className = "danger";
    cancelBtn.addEventListener("click", () => cancelOrder(item.orderId));
    wrap.appendChild(cancelBtn);
  }

  const rescheduleBtn = document.createElement("button");
  rescheduleBtn.textContent = "改期";
  rescheduleBtn.disabled = item.status === "confirmed";
  rescheduleBtn.addEventListener("click", () => openReschedule(item));
  wrap.appendChild(rescheduleBtn);

  return wrap;
}

function renderOrders() {
  const box = $("orders");
  box.innerHTML = "";
  if (!state.orders.length) {
    box.innerHTML = `<p class="muted">暂无订单</p>`;
    return;
  }
  for (const order of state.orders) {
    const card = document.createElement("div");
    card.className = `card${order.cancelled ? " cancelled" : ""}${order.expired ? " expired-card" : ""}`;
    const tags = [];
    if (order.cancelled) tags.push(`<span class="tag">已取消${order.cancelFee ? ` · 手续费 ${fmtMoney(order.cancelFee, order.currency)}` : ""}</span>`);
    if (order.expired) tags.push(`<span class="tag kept">过期但订单保留</span>`);
    if (!order.cancelled && !order.expired) tags.push(`<span class="tag kept">已确认保留</span>`);
    card.innerHTML =
      `<div><b>${order.title}</b> <span class="muted">${order.id}</span></div>
       <div class="muted">${fmtRange(order.slot)}</div>
       <div class="row"><span>${fmtMoney(order.price, order.currency)}</span><span>${tags.join(" ")}</span></div>
       <div class="muted">取消规则：${order.cancellationRule.description}</div>`;
    box.appendChild(card);
  }
}

function renderExpired() {
  const box = $("expired");
  box.innerHTML = "";
  if (!state.expired.length) {
    box.innerHTML = `<p class="muted">暂无过期项</p>`;
    return;
  }
  for (const entry of state.expired) {
    const card = document.createElement("div");
    card.className = "card expired-card";
    card.innerHTML =
      `<div><b>${entry.title}</b> <span class="tag">${kindLabel[entry.kind]}</span>${entry.orderKept ? ' <span class="tag kept">订单保留</span>' : ""}</div>
       <ul class="reasons">${entry.reasons.map((r) => `<li>${r}</li>`).join("")}</ul>
       <div class="muted">记录于 ${fmtTime(entry.recordedAt)}</div>`;
    box.appendChild(card);
  }
}

function renderMockControls() {
  const box = $("mock-controls");
  box.innerHTML = "";
  for (const offer of state.offers) {
    const card = document.createElement("div");
    card.className = "card";
    const head = document.createElement("div");
    head.innerHTML = `<b>${offer.title}</b><div class="muted">当前价 ${fmtMoney(offer.price, offer.currency)} ｜ 报价有效期 ${offer.validityHours}h</div>`;
    card.appendChild(head);

    const row1 = document.createElement("div");
    row1.className = "row";
    const up = document.createElement("button");
    up.textContent = "涨价 +50";
    up.addEventListener("click", () => changePrice(offer.id, 50));
    const down = document.createElement("button");
    down.textContent = "降价 -30";
    down.addEventListener("click", () => changePrice(offer.id, -30));
    row1.append(up, down);
    card.appendChild(row1);

    for (const slot of offer.slots) {
      const row = document.createElement("div");
      row.className = "row";
      const label = document.createElement("span");
      label.className = "muted";
      label.textContent = `${fmtRange(slot)} ${slot.available ? "可订" : "售罄"}`;
      const toggle = document.createElement("button");
      toggle.textContent = slot.available ? "标记售罄" : "恢复可订";
      toggle.addEventListener("click", () => toggleAvailability(offer.id, slot.id, !slot.available));
      const shift = document.createElement("button");
      shift.textContent = "时段 +2h";
      shift.addEventListener("click", () => shiftSlot(offer.id, slot.id, 2));
      row.append(label, toggle, shift);
      card.appendChild(row);
    }
    box.appendChild(card);
  }
}

function renderValidation(report) {
  const box = $("validation");
  box.classList.remove("hidden", "ok");
  const errors = report.violations.filter((v) => v.severity === "error");
  const warnings = report.violations.filter((v) => v.severity === "warning");
  let html = `<div><b>校验结果</b>：最新合计 ${fmtMoney(report.totalPrice, report.currency)} / 预算 ${fmtMoney(report.budget, report.currency)}</div>`;
  if (!errors.length && !warnings.length && !report.conflicts.length) {
    box.classList.add("ok");
    html += `<div class="violation-ok">全部通过：预算、可用性、取消规则均无问题。</div>`;
  }
  for (const v of errors) html += `<div class="violation-error">● ${v.message}</div>`;
  for (const v of warnings) html += `<div class="violation-warning">● ${v.message}</div>`;
  box.innerHTML = html;

  const conflictBox = $("conflicts");
  if (report.conflicts && report.conflicts.length) {
    conflictBox.classList.remove("hidden");
    conflictBox.innerHTML = `<b>依赖/时段冲突（${report.conflicts.length}）</b>` +
      report.conflicts.map((c) => `<div class="violation-error">● ${itemTitle(c.itemId)}：${c.reason}${c.against ? `（${itemTitle(c.against)}）` : ""}</div>`).join("");
  } else {
    conflictBox.classList.add("hidden");
  }
}

async function confirmItem(itemId) {
  try {
    await api(`/api/plans/${state.planId}/items/${itemId}/confirm`, { method: "POST" });
    toast("订单已确认并写入 orders.json");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

async function cancelOrder(orderId) {
  try {
    const data = await api(`/api/orders/${orderId}/cancel`, { method: "POST" });
    toast(data.order.cancelFee ? `订单已取消，手续费 ${fmtMoney(data.order.cancelFee, data.order.currency)}，记录保留` : "订单已取消，记录保留");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

async function changePrice(offerId, delta) {
  try {
    await api("/api/mock/price", { method: "POST", body: { offerId, delta } });
    toast("价格已变化，相关方案项将在刷新后标记过期");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

async function toggleAvailability(offerId, slotId, available) {
  try {
    await api("/api/mock/availability", { method: "POST", body: { offerId, slotId, available } });
    toast(available ? "时段已恢复可订" : "时段已标记售罄/不可用");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

async function shiftSlot(offerId, slotId, hours) {
  try {
    await api("/api/mock/shift-slot", { method: "POST", body: { offerId, slotId, hours } });
    toast("时段已平移，依赖链冲突将在改期时重算");
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

function openReschedule(item) {
  const offer = state.offers.find((o) => o.id === item.offerId);
  if (!offer) {
    toast("找不到报价", true);
    return;
  }
  $("reschedule-title").textContent = `改期：${item.title}`;
  $("reschedule-desc").textContent = `当前时段：${fmtRange(item.slot)}`;
  const select = $("reschedule-slots");
  select.innerHTML = "";
  for (const slot of offer.slots) {
    const option = document.createElement("option");
    option.value = slot.id;
    option.textContent = `${fmtRange(slot)} ${slot.available ? "（可订）" : "（不可用）"}`;
    option.disabled = !slot.available;
    select.appendChild(option);
  }
  $("reschedule-dialog").showModal();
  $("reschedule-ok").onclick = async (event) => {
    event.preventDefault();
    await submitReschedule(item.id, select.value);
    $("reschedule-dialog").close();
  };
}

async function submitReschedule(itemId, targetSlotId) {
  try {
    const result = await api(`/api/plans/${state.planId}/items/${itemId}/reschedule`, {
      method: "POST",
      body: { targetSlotId },
    });
    const kept = result.keptOrders && result.keptOrders.length
      ? `；保留已确认订单：${result.keptOrders.join("、")}`
      : "；无受影响的已确认订单";
    const conflictText = result.conflicts.length ? `，仍有 ${result.conflicts.length} 个冲突` : "，冲突已消解";
    toast(`改期完成，联动重排 ${result.recomputedItems.length} 项${conflictText}${kept}`);
    await loadState();
  } catch (err) {
    toast(err.message, true);
  }
}

function bindEvents() {
  $("btn-refresh").addEventListener("click", async () => {
    await api(`/api/plans/${state.planId}/refresh`, { method: "POST" });
    toast("已对照 mock 最新价格/时段/可用性刷新过期标记");
    await loadState();
  });
  $("btn-advance").addEventListener("click", async () => {
    const data = await api("/api/mock/advance", { method: "POST", body: { hours: 6 } });
    toast(`mock 时钟推进到 ${fmtTime(data.now)}`);
    await loadState();
  });
  $("btn-validate").addEventListener("click", async () => {
    try {
      const data = await api(`/api/plans/${state.planId}/validate`, { method: "POST" });
      renderValidation(data.report);
      await loadState();
      renderValidation(data.report);
    } catch (err) {
      toast(err.message, true);
    }
  });
}

loadState().then(bindEvents).catch((err) => toast(err.message, true));

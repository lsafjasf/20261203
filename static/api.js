const JSONSourceMock = "local-mock:course-orchestrator-v1";

const api = {
  async request(path, options = {}) {
    const response = await fetch(path, {
      method: options.method || "GET",
      headers: { "Content-Type": "application/json" },
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
    });
    let data = null;
    try {
      data = await response.json();
    } catch (_) {
      data = {};
    }
    if (!response.ok) {
      const error = new Error(data.error || response.statusText);
      error.payload = data;
      error.status = response.status;
      throw error;
    }
    return data;
  },
  get(path) {
    return this.request(path);
  },
  post(path, body) {
    return this.request(path, { method: "POST", body });
  },
  put(path, body) {
    return this.request(path, { method: "PUT", body });
  },
};

let courseState = null;
let toastTimer = null;

function escapeHTML(value) {
  return String(value ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function toast(message, isError = false) {
  const element = document.querySelector("#toast");
  element.textContent = message;
  element.className = isError ? "toast error" : "toast";
  element.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    element.hidden = true;
  }, 3200);
}

function formatTime(value) {
  if (!value) return "";
  return String(value).replace("T", " ").slice(0, 19);
}

function objectiveById(id) {
  return (courseState?.objectives || []).find((item) => item.id === id);
}

function moduleById(id) {
  return (courseState?.modules || []).find((item) => item.id === id);
}

function chapterById(id) {
  return (courseState?.chapters || []).find((item) => item.id === id);
}

function sortedChapters() {
  return [...(courseState?.chapters || [])].sort((a, b) => {
    if (a.order !== b.order) return a.order - b.order;
    return a.code.localeCompare(b.code);
  });
}

function selectedObjectiveIds() {
  return [...document.querySelectorAll('input[name="target-objective"]:checked')].map((input) => input.value);
}

function validationIssuesHTML(report) {
  if (!report) return "";
  if (report.ok) {
    return `<div class="validation-head">
      <strong class="badge badge-ok">校验通过</strong>
      <span class="hint">目标覆盖、学分、课时、必讲模块与先修关系均满足，可发布。</span>
    </div>`;
  }
  const items = report.issues
    .map((issue) => {
      const cycle = issue.cycle?.length
        ? `<div class="cycle-path">${issue.cycle.map((id) => escapeHTML(chapterById(id)?.title || id)).join(" → ")}</div>`
        : "";
      return `<li>${escapeHTML(issue.message)}${cycle}</li>`;
    })
    .join("");
  return `<div class="validation-head">
    <strong class="badge badge-error">发布已阻断</strong>
    <span class="hint">请先处理以下 ${report.issues.length} 个问题；循环依赖不会创建发布版本。</span>
  </div>
  <ul class="issue-list">${items}</ul>`;
}

function renderAll() {
  renderHeader();
  renderSummary();
  renderValidation();
  renderObjectiveChecks();
  renderObjectiveSelect();
  renderRecomputeReport();
  renderModules();
  renderHourSnapshots();
  renderLegacyPaths();
  renderVersions();
  renderJSONLinks();
  renderAudit();
  renderChapters();
  renderExerciseBoard();
}

function renderHeader() {
  const badge = document.querySelector("#course-status");
  const status = courseState.course?.status || "draft";
  badge.textContent = status === "published" ? "已发布" : "草稿";
  badge.className = `badge ${status === "published" ? "badge-published" : "badge-draft"}`;
}

function metricCard(label, value, sub) {
  return `<div class="metric">
    <div class="label">${escapeHTML(label)}</div>
    <div class="value">${escapeHTML(value)}</div>
    <div class="sub">${escapeHTML(sub)}</div>
  </div>`;
}

function renderSummary() {
  const totals = courseState.validation?.totals || {};
  const coveredGoals = totals.coveredGoalCount || 0;
  const targetGoals = totals.targetGoalCount || 0;
  const creditTotal = totals.creditTotal || 0;
  const hoursTotal = totals.hoursTotal || 0;
  const requiredModules = courseState.modules.filter((module) => module.required);
  const arrangedRequired = new Set();
  for (const chapter of courseState.chapters) {
    for (const moduleId of chapter.moduleIds) {
      if (moduleById(moduleId)?.required) arrangedRequired.add(moduleId);
    }
  }
  const issueCount = courseState.validation?.issues.length || 0;
  document.querySelector("#summary-cards").innerHTML = [
    metricCard("课程目标", `${coveredGoals}/${targetGoals}`, "已覆盖 / 目标集合"),
    metricCard("学分", `${creditTotal} / ${courseState.course?.targetCredits ?? 0}`, "章节合计 / 课程目标"),
    metricCard("课时", `${hoursTotal} / ${courseState.course?.targetHours ?? 0}`, "章节合计 / 课程目标"),
    metricCard("必讲模块", `${arrangedRequired.size}/${requiredModules.length}`, "已安排 / 目录总数"),
    metricCard("校验结果", issueCount === 0 ? "通过" : `${issueCount} 个问题`, issueCount === 0 ? "可发布" : "发布被阻断"),
  ].join("");
}

function renderValidation() {
  const panel = document.querySelector("#validation-panel");
  const report = courseState.validation;
  panel.className = `panel validation-panel ${report?.ok ? "valid" : "invalid"}`;
  panel.innerHTML = validationIssuesHTML(report);
}

function renderObjectiveChecks() {
  const targetSet = new Set(courseState.course?.targetObjectiveIds || []);
  const box = document.querySelector("#objective-checks");
  if (!courseState.objectives.length) {
    box.innerHTML = '<div class="empty">暂无课程目标。</div>';
    return;
  }
  box.innerHTML = courseState.objectives
    .map((objective) => `
      <label class="check-item">
        <input type="checkbox" name="target-objective" value="${escapeHTML(objective.id)}" ${targetSet.has(objective.id) ? "checked" : ""}>
        <span>
          <strong>${escapeHTML(objective.code)} · ${escapeHTML(objective.title)}</strong>
          <span>${escapeHTML(objective.description)}</span>
        </span>
      </label>`)
    .join("");
}

function renderObjectiveSelect() {
  const select = document.querySelector("#objective-select");
  const current = select.value;
  select.innerHTML = courseState.objectives
    .map((objective) => `<option value="${escapeHTML(objective.id)}">${escapeHTML(objective.code)} ${escapeHTML(objective.title)}</option>`)
    .join("");
  if (current && objectiveById(current)) select.value = current;
}

function renderRecomputeReport() {
  const box = document.querySelector("#recompute-report");
  const report = courseState.recomputeReport;
  if (!report) {
    box.className = "report-box";
    box.innerHTML = "";
    return;
  }
  const titleList = (ids) => (ids || []).map((id) => chapterById(id)?.title || id).join("、") || "无";
  box.className = "report-box visible";
  box.innerHTML = `
    <strong>最近增量重算：${escapeHTML(report.reason)}</strong>
    <div class="report-grid">
      <div class="report-chip"><b>变化目标</b>${escapeHTML((report.changedObjectiveIds || []).join("、") || "无")}</div>
      <div class="report-chip"><b>受影响章节（${(report.affectedChapterIds || []).length}）</b>${escapeHTML(titleList(report.affectedChapterIds))}</div>
      <div class="report-chip"><b>已重算（${(report.recomputedChapterIds || []).length}）</b>${escapeHTML(titleList(report.recomputedChapterIds))}</div>
      <div class="report-chip"><b>保护跳过（${(report.skippedProtectedChapterIds || []).length}）</b>${escapeHTML(titleList(report.skippedProtectedChapterIds))}</div>
      <div class="report-chip"><b>未受影响章节</b>${report.unaffectedCount} 章保持原方案</div>
      <div class="report-chip"><b>生成来源</b>${escapeHTML(JSONSourceMock)}</div>
    </div>`;
}

function renderModules() {
  const box = document.querySelector("#modules");
  box.innerHTML = courseState.modules
    .map((module) => `
      <div class="module-item">
        <div class="name">
          <span class="tag ${module.required ? "module" : "badge-muted"}">${module.required ? "必讲" : "可选"}</span>
          ${escapeHTML(module.code)} ${escapeHTML(module.name)}
        </div>
        <div class="desc">${escapeHTML(module.description)} · 默认 ${module.defaultHours} 课时</div>
      </div>`)
    .join("");
}

function renderHourSnapshots() {
  const box = document.querySelector("#hour-snapshots");
  const snapshots = [...courseState.hourSnapshots].reverse().slice(0, 8);
  if (!snapshots.length) {
    box.innerHTML = '<div class="empty">暂无课时快照。</div>';
    return;
  }
  box.innerHTML = `<div class="meta-line">共 ${courseState.hourSnapshots.length} 条，显示最近 8 条</div>` +
    snapshots
      .map((snapshot) => `
        <div class="snapshot-item">
          <div><strong>v${snapshot.versionNumber}</strong> · ${escapeHTML(snapshot.chapterCode)} ${escapeHTML(snapshot.chapterTitle)}</div>
          <div class="meta-line">${snapshot.hours} 课时 / ${snapshot.credits} 学分；课程合计 ${snapshot.courseTotalHours} 课时 / ${snapshot.courseTotalCredits} 学分</div>
          <div class="meta-line">${escapeHTML(snapshot.reason)} · ${formatTime(snapshot.createdAt)}</div>
        </div>`)
      .join("");
}

function renderLegacyPaths() {
  const box = document.querySelector("#legacy-paths");
  if (!courseState.legacyPaths.length) {
    box.innerHTML = '<div class="empty">暂无旧路径。</div>';
    return;
  }
  box.innerHTML = courseState.legacyPaths
    .map((path) => `
      <div class="path-item">
        <div class="path-old">${escapeHTML(path.oldPath)}</div>
        <div>↓ ${escapeHTML(path.reason)} → <span class="path-new">${escapeHTML(path.newPath)}</span></div>
        <div class="meta-line">${escapeHTML(path.chapterCode)} · ${formatTime(path.createdAt)}</div>
      </div>`)
    .join("");
}

function renderVersions() {
  const box = document.querySelector("#versions");
  const versions = [...(courseState.versions || [])].reverse();
  if (!versions.length) {
    box.innerHTML = '<div class="empty">暂无版本。</div>';
    return;
  }
  box.innerHTML = versions
    .map((version) => {
      const snapshotChapters = version.snapshot?.chapters || [];
      const dependencyCount = snapshotChapters.reduce((sum, chapter) => sum + (chapter.prerequisiteIds || []).length, 0);
      return `
        <div class="version-item">
          <div class="version-head">
            <div>
              <strong>v${version.number} ${escapeHTML(version.label)}</strong>
              <div class="meta-line">${escapeHTML(version.reason)} · ${formatTime(version.createdAt)}</div>
              <div class="meta-line">${snapshotChapters.length} 章 · ${dependencyCount} 条先修依赖</div>
            </div>
            <button class="danger-btn" data-act="rollback" data-id="${escapeHTML(version.id)}">回滚</button>
          </div>
        </div>`;
    })
    .join("");
}

function renderJSONLinks() {
  const links = [
    ["course", "course.json"],
    ["objectives", "objectives.json"],
    ["required-modules", "required_modules.json"],
    ["chapters", "chapters.json"],
    ["hour-snapshots", "hour_snapshots.json"],
    ["legacy-paths", "legacy_paths.json"],
    ["versions", "versions.json"],
    ["audit-log", "audit_log.json"],
  ];
  document.querySelector("#json-links").innerHTML = links
    .map(([name, label]) => `<button type="button" data-json="${name}">${label}</button>`)
    .join("");
}

function renderAudit() {
  const box = document.querySelector("#audit");
  const events = [...courseState.auditEvents].reverse().slice(0, 10);
  if (!events.length) {
    box.innerHTML = '<div class="empty">暂无审计记录。</div>';
    return;
  }
  box.innerHTML = events
    .map((event) => `<div class="audit-item"><strong>${escapeHTML(event.action)}</strong><div class="meta-line">${escapeHTML(event.detail)}</div><div class="meta-line">${formatTime(event.createdAt)}</div></div>`)
    .join("");
}

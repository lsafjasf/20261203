function fillCourseForm() {
  const form = document.querySelector("#course-form");
  if (!form || !courseState.course) return;
  form.elements.name.value = courseState.course.name || "";
  form.elements.targetCredits.value = courseState.course.targetCredits || 0;
  form.elements.targetHours.value = courseState.course.targetHours || 0;
}

function fillObjectiveForm() {
  const select = document.querySelector("#objective-select");
  const form = document.querySelector("#objective-form");
  const objective = objectiveById(select.value) || courseState.objectives[0];
  if (!objective) return;
  select.value = objective.id;
  form.elements.code.value = objective.code || "";
  form.elements.title.value = objective.title || "";
  form.elements.priority.value = objective.priority || 2;
  form.elements.description.value = objective.description || "";
}

async function refresh() {
  courseState = await api.get("/api/state");
  renderAll();
  fillCourseForm();
}

function reportSummary(report) {
  if (!report) return "操作完成";
  return `受影响 ${report.affectedChapterIds.length} 章，重算 ${report.recomputedChapterIds.length} 章，保护跳过 ${report.skippedProtectedChapterIds.length} 章`;
}

async function publishCourse() {
  try {
    const data = await api.post("/api/publish");
    courseState = data.state;
    renderAll();
    toast("校验通过，课程已发布并生成版本与课时快照");
  } catch (error) {
    if (error.payload?.validation) {
      courseState.validation = error.payload.validation;
      renderValidation();
      renderSummary();
    }
    toast("发布阻断：" + error.message, true);
  }
}

document.querySelector("#btn-refresh").addEventListener("click", () => {
  refresh().then(() => toast("已刷新")).catch((error) => toast(error.message, true));
});

document.querySelector("#btn-publish").addEventListener("click", publishCourse);

document.querySelector("#btn-mock-order").addEventListener("click", async () => {
  try {
    const data = await api.post("/api/mock/order");
    courseState = data.state;
    renderAll();
    toast(`本地 Mock 已生成 ${data.order.length} 个章节的推荐顺序`);
  } catch (error) {
    toast("Mock 顺序生成失败：" + error.message, true);
  }
});

document.querySelector("#btn-apply-objectives").addEventListener("click", async () => {
  const ids = selectedObjectiveIds();
  if (!ids.length) {
    toast("请至少勾选一个课程目标", true);
    return;
  }
  try {
    const data = await api.post("/api/objectives/change", { objectiveIds: ids });
    courseState = data.state;
    renderAll();
    fillObjectiveForm();
    toast("目标变化已应用：" + reportSummary(data.report));
  } catch (error) {
    toast("目标变化失败：" + error.message, true);
  }
});

document.querySelector("#btn-recompute-selected").addEventListener("click", async () => {
  const ids = selectedObjectiveIds();
  if (!ids.length) {
    toast("请先勾选需要重算的目标", true);
    return;
  }
  try {
    const data = await api.post("/api/objectives/recompute", {
      objectiveIds: ids,
      reason: "page-selected-objectives",
    });
    courseState = data.state;
    renderAll();
    toast("增量重算完成：" + reportSummary(data.report));
  } catch (error) {
    toast("重算失败：" + error.message, true);
  }
});

document.querySelector("#objective-select").addEventListener("change", fillObjectiveForm);

document.querySelector("#objective-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const payload = {
    id: form.elements.id.value,
    code: form.elements.code.value,
    title: form.elements.title.value,
    priority: Number(form.elements.priority.value || 2),
    description: form.elements.description.value,
  };
  try {
    const data = await api.post("/api/objectives", payload);
    courseState = data.state;
    renderAll();
    fillObjectiveForm();
    toast("目标已保存，受影响章节已增量重算");
  } catch (error) {
    toast("保存目标失败：" + error.message, true);
  }
});

document.querySelector("#course-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  try {
    courseState = await api.put("/api/course", {
      name: form.elements.name.value,
      targetCredits: Number(form.elements.targetCredits.value),
      targetHours: Number(form.elements.targetHours.value),
    });
    await refresh();
    toast("课程总量已保存；请重新校验学分与课时");
  } catch (error) {
    toast("保存课程总量失败：" + error.message, true);
  }
});

document.querySelector("#chapter-create-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  try {
    const data = await api.post("/api/chapters", {
      code: form.elements.code.value,
      title: form.elements.title.value,
      credits: Number(form.elements.credits.value),
      hours: Number(form.elements.hours.value),
    });
    courseState = data.state;
    renderAll();
    form.reset();
    form.elements.credits.value = 2;
    form.elements.hours.value = 8;
    toast("章节已新增并由本地 Mock 生成练习建议");
  } catch (error) {
    toast("新增章节失败：" + error.message, true);
  }
});

document.querySelector("#btn-create-version").addEventListener("click", async () => {
  try {
    const data = await api.post("/api/versions", { label: "页面手动版本", reason: "page-manual" });
    courseState = data.state;
    renderAll();
    toast(`已保存版本 v${data.version.number}`);
  } catch (error) {
    toast("创建版本失败：" + error.message, true);
  }
});

document.querySelector("#json-links").addEventListener("click", async (event) => {
  const button = event.target.closest("button[data-json]");
  if (!button) return;
  const viewer = document.querySelector("#json-view");
  try {
    const data = await api.get(`/api/files/${button.dataset.json}`);
    viewer.textContent = JSON.stringify(data, null, 2);
    viewer.hidden = false;
    viewer.scrollIntoView({ behavior: "smooth", block: "nearest" });
  } catch (error) {
    toast("读取 JSON 失败：" + error.message, true);
  }
});

document.addEventListener("submit", async (event) => {
  const form = event.target.closest("form[data-edit-form]");
  if (!form) return;
  event.preventDefault();
  const id = form.dataset.editForm;
  const data = new FormData(form);
  try {
    const response = await api.put(`/api/chapters/${id}`, {
      code: data.get("code"),
      title: data.get("title"),
      summary: data.get("summary"),
      credits: Number(data.get("credits")),
      hours: Number(data.get("hours")),
      objectiveIds: data.getAll("objectiveIds"),
      moduleIds: data.getAll("moduleIds"),
      prerequisiteIds: data.getAll("prerequisiteIds"),
    });
    courseState = response.state;
    renderAll();
    toast("章节已保存，课时快照和依赖关系已更新");
  } catch (error) {
    toast("保存章节失败：" + error.message, true);
  }
});

document.addEventListener("click", async (event) => {
  const button = event.target.closest("button[data-act]");
  if (!button) return;
  const act = button.dataset.act;
  const id = button.dataset.id;
  try {
    if (act === "edit-chapter") {
      const card = button.closest(".chapter-card");
      card.querySelector(".chapter-edit").classList.add("open");
      card.querySelector(".chapter-edit").scrollIntoView({ behavior: "smooth", block: "nearest" });
      return;
    }
    if (act === "cancel-edit") {
      button.closest(".chapter-edit").classList.remove("open");
      return;
    }
    if (act === "rollback") {
      const version = courseState.versions.find((item) => item.id === id);
      const confirmed = window.confirm(`确认回滚到 v${version?.number || ""}？将恢复该版本中的原先修依赖；当前完成与锁定状态会保留。`);
      if (!confirmed) return;
      const data = await api.post(`/api/versions/${id}/rollback`);
      courseState = data.state;
      renderAll();
      toast(`已执行${data.version.label}，原先修依赖已恢复`);
      return;
    }
    if (act === "toggle-lock") {
      const chapter = chapterById(id);
      courseState = await api.post(`/api/chapters/${id}/lock`, { locked: !chapter.locked });
      renderAll();
      toast(chapter.locked ? "已解除人工锁定" : "已人工锁定，自动重算将跳过该章节");
      return;
    }
    if (act === "toggle-complete") {
      const chapter = chapterById(id);
      courseState = await api.post(`/api/chapters/${id}/complete`, { completed: !chapter.completed });
      renderAll();
      toast(chapter.completed ? "章节已重新打开" : "章节已标记完成，新方案不会覆盖");
      return;
    }
    if (act === "move-up" || act === "move-down") {
      courseState = await api.post(`/api/chapters/${id}/move`, { direction: act === "move-up" ? "up" : "down" });
      renderAll();
      toast("章节顺序已调整；发布前会校验先修顺序");
    }
  } catch (error) {
    toast("操作失败：" + error.message, true);
  }
});

refresh()
  .then(() => fillObjectiveForm())
  .catch((error) => toast("页面初始化失败：" + error.message, true));

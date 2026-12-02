function selectOptions(items, selectedIDs, label) {
  const selected = new Set(selectedIDs || []);
  return items
    .map((item) => `<option value="${escapeHTML(item.id)}" ${selected.has(item.id) ? "selected" : ""}>${escapeHTML(label(item))}</option>`)
    .join("");
}

function relationTags(ids, resolver, className, placeholder) {
  if (!ids?.length) return `<span class="tag badge-muted">${placeholder}</span>`;
  return ids
    .map((id) => {
      const item = resolver(id);
      return `<span class="tag ${className}">${escapeHTML(item ? item.title || item.name : id)}</span>`;
    })
    .join("");
}

function chapterEditForm(chapter) {
  const otherChapters = courseState.chapters.filter((item) => item.id !== chapter.id);
  return `
    <form class="chapter-edit" data-edit-form="${escapeHTML(chapter.id)}">
      <label>编码<input name="code" value="${escapeHTML(chapter.code)}" required></label>
      <label>名称<input name="title" value="${escapeHTML(chapter.title)}" required></label>
      <label>学分<input name="credits" type="number" step="0.5" min="0.5" value="${chapter.credits}"></label>
      <label>课时<input name="hours" type="number" min="1" value="${chapter.hours}"></label>
      <label class="full">摘要<input name="summary" value="${escapeHTML(chapter.summary || "")}"></label>
      <label class="full">课程目标（可多选）
        <select name="objectiveIds" multiple size="3">${selectOptions(courseState.objectives, chapter.objectiveIds, (item) => `${item.code} ${item.title}`)}</select>
      </label>
      <label class="full">必讲模块（可多选）
        <select name="moduleIds" multiple size="3">${selectOptions(courseState.modules, chapter.moduleIds, (item) => `${item.code} ${item.name}`)}</select>
      </label>
      <label class="full">先修章节（可多选）
        <select name="prerequisiteIds" multiple size="3">${selectOptions(otherChapters, chapter.prerequisiteIds, (item) => `${item.code} ${item.title}`)}</select>
      </label>
      <div class="edit-actions">
        <button type="submit" class="primary">保存章节</button>
        <button type="button" class="ghost" data-act="cancel-edit">取消</button>
      </div>
    </form>`;
}

function renderChapters() {
  const box = document.querySelector("#chapters");
  const chapters = sortedChapters();
  document.querySelector("#chapter-count").textContent = `共 ${chapters.length} 章，按当前顺序展示`;
  if (!chapters.length) {
    box.innerHTML = '<div class="empty">还没有章节，请先新增或启动种子数据。</div>';
    return;
  }

  box.innerHTML = chapters
    .map((chapter) => {
      const protectedChapter = chapter.completed || chapter.locked;
      const badges = [
        chapter.completed ? '<span class="badge badge-ok">已完成</span>' : "",
        chapter.locked ? '<span class="badge badge-lock">人工锁定</span>' : "",
        chapter.impactStatus === "recomputed" ? '<span class="badge badge-recomputed">已增量重算</span>' : "",
        chapter.impactStatus === "protected-skipped" ? '<span class="badge badge-affected">保护跳过</span>' : "",
      ].join("");
      const exercises = (chapter.exerciseSuggestions || [])
        .map((exercise) => `
          <div>
            <span class="kind">${escapeHTML(exercise.kind)}</span>
            <strong>${escapeHTML(exercise.title)}</strong>
            <span class="meta-line">${exercise.estimatedMinutes} 分钟</span>
            <div class="meta-line">${escapeHTML(exercise.mockReason)}</div>
          </div>`)
        .join("");
      const disabled = protectedChapter ? "disabled" : "";
      return `
        <article class="chapter-card ${protectedChapter ? "protected" : ""}" data-chapter="${escapeHTML(chapter.id)}">
          <div class="chapter-head">
            <div class="order-num">${chapter.order}</div>
            <div class="chapter-title">
              <h3><span class="code">${escapeHTML(chapter.code)}</span>${escapeHTML(chapter.title)} ${badges}</h3>
              <div class="tag-row">
                ${relationTags(chapter.objectiveIds, objectiveById, "goal", "未关联目标")}
              </div>
              <div class="tag-row">
                ${relationTags(chapter.moduleIds, moduleById, "module", "未关联模块")}
              </div>
              <div class="tag-row">
                ${relationTags(chapter.prerequisiteIds, chapterById, "prereq", "无先修")}
              </div>
            </div>
            <div class="chapter-actions">
              <button class="ghost" data-act="edit-chapter" data-id="${escapeHTML(chapter.id)}" ${disabled}>编辑</button>
              <button class="ghost" data-act="toggle-lock" data-id="${escapeHTML(chapter.id)}">${chapter.locked ? "解锁" : "锁定"}</button>
              <button class="ghost" data-act="toggle-complete" data-id="${escapeHTML(chapter.id)}">${chapter.completed ? "重新打开" : "完成"}</button>
              <button class="ghost" data-act="move-up" data-id="${escapeHTML(chapter.id)}" ${disabled}>↑</button>
              <button class="ghost" data-act="move-down" data-id="${escapeHTML(chapter.id)}" ${disabled}>↓</button>
            </div>
          </div>
          <div class="chapter-meta">
            <span>学分 ${chapter.credits}</span>
            <span>课时 ${chapter.hours}</span>
            <span>Mock 推荐序 #${chapter.mockOrder || "-"}</span>
            <span>更新 ${formatTime(chapter.updatedAt)}</span>
          </div>
          <div class="chapter-summary">${escapeHTML(chapter.summary || "暂无章节摘要")}</div>
          <div class="exercise-mini">${exercises || '<div class="empty">暂无练习建议</div>'}</div>
          ${chapterEditForm(chapter)}
        </article>`;
    })
    .join("");
}

function renderExerciseBoard() {
  const box = document.querySelector("#exercise-board");
  const cards = sortedChapters().flatMap((chapter) =>
    (chapter.exerciseSuggestions || []).map((exercise) => `
      <article class="exercise-card">
        <h4>${escapeHTML(exercise.title)}</h4>
        <p><span class="tag">${escapeHTML(exercise.kind)}</span> ${exercise.estimatedMinutes} 分钟 · ${escapeHTML(chapter.code)}</p>
        <p>${escapeHTML(exercise.mockReason)}</p>
        <p class="meta-line">${escapeHTML(exercise.source)}</p>
      </article>`)
  );
  box.innerHTML = cards.length ? cards.join("") : '<div class="empty">暂无本地 Mock 练习建议。</div>';
}

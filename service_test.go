package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func newSeedService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	store := NewStore(dir)
	svc := NewService(store)
	if err := svc.SeedDemo(); err != nil {
		t.Fatalf("SeedDemo: %v", err)
	}
	return svc, dir
}

func stateChapter(t *testing.T, state State, id string) Chapter {
	t.Helper()
	chapter, ok := findChapter(state.Chapters, id)
	if !ok {
		t.Fatalf("chapter %s not found", id)
	}
	return *chapter
}

func TestSeedDemoSatisfiesConstraintsAndWritesJSON(t *testing.T) {
	svc, dir := newSeedService(t)
	state := svc.GetState()
	if !state.Validation.OK {
		t.Fatalf("seed validation should pass: %+v", state.Validation.Issues)
	}
	if len(state.Chapters) != 6 || len(state.Modules) != 6 {
		t.Fatalf("unexpected seed counts: chapters=%d modules=%d", len(state.Chapters), len(state.Modules))
	}
	if len(state.HourSnapshots) != 6 {
		t.Fatalf("hour snapshots = %d, want 6", len(state.HourSnapshots))
	}
	if len(state.LegacyPaths) != 3 {
		t.Fatalf("legacy paths = %d, want 3", len(state.LegacyPaths))
	}
	if len(state.Versions) != 1 {
		t.Fatalf("versions = %d, want 1", len(state.Versions))
	}
	firstChapter := stateChapter(t, state, "ch-01")
	if firstChapter.PrerequisiteIDs == nil {
		t.Error("ch-01 prerequisite slice should be non-nil so JSON emits []")
	}
	if state.Versions[0].Snapshot.Chapters[0].PrerequisiteIDs == nil {
		t.Error("version snapshot prerequisite slice should be non-nil")
	}

	files := []string{
		"course.json", "objectives.json", "required_modules.json", "chapters.json",
		"hour_snapshots.json", "legacy_paths.json", "versions.json", "audit_log.json",
	}
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("JSON file %s missing: %v", name, err)
		}
	}
	legacyData, err := os.ReadFile(filepath.Join(dir, "legacy_paths.json"))
	if err != nil || !containsString(string(legacyData), "/legacy/ai101/unit-01") {
		t.Fatalf("legacy path JSON does not contain old path: %v", err)
	}
	moduleData, err := os.ReadFile(filepath.Join(dir, "required_modules.json"))
	if err != nil || !containsString(string(moduleData), `"required": true`) {
		t.Fatalf("required modules JSON missing required flag: %v", err)
	}

	reloaded := NewStore(dir)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if len(reloaded.Chapters) != 6 || len(reloaded.Versions) != 1 {
		t.Fatalf("reloaded state incomplete: chapters=%d versions=%d", len(reloaded.Chapters), len(reloaded.Versions))
	}
}

func TestObjectiveChangeRecomputesOnlyAffectedClosure(t *testing.T) {
	svc, _ := newSeedService(t)
	before := svc.GetState()
	beforeChapter3 := stateChapter(t, before, "ch-03")
	beforeExercises3 := cloneValue(beforeChapter3.ExerciseSuggestions)
	beforeReason4 := stateChapter(t, before, "ch-04").ExerciseSuggestions[0].MockReason

	objective, report, err := svc.UpsertObjective(ObjectiveInput{
		ID:          "obj-goal-4",
		Code:        "OBJ-04",
		Title:       "完成练习项目并达到发布标准（目标修订）",
		Description: "通过练习、实验和综合项目验证学习结果，支持课程发布。",
		Priority:    3,
	})
	if err != nil {
		t.Fatalf("UpsertObjective: %v", err)
	}
	if objective.Title == "" || report == nil {
		t.Fatal("missing objective or report")
	}

	wantAffected := []string{"ch-04", "ch-05", "ch-06"}
	if !reflect.DeepEqual(report.AffectedChapterIDs, wantAffected) {
		t.Fatalf("affected = %v, want %v", report.AffectedChapterIDs, wantAffected)
	}
	if !reflect.DeepEqual(report.RecomputedIDs, wantAffected) {
		t.Fatalf("recomputed = %v, want %v", report.RecomputedIDs, wantAffected)
	}
	if len(report.SkippedProtectedIDs) != 0 || report.UnaffectedCount != 3 {
		t.Fatalf("unexpected protection/unaffected report: %+v", report)
	}

	after := svc.GetState()
	chapter3 := stateChapter(t, after, "ch-03")
	if !reflect.DeepEqual(chapter3.ExerciseSuggestions, beforeExercises3) {
		t.Error("unaffected chapter ch-03 exercise suggestions were changed")
	}
	if !chapter3.UpdatedAt.Equal(beforeChapter3.UpdatedAt) {
		t.Error("unaffected chapter ch-03 UpdatedAt was changed")
	}
	chapter4 := stateChapter(t, after, "ch-04")
	if chapter4.ExerciseSuggestions[0].MockReason == beforeReason4 {
		t.Error("affected chapter mock suggestion was not recomputed after objective change")
	}
	if chapter4.ImpactStatus != ImpactRecomputed || chapter4.RecomputedAt == nil {
		t.Errorf("affected chapter missing recompute metadata: %+v", chapter4)
	}
}

func TestCompletedAndLockedChaptersAreNotOverwritten(t *testing.T) {
	svc, _ := newSeedService(t)
	before := svc.GetState()
	completedBefore := stateChapter(t, before, "ch-01")
	lockedBefore := stateChapter(t, before, "ch-02")

	_, report, err := svc.UpsertObjective(ObjectiveInput{
		ID: "obj-goal-1", Code: "OBJ-01",
		Title:       "说清课程目标与学分课时（修订）",
		Description: "更新后的目标描述。", Priority: 1,
	})
	if err != nil {
		t.Fatalf("UpsertObjective: %v", err)
	}
	wantSkipped := []string{"ch-01", "ch-02"}
	if !reflect.DeepEqual(report.SkippedProtectedIDs, wantSkipped) {
		t.Fatalf("skipped = %v, want %v", report.SkippedProtectedIDs, wantSkipped)
	}
	wantRecomputed := []string{"ch-03", "ch-04", "ch-05", "ch-06"}
	if !reflect.DeepEqual(report.RecomputedIDs, wantRecomputed) {
		t.Fatalf("recomputed = %v, want %v", report.RecomputedIDs, wantRecomputed)
	}

	after := svc.GetState()
	completedAfter := stateChapter(t, after, "ch-01")
	lockedAfter := stateChapter(t, after, "ch-02")
	if !reflect.DeepEqual(completedAfter.ExerciseSuggestions, completedBefore.ExerciseSuggestions) ||
		!completedAfter.UpdatedAt.Equal(completedBefore.UpdatedAt) {
		t.Error("completed chapter was overwritten by recompute")
	}
	if !reflect.DeepEqual(lockedAfter.ExerciseSuggestions, lockedBefore.ExerciseSuggestions) ||
		!lockedAfter.UpdatedAt.Equal(lockedBefore.UpdatedAt) {
		t.Error("locked chapter was overwritten by recompute")
	}
	if !completedAfter.Completed || !lockedAfter.Locked {
		t.Error("protection flags were lost")
	}
}

func TestCycleBlocksPublishAndRollbackRestoresDependencies(t *testing.T) {
	svc, _ := newSeedService(t)
	seedVersionID := svc.GetState().Versions[0].ID

	cyclePrereqs := []string{"ch-02", "ch-04"}
	if _, err := svc.UpdateChapter("ch-03", ChapterInput{PrerequisiteIDs: &cyclePrereqs}); err != nil {
		t.Fatalf("introduce cycle update: %v", err)
	}

	_, err := svc.Publish()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("publish cycle error = %T %v, want ValidationError", err, err)
	}
	if validationErr.Report.OK {
		t.Fatal("validation report unexpectedly OK for cycle")
	}
	foundCycle := false
	for _, issue := range validationErr.Report.Issues {
		if issue.Code == "cycle_detected" && len(issue.Cycle) == 2 {
			foundCycle = true
		}
	}
	if !foundCycle {
		t.Fatalf("cycle issue missing: %+v", validationErr.Report.Issues)
	}
	if got := svc.GetState(); got.Course.Status != StatusDraft || len(got.Versions) != 1 {
		t.Fatalf("failed publish changed status/versions: status=%s versions=%d", got.Course.Status, len(got.Versions))
	}

	if _, err := svc.RollbackVersion(seedVersionID); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	state := svc.GetState()
	chapter3 := stateChapter(t, state, "ch-03")
	chapter4 := stateChapter(t, state, "ch-04")
	if !reflect.DeepEqual(chapter3.PrerequisiteIDs, []string{"ch-02"}) {
		t.Errorf("rollback did not restore ch-03 dependencies: %v", chapter3.PrerequisiteIDs)
	}
	if !reflect.DeepEqual(chapter4.PrerequisiteIDs, []string{"ch-03"}) {
		t.Errorf("rollback did not restore ch-04 dependencies: %v", chapter4.PrerequisiteIDs)
	}
	if !chapter3.Completed && !chapter3.Locked {
		t.Log("ch-03 is editable as expected")
	}

	report, err := svc.Publish()
	if err != nil {
		t.Fatalf("publish after rollback: %v (%+v)", err, report)
	}
	if !report.OK || svc.GetState().Course.Status != StatusPublished {
		t.Fatal("course should publish after rollback")
	}
}

func TestChapterCodeRenameWritesLegacyPathAndHourSnapshot(t *testing.T) {
	svc, dir := newSeedService(t)
	newCode := "CH-03-R"
	newHours := 9
	if _, err := svc.UpdateChapter("ch-03", ChapterInput{Code: &newCode, Hours: &newHours}); err != nil {
		t.Fatalf("update chapter: %v", err)
	}
	state := svc.GetState()
	foundLegacy := false
	for _, path := range state.LegacyPaths {
		if path.OldPath == "/chapters/CH-03" && path.NewPath == "/chapters/CH-03-R" {
			foundLegacy = true
		}
	}
	if !foundLegacy {
		t.Error("rename did not record old path")
	}
	latest := state.HourSnapshots[len(state.HourSnapshots)-1]
	if latest.ChapterID != "ch-03" || latest.Hours != 9 || latest.Reason != "chapter-hours-update" {
		t.Errorf("unexpected latest hour snapshot: %+v", latest)
	}
	data, err := os.ReadFile(filepath.Join(dir, "legacy_paths.json"))
	if err != nil || !containsString(string(data), "/chapters/CH-03") {
		t.Fatalf("legacy path file not updated: %v", err)
	}
}

func TestGenerateMockOrderDoesNotUpdateProtectedChapters(t *testing.T) {
	svc, _ := newSeedService(t)
	before := svc.GetState()
	completedBefore := stateChapter(t, before, "ch-01")
	lockedBefore := stateChapter(t, before, "ch-02")

	order, report, err := svc.GenerateMockOrder()
	if err != nil {
		t.Fatalf("GenerateMockOrder: %v", err)
	}
	if !report.OK || len(order) != 6 {
		t.Fatalf("mock order report=%+v order=%v", report, order)
	}
	after := svc.GetState()
	completedAfter := stateChapter(t, after, "ch-01")
	lockedAfter := stateChapter(t, after, "ch-02")
	if completedAfter.MockOrder != completedBefore.MockOrder || !completedAfter.UpdatedAt.Equal(completedBefore.UpdatedAt) {
		t.Error("completed chapter mock order metadata was changed")
	}
	if lockedAfter.MockOrder != lockedBefore.MockOrder || !lockedAfter.UpdatedAt.Equal(lockedBefore.UpdatedAt) {
		t.Error("locked chapter mock order metadata was changed")
	}
	editable := stateChapter(t, after, "ch-03")
	if editable.MockOrder != 3 {
		t.Errorf("editable ch-03 mock order = %d, want 3", editable.MockOrder)
	}
}

func containsString(value, substring string) bool {
	return len(substring) == 0 || (len(value) >= len(substring) && indexString(value, substring) >= 0)
}

func indexString(value, substring string) int {
	for i := 0; i+len(substring) <= len(value); i++ {
		if value[i:i+len(substring)] == substring {
			return i
		}
	}
	return -1
}

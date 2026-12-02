package engine_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"logcluster/internal/engine"
	"logcluster/internal/model"
	"logcluster/internal/store"
)

func at(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func logInput(eventID, timestamp, exceptionType, source, message, fingerprint string) model.IngestInput {
	return model.IngestInput{
		EventID:       eventID,
		Timestamp:     at(timestamp),
		ExceptionType: exceptionType,
		Source:        source,
		Message:       message,
		Fingerprint:   fingerprint,
		Level:         "error",
		StackTrace:    "at payment.Client.Do",
	}
}

func TestIncrementalLateFingerprintChangeAndDuplicateRetry(t *testing.T) {
	cluster, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	late := logInput("late-1", "2026-12-03T09:00:00Z", "TimeoutError", "checkout-api",
		"payment 456 timed out after 30s", "")
	result, err := cluster.Ingest([]model.IngestInput{
		logInput("first-1", "2026-12-03T10:00:00Z", "TimeoutError", "checkout-api",
			"payment 123 timed out after 30s", ""),
		late,
		late,
		logInput("rotated-1", "2026-12-03T11:00:00Z", "TimeoutError", "checkout-api",
			"payment 999 timed out after 30s", "fp_payment_rotated"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Accepted != 3 || result.Duplicates != 1 {
		t.Fatalf("unexpected batch result: %#v", result)
	}
	if result.Results[0].Arrival != model.ArrivalNewIssue {
		t.Fatalf("first event should be a new issue: %#v", result.Results[0])
	}
	if result.Results[0].EventID != "first-1" {
		t.Fatalf("external event id was not returned: %#v", result.Results[0])
	}
	if result.Results[1].Arrival != model.ArrivalKnownIssue {
		t.Fatalf("late event should join known issue: %#v", result.Results[1])
	}
	if result.Results[2].Arrival != model.ArrivalDuplicate {
		t.Fatalf("retry should be a duplicate: %#v", result.Results[2])
	}
	if result.Results[2].EventID != "late-1" {
		t.Fatalf("duplicate should refer to the external retry id: %#v", result.Results[2])
	}
	if result.Results[3].Arrival != model.ArrivalFingerprintChange {
		t.Fatalf("rotated fingerprint should be recorded: %#v", result.Results[3])
	}

	groups := cluster.Groups()
	if len(groups) != 1 {
		t.Fatalf("expected one group, got %d", len(groups))
	}
	group := groups[0]
	if group.Count != 3 {
		t.Fatalf("duplicate retry changed count: %#v", group)
	}
	if !group.FirstSeen.Equal(at("2026-12-03T09:00:00Z")) {
		t.Fatalf("late event did not move first_seen: %s", group.FirstSeen)
	}
	if !group.LastSeen.Equal(at("2026-12-03T11:00:00Z")) {
		t.Fatalf("unexpected last_seen: %s", group.LastSeen)
	}
	if group.LatestArrival != model.ArrivalFingerprintChange {
		t.Fatalf("unexpected latest arrival: %q", group.LatestArrival)
	}
	if len(group.Fingerprints) != 2 {
		t.Fatalf("expected current and old fingerprint, got %#v", group.Fingerprints)
	}
	oldFingerprints := 0
	for _, fingerprint := range group.Fingerprints {
		if !fingerprint.Current {
			oldFingerprints++
		}
	}
	if oldFingerprints != 1 {
		t.Fatalf("expected exactly one old fingerprint: %#v", group.Fingerprints)
	}

	snapshot, err := store.Open(cluster.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := snapshot.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Events) != 3 || len(data.Fingerprints) != 2 {
		t.Fatalf("unexpected persisted data: %d events, %d fingerprints", len(data.Events), len(data.Fingerprints))
	}

	reloaded, err := engine.New(cluster.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	reloadedGroups := reloaded.Groups()
	if len(reloadedGroups) != 1 || reloadedGroups[0].Count != 3 {
		t.Fatalf("reload lost grouping: %#v", reloadedGroups)
	}
	retry, err := reloaded.Ingest([]model.IngestInput{late})
	if err != nil {
		t.Fatal(err)
	}
	if retry.Accepted != 0 || retry.Duplicates != 1 {
		t.Fatalf("retry after restart was not deduplicated: %#v", retry)
	}
	if got := reloaded.Groups()[0].Count; got != 3 {
		t.Fatalf("retry after restart changed count to %d", got)
	}
}

func TestNewInitializesJSONFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.New(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{store.RawLogsFile, store.FingerprintsFile, store.ManualMergesFile} {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("expected %s to be created: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("expected %s to contain a JSON document", name)
		}
	}
}

func TestKnownFingerprintKeepsIdentityWhenLateTemplateArrives(t *testing.T) {
	cluster, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	result, err := cluster.Ingest([]model.IngestInput{
		logInput("identity-1", "2026-12-03T10:00:00Z", "CacheError", "orders-api",
			"cache warmup failed", "fp_shared"),
		logInput("identity-late", "2026-12-03T09:00:00Z", "CacheError", "orders-api",
			"cache lookup failed", "fp_shared"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Results[0].Arrival != model.ArrivalNewIssue ||
		result.Results[1].Arrival != model.ArrivalKnownIssue {
		t.Fatalf("known fingerprint should classify the new template as known: %#v", result.Results)
	}
	groups := cluster.Groups()
	if len(groups) != 1 {
		t.Fatalf("expected one group, got %d", len(groups))
	}
	group := groups[0]
	if group.Template != "cache warmup failed" {
		t.Fatalf("late template replaced stable group identity: %q", group.Template)
	}
	if !group.FirstSeen.Equal(at("2026-12-03T09:00:00Z")) || group.Count != 2 {
		t.Fatalf("late event did not update timeline: %#v", group)
	}
}

func TestMergeAndSplitRestoreGroupsAndFirstSeen(t *testing.T) {
	cluster, err := engine.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	result, err := cluster.Ingest([]model.IngestInput{
		logInput("db-1", "2026-12-03T10:00:00Z", "DatabaseError", "orders-api",
			"database connection refused", ""),
		logInput("cache-1", "2026-12-03T11:00:00Z", "DatabaseError", "orders-api",
			"cache warmup failed", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 2 ||
		result.Results[0].Arrival != model.ArrivalNewIssue ||
		result.Results[1].Arrival != model.ArrivalNewIssue {
		t.Fatalf("new templates should create distinct new issues: %#v", result.Results)
	}
	targetID := result.Results[0].GroupID
	sourceID := result.Results[1].GroupID
	if targetID == sourceID {
		t.Fatal("distinct templates must create distinct groups")
	}
	if len(cluster.Groups()) != 2 {
		t.Fatalf("expected two base groups, got %d", len(cluster.Groups()))
	}

	merge, err := cluster.Merge([]string{sourceID}, targetID)
	if err != nil {
		t.Fatal(err)
	}
	if merge.Status != model.MergeActive || len(merge.Before) != 2 {
		t.Fatalf("merge record did not capture originals: %#v", merge)
	}
	mergedGroups := cluster.Groups()
	if len(mergedGroups) != 1 || !mergedGroups[0].Merged || mergedGroups[0].Count != 2 {
		t.Fatalf("merge did not combine groups: %#v", mergedGroups)
	}

	lateSource := logInput("cache-late", "2026-12-03T09:00:00Z", "DatabaseError", "orders-api",
		"cache warmup failed", "")
	lateResult, err := cluster.Ingest([]model.IngestInput{lateSource})
	if err != nil {
		t.Fatal(err)
	}
	if lateResult.Results[0].Arrival != model.ArrivalKnownIssue {
		t.Fatalf("late source template should still be known: %#v", lateResult.Results[0])
	}
	merged, err := cluster.Group(targetID)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Count != 3 || !merged.FirstSeen.Equal(at("2026-12-03T09:00:00Z")) {
		t.Fatalf("merged group did not absorb late event: %#v", merged)
	}

	split, err := cluster.Split(merge.ID)
	if err != nil {
		t.Fatal(err)
	}
	if split.Merge.Status != model.MergeSplit || len(split.Groups) != 2 {
		t.Fatalf("unexpected split result: %#v", split)
	}
	restored := make(map[string]model.Group, len(split.Groups))
	for _, group := range split.Groups {
		restored[group.ID] = group
	}
	if restored[targetID].Count != 1 || !restored[targetID].FirstSeen.Equal(at("2026-12-03T10:00:00Z")) {
		t.Fatalf("target group was not restored: %#v", restored[targetID])
	}
	if restored[sourceID].Count != 2 || !restored[sourceID].FirstSeen.Equal(at("2026-12-03T09:00:00Z")) {
		t.Fatalf("source group/first_seen was not restored: %#v", restored[sourceID])
	}

	reloaded, err := engine.New(cluster.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Groups()) != 2 {
		t.Fatalf("split state was not persisted")
	}
	merges := reloaded.Merges()
	if len(merges) != 1 || merges[0].Status != model.MergeSplit || merges[0].SplitAt == nil {
		t.Fatalf("split audit record was not persisted: %#v", merges)
	}
}

func TestActiveMergeSurvivesRestartAndCanSplit(t *testing.T) {
	dir := t.TempDir()
	cluster, err := engine.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	result, err := cluster.Ingest([]model.IngestInput{
		logInput("restart-a", "2026-12-03T10:00:00Z", "RedisError", "billing-api",
			"redis connection reset", ""),
		logInput("restart-b", "2026-12-03T11:00:00Z", "RedisError", "billing-api",
			"redis command timed out", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	targetID := result.Results[0].GroupID
	merge, err := cluster.Merge([]string{result.Results[1].GroupID}, targetID)
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := engine.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	groups := reloaded.Groups()
	if len(groups) != 1 || !groups[0].Merged || groups[0].Count != 2 {
		t.Fatalf("active merge was not restored after restart: %#v", groups)
	}
	split, err := reloaded.Split(merge.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(split.Groups) != 2 {
		t.Fatalf("split after restart did not restore groups: %#v", split.Groups)
	}
	if split.Merge.Status != model.MergeSplit {
		t.Fatalf("unexpected split state: %#v", split.Merge)
	}
}

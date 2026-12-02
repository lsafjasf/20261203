package store

import (
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return New(t.TempDir())
}

func testReport(id, source string) *Report {
	return &Report{
		ID:      id,
		Source:  source,
		Symptom: "设置页面白屏空指针",
		Version: "v3.4.1",
		Path:    "web/profile/settings/page.ts",
		Repro: Repro{
			Steps: "登录后点头像", Env: "Chrome", Expected: "打开", Actual: "白屏",
		},
		Attachments: []Attachment{
			{ID: id + "-a1", Name: "a.png", ContentRef: "ref-a"},
			{ID: id + "-a2", Name: "b.log", ContentRef: "ref-b"},
		},
	}
}

func TestMergeRetainsFullReportsAndSplitsBackOut(t *testing.T) {
	st := newTestStore(t)
	r1, r2 := testReport("r1", "portal"), testReport("r2", "email")
	if err := st.IngestReport(r1); err != nil {
		t.Fatal(err)
	}
	if err := st.IngestReport(r2); err != nil {
		t.Fatal(err)
	}

	c, err := st.Merge("", []string{"r1", "r2"}, "白屏缺陷", "人工确认", "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if c.Origin != OriginManual {
		t.Fatalf("cluster origin must be manual, got %s", c.Origin)
	}

	// Every report, attachment and repro condition stays fully readable.
	got, err := st.GetReport("r1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Attachments) != 2 || got.Repro.Steps == "" {
		t.Fatal("merged report must keep all attachments and repro conditions")
	}

	// Split r1 back out: snapshot must contain the full report.
	snap, err := st.Split("r1", "审核后独立", "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Report.ID != "r1" || len(snap.Report.Attachments) != 2 ||
		snap.Report.Repro.Steps != "登录后点头像" {
		t.Fatal("split snapshot must retain full report with attachments and repro")
	}
	snaps, err := st.ListSnapshots()
	if err != nil || len(snaps) != 1 {
		t.Fatalf("one snapshot JSON expected, got %d err=%v", len(snaps), err)
	}

	// r2 remains in the cluster; r1 is independently available again.
	c2, err := st.GetCluster(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.ReportIDs) != 1 || c2.ReportIDs[0] != "r2" {
		t.Fatalf("cluster should only contain r2, got %v", c2.ReportIDs)
	}
}

func TestAttachmentWithdrawalOnlyAffectsThatEvidence(t *testing.T) {
	st := newTestStore(t)
	r := testReport("r1", "portal")
	if err := st.IngestReport(r); err != nil {
		t.Fatal(err)
	}
	if err := st.WithdrawAttachment("r1", "r1-a1", "reviewer"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetReport("r1")
	if !got.Attachments[0].Withdrawn || got.Attachments[1].Withdrawn {
		t.Fatal("only the targeted attachment may be withdrawn")
	}
	if got.Repro.Steps == "" {
		t.Fatal("repro conditions must survive attachment withdrawal")
	}
}

func TestSourceWithdrawalIsScoped(t *testing.T) {
	st := newTestStore(t)
	_ = st.IngestReport(testReport("r1", "email"))
	_ = st.IngestReport(testReport("r2", "portal"))
	n, err := st.WithdrawSource("email", "reviewer")
	if err != nil || n != 1 {
		t.Fatalf("one report affected expected, got %d err=%v", n, err)
	}
	emailR, _ := st.GetReport("r1")
	portalR, _ := st.GetReport("r2")
	if !emailR.Withdrawn {
		t.Fatal("email report must be withdrawn")
	}
	if portalR.Withdrawn {
		t.Fatal("portal evidence must be untouched")
	}
}

func TestScanCandidatesNeverTouchClusters(t *testing.T) {
	st := newTestStore(t)
	_ = st.IngestReport(testReport("r1", "portal"))
	_ = st.IngestReport(testReport("r2", "portal"))
	c, err := st.Merge("", []string{"r1", "r2"}, "t", "manual", "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	// Repeated candidate replacement must leave the manual cluster intact.
	for i := 0; i < 3; i++ {
		if err := st.ReplaceCandidates(nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.GetCluster(c.ID)
	if err != nil || len(got.ReportIDs) != 2 {
		t.Fatalf("manual cluster must survive incremental scans, got %+v err=%v", got, err)
	}
}

func TestMergeRejectsCrossClusterMerge(t *testing.T) {
	st := newTestStore(t)
	for _, id := range []string{"r1", "r2", "r3"} {
		_ = st.IngestReport(testReport(id, "portal"))
	}
	if _, err := st.Merge("", []string{"r1", "r2"}, "a", "m", "reviewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Merge("", []string{"r3"}, "b", "m", "reviewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Merge("", []string{"r2", "r3"}, "b", "m", "reviewer"); err == nil {
		t.Fatal("merging a report that already belongs to another cluster must fail")
	}
}

func TestCommentsArePersisted(t *testing.T) {
	st := newTestStore(t)
	_ = st.IngestReport(testReport("r1", "portal"))
	c, _ := st.Merge("", []string{"r1"}, "t", "m", "reviewer")
	if _, err := st.AddComment(c.ID, "qa", "需要补充日志"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetCluster(c.ID)
	if len(got.Comments) != 1 || got.Comments[0].Body != "需要补充日志" {
		t.Fatalf("comment not persisted: %+v", got.Comments)
	}
}

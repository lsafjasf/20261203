package match

import (
	"testing"

	"feedbackmerge/internal/store"
)

func sampleReports() []store.Report {
	mk := func(id, symptom, version, path string) store.Report {
		return store.Report{
			ID:      id,
			Source:  "portal",
			Symptom: symptom,
			Version: version,
			Path:    path,
			Repro:   store.Repro{Steps: "s", Actual: "a"},
			Attachments: []store.Attachment{
				{ID: id + "-att", Name: "x.png"},
			},
		}
	}
	return []store.Report{
		mk("r1", "登录后点击头像设置页面白屏空指针异常", "v3.4.1", "web/profile/settings/page.ts"),
		mk("r2", "点击头像进入账号设置时白屏空指针异常", "v3.4.2", "web/profile/settings/page.ts"),
		mk("r3", "完全无关的推送通知后台收不到消息问题", "v2.0.0", "mobile/push/service.kt"),
	}
}

func TestScanFindsSymptomPathDuplicates(t *testing.T) {
	candidates := Scan(sampleReports())
	if len(candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d: %+v", len(candidates), candidates)
	}
	c := candidates[0]
	if c.ReportA != "r1" || c.ReportB != "r2" {
		t.Fatalf("unexpected pair %s %s", c.ReportA, c.ReportB)
	}
	if c.Path != 1 {
		t.Fatalf("identical path should score 1, got %f", c.Path)
	}
	if c.Version != 0.6 {
		t.Fatalf("minor-version match should score 0.6, got %f", c.Version)
	}
	if c.Symptom <= 0 {
		t.Fatalf("symptom overlap expected, got %f", c.Symptom)
	}
	if len(c.Reasons) == 0 || len(c.Gaps) == 0 {
		t.Fatal("local mock must provide both reasons and gaps")
	}
}

func TestScanSkipsWithdrawnReports(t *testing.T) {
	reports := sampleReports()
	reports[1].Withdrawn = true
	if got := Scan(reports); len(got) != 0 {
		t.Fatalf("withdrawn evidence must be excluded, got %d", len(got))
	}
}

func TestVersionScore(t *testing.T) {
	if versionScore("v3.4.1", "3.4.1") != 1 {
		t.Fatal("identical versions should score 1")
	}
	if versionScore("v3.4.1", "v3.4.9") != 0.6 {
		t.Fatal("same major.minor should score 0.6")
	}
	if versionScore("v3.4.1", "v4.0.0") != 0 {
		t.Fatal("different major version should score 0")
	}
}

func TestPathScoreEndMatch(t *testing.T) {
	got := pathScore("a/b/c/page.ts", "x/y/z/page.ts")
	if got < 0.8 {
		t.Fatalf("same path endpoint expected >= 0.8, got %f", got)
	}
}

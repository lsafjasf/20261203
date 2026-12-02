package moderation

import (
	"encoding/json"
	"os"
	"testing"

	"appealguard/internal/domain"
)

func loadRules(t *testing.T) *domain.RulesFile {
	t.Helper()
	data, err := os.ReadFile("../../data/rules.json")
	if err != nil {
		t.Fatalf("read rules seed: %v", err)
	}
	var rf domain.RulesFile
	if err := json.Unmarshal(data, &rf); err != nil {
		t.Fatalf("parse rules: %v", err)
	}
	return &rf
}

func TestCategoriesProvidedByMock(t *testing.T) {
	m := New()
	if len(m.Categories) < 7 {
		t.Fatalf("expected at least 7 categories, got %d", len(m.Categories))
	}
	codes := map[string]bool{}
	for _, c := range m.Categories {
		codes[c.Code] = true
		if c.Name == "" || c.Color == "" {
			t.Fatalf("category %+v missing fields", c)
		}
	}
	for _, want := range []string{"violence", "gambling", "fraud", "abuse", "ads", "misinfo", "porn"} {
		if !codes[want] {
			t.Errorf("missing category %q", want)
		}
	}
}

func TestScanBindsFragmentsWithRuneOffsets(t *testing.T) {
	rf := loadRules(t)
	v2, err := Version(rf, "rv-2026.11.15")
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	text := "我们梳理了电商平台上的刷单乱象，防范虚假交易风险，绝不提供刷量服务。"
	hits := m.Scan(text, v2.Version, v2.Rules)
	if len(hits) != 3 {
		t.Fatalf("expected 3 hits, got %d: %+v", len(hits), hits)
	}
	wantTexts := map[string]bool{"刷单": false, "虚假交易": false, "刷量": false}
	runes := []rune(text)
	for _, h := range hits {
		if h.RuleID != "R-FRAUD-002" || h.Category != "fraud" {
			t.Errorf("unexpected hit rule/category: %s %s", h.RuleID, h.Category)
		}
		if h.RuleVersion != v2.Version {
			t.Errorf("hit rule version not bound: %s", h.RuleVersion)
		}
		if !h.Editable || h.Suggestion == "" {
			t.Errorf("hit %s should be editable with mock suggestion", h.ID)
		}
		if got := string(runes[h.Start:h.End]); got != h.Text {
			t.Errorf("offset slice %q != bound text %q", got, h.Text)
		}
		if h.Start < 0 || h.End > len(runes) {
			t.Errorf("offsets out of range: %d-%d (runes %d)", h.Start, h.End, len(runes))
		}
		if _, ok := wantTexts[h.Text]; ok {
			wantTexts[h.Text] = true
		}
		if h.ID == "" {
			t.Error("hit id empty")
		}
	}
	for text, seen := range wantTexts {
		if !seen {
			t.Errorf("expected hit fragment %q not found", text)
		}
	}
}

func TestScanLongestPhraseWinsAndNoOverlap(t *testing.T) {
	rf := loadRules(t)
	v2, _ := Version(rf, "rv-2026.11.15")
	m := New()
	hits := m.Scan("有人发在线赌场链接", v2.Version, v2.Rules)
	if len(hits) != 1 {
		t.Fatalf("expected exactly 1 non-overlapping hit, got %d: %+v", len(hits), hits)
	}
	if hits[0].Text != "在线赌场" || hits[0].RuleID != "R-GAMBLE-001" {
		t.Fatalf("longest phrase should win, got %+v", hits[0])
	}
}

func TestScanVersionSnapshotAndRevocation(t *testing.T) {
	rf := loadRules(t)
	m := New()
	v1, _ := Version(rf, "rv-2026.09.01")
	hits := m.Scan("刷单与虚假交易", v1.Version, v1.Rules)
	if len(hits) != 0 {
		t.Fatalf("v1 must not contain R-FRAUD-002 keywords, got %+v", hits)
	}
	revoked := map[string]domain.Revocation{
		"R-FRAUD-002": {RuleID: "R-FRAUD-002", AppealID: "APL-X"},
	}
	eff := EffectiveRules(rf, "rv-2026.11.15", revoked)
	for _, r := range eff {
		if r.ID == "R-FRAUD-002" {
			t.Fatal("revoked rule must be filtered from effective rules")
		}
	}
	if len(eff) != len(rf.Versions[1].Rules)-1 {
		t.Fatalf("expected %d effective rules, got %d", len(rf.Versions[1].Rules)-1, len(eff))
	}
}

func TestHashOutputStable(t *testing.T) {
	rf := loadRules(t)
	v2, _ := Version(rf, "rv-2026.11.15")
	m := New()
	hits := m.Scan("刷单", v2.Version, v2.Rules)
	h1 := HashOutput("刷单", v2.Version, hits)
	h2 := HashOutput("刷单", v2.Version, hits)
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("hash unstable/invalid: %q %q", h1, h2)
	}
}

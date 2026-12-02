package matching

import (
	"testing"

	"defectreview/internal/model"
)

func TestKeyNormalizesMailPrefixAndWhitespace(t *testing.T) {
	left, leftBasis := Key("Re: [Bug] 导出 报表 一直转圈", "描述")
	right, rightBasis := Key("导出报表一直转圈", "另一段描述")
	if left != right {
		t.Fatalf("expected normalized titles to share key\nleft=%s\nright=%s", left, right)
	}
	if leftBasis != "title" || rightBasis != "title" {
		t.Fatalf("expected title basis, got %q and %q", leftBasis, rightBasis)
	}
}

func TestKeyFallsBackToDescription(t *testing.T) {
	key, basis := Key("", "登录后页面一直白屏，刷新也没有恢复")
	if key == "" || basis != "description" {
		t.Fatalf("expected description basis and non-empty key, got %q %q", key, basis)
	}
}

func TestSimilarityAndCandidates(t *testing.T) {
	reports := []*model.Report{
		{
			ID:       "r1",
			MatchKey: "unused",
			Fields: map[string]*model.FieldState{
				model.FieldTitle:       {Value: "导出报表一直转圈"},
				model.FieldDescription: {Value: "选择日期后点击导出，进度条卡住并超时"},
			},
			Sources: []model.Source{{ID: "s1"}},
		},
		{
			ID:       "r2",
			MatchKey: "unused",
			Fields: map[string]*model.FieldState{
				model.FieldTitle:       {Value: "移动端支付后订单状态未更新"},
				model.FieldDescription: {Value: "支付成功但订单仍显示待支付"},
			},
			Sources: []model.Source{{ID: "s2"}},
		},
	}
	key, _ := Key("Re: 导出报表一直转圈", "点击导出后一直转圈")
	reports[0].MatchKey = key
	candidates := Candidates(reports, "导出报表一直转圈", "点击导出后一直转圈", 5)
	if len(candidates) == 0 || candidates[0].ReportID != "r1" || !candidates[0].ExactKey {
		t.Fatalf("expected exact candidate r1 first, got %#v", candidates)
	}
	if score := Similarity("导出报表一直转圈", "进度条卡住", "导出报表一直转圈", "完全不同"); score < 0.6 {
		t.Fatalf("same title should have high similarity, got %f", score)
	}
}

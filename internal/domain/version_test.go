package domain

import "testing"

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"1.10.2", "1.2.0", 1},
		{"2.0.0", "2.0.0", 0},
		{"v1.0", "1.0.1", -1},
		{"3.1", "3.1.2", -1},
	}
	for _, tc := range cases {
		if got := CompareVersion(tc.left, tc.right); got != tc.want {
			t.Errorf("CompareVersion(%q,%q)=%d want %d", tc.left, tc.right, got, tc.want)
		}
	}
}

func TestVersionSatisfied(t *testing.T) {
	if !VersionSatisfied("2.1.0", "1.0.0", "4.0.0") {
		t.Error("兼容版本应通过")
	}
	if VersionSatisfied("5.0.0", "1.0.0", "4.0.0") {
		t.Error("资源版本新于上下文版本应拒绝")
	}
	if VersionSatisfied("3.0.0", "4.2.0", "4.0.0") {
		t.Error("最低兼容版本高于上下文版本应拒绝")
	}
}

func TestIntersectAndUnique(t *testing.T) {
	got := Intersect([]string{"a", "b", "a", "c"}, []string{"b", "c", "d"})
	want := []string{"b", "c"}
	if len(got) != len(want) {
		t.Fatalf("交集结果 %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("交集结果 %v want %v", got, want)
		}
	}
}

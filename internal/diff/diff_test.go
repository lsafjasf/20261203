package diff

import (
	"testing"

	"apidiff/mock"
)

func loadInterfaces(t *testing.T) []mock.Interface {
	t.Helper()
	all, err := mock.Load()
	if err != nil {
		t.Fatalf("加载 mock: %v", err)
	}
	return all
}

func TestCompareV1ToV2AffectedFields(t *testing.T) {
	all := loadInterfaces(t)
	rep := Compare(all[0], all[1])

	kinds := map[ChangeKind]int{}
	for _, bc := range rep.Breaking {
		kinds[bc.Kind]++
		if len(bc.AffectedFields) == 0 && bc.Kind != KindMethodAdded {
			t.Errorf("变更 %s 缺少受影响字段", bc.Fingerprint)
		}
		if len(bc.MigrationSteps) == 0 {
			t.Errorf("变更 %s 缺少 mock 迁移步骤", bc.Fingerprint)
		}
	}

	want := map[ChangeKind]int{
		KindFieldRemoved:  10,
		KindFieldAdded:    0,
		KindTypeChanged:   1,
		KindRequiredAdded: 1,
		KindPathChanged:   3,
	}
	for kind, n := range want {
		if kinds[kind] != n {
			t.Errorf("变更类型 %s 数量=%d, 期望 %d", kind, kinds[kind], n)
		}
	}
}

func TestFingerprintStableAcrossScans(t *testing.T) {
	all := loadInterfaces(t)
	first := Compare(all[0], all[1])
	second := Compare(all[0], all[1])
	if len(first.Breaking) != len(second.Breaking) {
		t.Fatal("两次扫描结果数量不一致")
	}
	for i := range first.Breaking {
		if first.Breaking[i].Fingerprint != second.Breaking[i].Fingerprint {
			t.Fatal("指纹不稳定，重扫无法关联人工判断")
		}
	}
}

func TestMethodRemovedInV3(t *testing.T) {
	all := loadInterfaces(t)
	rep := Compare(all[1], all[2])
	found := false
	for _, bc := range rep.Breaking {
		if bc.Kind == KindMethodRemoved && bc.Method == "Refund" {
			found = true
		}
	}
	if !found {
		t.Fatal("应识别 v3 移除 Refund 方法")
	}
}

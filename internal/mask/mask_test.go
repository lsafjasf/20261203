package mask

import (
	"testing"

	"github.com/lsafjasf/auditserver/internal/domain"
)

func TestCanSee(t *testing.T) {
	if CanSee("reviewer", domain.PrivacySensitive) {
		t.Fatal("reviewer 不应看到敏感字段明文")
	}
	if !CanSee("admin", domain.PrivacySensitive) {
		t.Fatal("admin 应看到全部字段")
	}
	if CanSee("applicant", domain.PrivacyInternal) {
		t.Fatal("applicant 不应看到内部字段")
	}
}

func TestMaskValue(t *testing.T) {
	cases := map[string]string{
		"13800138000":        "138****8000",
		"310101199003071234": "3101************34",
		"lina@example.com":   "l***@example.com",
	}
	for in, want := range cases {
		var key string
		switch len(in) {
		case 11:
			key = "phone"
		case 18:
			key = "id_card"
		default:
			key = "email"
		}
		if got := MaskValue(key, in); got != want {
			t.Fatalf("MaskValue(%s)=%s, want %s", in, got, want)
		}
	}
}

func TestMaskApplicationKeepsOriginal(t *testing.T) {
	app := domain.MergedApplication{
		Fields: []domain.FieldState{
			{Key: "phone", Value: "13800138000", Values: []string{"13800138000"}},
			{Key: "name", Value: "张伟", Values: []string{"张伟"}},
		},
	}
	out := MaskApplication("applicant", app)
	if out.Fields[0].Value == "13800138000" {
		t.Fatal("敏感字段应被脱敏")
	}
	if app.Fields[0].Value != "13800138000" {
		t.Fatal("脱敏不应修改原对象")
	}
	if out.Fields[1].Value != "张伟" {
		t.Fatal("公开字段应保持明文")
	}
}

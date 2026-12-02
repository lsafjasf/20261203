package domain

import "testing"

func TestNormalizeAndDedupKey(t *testing.T) {
	if NormalizeContent("  Hello   World\n") != "hello world" {
		t.Fatalf("规范化结果不符合预期: %q", NormalizeContent("  Hello   World\n"))
	}
	if DedupKey("") != "" {
		t.Fatal("空内容去重键应为空")
	}
	keyA := DedupKey("  如何  重置密码 ")
	keyB := DedupKey("如何 重置密码")
	if keyA != keyB {
		t.Fatalf("排版差异不应产生不同去重键: %s != %s", keyA, keyB)
	}
	if keyA == DedupKey("如何找回密码") {
		t.Fatal("不同内容不应共享去重键")
	}
}

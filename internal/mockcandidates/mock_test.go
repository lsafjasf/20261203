package mockcandidates

import "testing"

func TestRoleCandidatesAreLocalAndDeterministic(t *testing.T) {
	text := "登录页面的验证码通知与消息推送展示异常"
	first := RoleCandidates(text, 3)
	second := RoleCandidates(text, 3)
	if len(first) != 3 || len(second) != 3 {
		t.Fatalf("want 3 candidates, got %d/%d", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("candidate order must be deterministic: %v vs %v", first, second)
		}
	}
	if first[0].ID != "role_end_user" {
		t.Fatalf("login/notification text should rank end user first, got %s", first[0].ID)
	}

	goals := GoalCandidates(first[0], "登录页验证码快速刷新，消息提示更清晰", 2)
	if len(goals) == 0 || goals[0].RoleID != first[0].ID {
		t.Fatalf("goals must bind to chosen role: %+v", goals)
	}

	// Empty text still yields a safe fallback suggestion.
	fallback := GoalCandidates(first[0], "  ", 5)
	if len(fallback) != 1 {
		t.Fatalf("want one fallback goal, got %d", len(fallback))
	}
}

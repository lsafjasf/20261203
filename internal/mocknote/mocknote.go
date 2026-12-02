// Package mocknote produces user-note candidates locally. There is no
// external AI dependency: candidates are deterministic templates derived
// from the entry's error code, locale, process and recovery actions, so the
// same input always yields the same suggestions.
package mocknote

import (
	"fmt"
	"strings"

	"errortexts/internal/domain"
)

// Candidate is one suggested user note.
type Candidate struct {
	ID      string `json:"id"`
	Style   string `json:"style"`
	Locale  string `json:"locale"`
	Content string `json:"content"`
}

var templates = map[string]map[string]string{
	"zh": {
		"brief":  "操作未完成（%s）。请稍后重试；若问题持续，请按页面指引处理。",
		"steps":  "系统在执行「%s」流程时遇到错误 %s。建议：%s。如仍无法解决，请联系支持并保留错误码。",
		"ticket": "很抱歉，当前操作失败（错误码 %s）。请记录支持编号 %s 并联系客服，我们将在该流程（%s v%d）下跟进处理。",
	},
	"en": {
		"brief":  "The action could not be completed (%s). Please try again; if it persists, follow the on-screen guidance.",
		"steps":  "The system hit error %s while running the %s process. Recommended steps: %s. Keep the error code handy if it persists.",
		"ticket": "Sorry, this action failed (error code %s). Please quote support ticket %s and contact us; we will handle it under %s v%d.",
	},
}

func language(locale string) string {
	if i := strings.IndexByte(locale, '-'); i > 0 {
		locale = locale[:i]
	}
	if locale == "zh" {
		return "zh"
	}
	return "en"
}

// Generate returns three deterministic user-note candidates for an entry.
func Generate(entry *domain.TextEntry, processName string) []Candidate {
	lang := language(entry.Locale)
	tpl := templates[lang]

	recoverySteps := make([]string, 0, len(entry.Recovery))
	for _, action := range entry.Recovery {
		recoverySteps = append(recoverySteps, action.Label)
	}
	steps := strings.Join(recoverySteps, "; ")
	if steps == "" {
		if lang == "zh" {
			steps = "稍后重试"
		} else {
			steps = "retry in a moment"
		}
	}
	ticket := entry.SupportTicket
	if ticket == "" {
		ticket = "—"
	}

	var content string
	switch lang {
	case "zh":
		content = fmt.Sprintf(tpl["brief"], entry.ErrorCode)
	default:
		content = fmt.Sprintf(tpl["brief"], entry.ErrorCode)
	}
	brief := Candidate{ID: "cand-1", Style: "brief", Locale: entry.Locale, Content: content}

	var stepsContent string
	if lang == "zh" {
		stepsContent = fmt.Sprintf(tpl["steps"], processName, entry.ErrorCode, steps)
	} else {
		stepsContent = fmt.Sprintf(tpl["steps"], entry.ErrorCode, processName, steps)
	}
	stepwise := Candidate{ID: "cand-2", Style: "step_by_step", Locale: entry.Locale, Content: stepsContent}

	ticketContent := fmt.Sprintf(tpl["ticket"], entry.ErrorCode, ticket, entry.ProcessID, entry.ProcessVersion)
	withTicket := Candidate{ID: "cand-3", Style: "support_ticket", Locale: entry.Locale, Content: ticketContent}

	return []Candidate{brief, stepwise, withTicket}
}

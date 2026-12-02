// Command seed populates a data directory with a small but complete demo
// catalog: two process versions, several error codes and multilingual
// entries including an intentional missing translation.
package main

import (
	"flag"
	"log"

	"errortexts/internal/domain"
	"errortexts/internal/store"
)

func must(err error, context string) {
	if err != nil {
		log.Fatalf("%s: %v", context, err)
	}
}

func main() {
	dataDir := flag.String("data", "data", "target JSON data directory")
	flag.Parse()

	st, err := store.Open(*dataDir)
	must(err, "open store")

	if _, err := st.CreateProcess("refund", "退款流程", "订单退款支持流程"); err != nil {
		log.Printf("process refund may already exist: %v", err)
	}
	if _, err := st.CreateProcess("login", "登录流程", "账号登录与二次验证"); err != nil {
		log.Printf("process login may already exist: %v", err)
	}

	codes := []struct{ code, name string }{
		{"E1001", "支付超时"},
		{"E1002", "库存不足"},
		{"E2001", "验证码失效"},
	}
	for _, ec := range codes {
		if _, err := st.CreateErrorCode(ec.code, ec.name); err != nil {
			log.Printf("error code %s may already exist: %v", ec.code, err)
		}
	}

	recovery := []domain.RecoveryAction{
		{ID: "retry", Label: "重新发起退款", Description: "在订单页重新提交退款申请", URL: "/orders"},
		{ID: "contact", Label: "联系支持", Description: "保留错误码并联系人工客服"},
	}

	entries := []store.EntryInput{
		{
			ErrorCode: "E1001", ProcessID: "refund", ProcessVersion: 1,
			Locale: "zh-CN", Title: "退款处理超时", Message: "支付通道响应超时，退款未能完成。",
			UserNote: "请稍后重试；若多次失败请联系支持。",
			Recovery: recovery, SupportTicket: "SUP-2026-001",
			Status: domain.StatusPublished,
		},
		{
			ErrorCode: "E1001", ProcessID: "refund", ProcessVersion: 1,
			Locale: "en", Title: "Refund timed out", Message: "The payment channel timed out and the refund did not complete.",
			Recovery: recovery, SupportTicket: "SUP-2026-001",
			Status: domain.StatusPublished,
		},
		{
			ErrorCode: "E2001", ProcessID: "login", ProcessVersion: 1,
			Locale: "zh-CN", Title: "验证码已失效", Message: "验证码超过有效时间，请重新获取。",
			Recovery: []domain.RecoveryAction{{ID: "resend", Label: "重新获取验证码"}},
			Status:   domain.StatusPublished,
		},
	}
	for _, entry := range entries {
		created, err := st.CreateEntry(entry)
		if err != nil {
			log.Printf("entry %s/%s may already exist: %v", entry.ErrorCode, entry.Locale, err)
			continue
		}
		if entry.Status == domain.StatusPublished {
			if _, err := st.Publish(created.ID, "seed"); err != nil {
				log.Printf("publish %s: %v", created.ID, err)
			}
		}
	}

	log.Printf("seed complete in %s", *dataDir)
}

package main

import (
	"errors"
	"fmt"
)

func SeedDemo(service *Service) error {
	passwordInput := FeedbackInput{
		EventID:   "evt-demo-password-001",
		Source:    "web_feedback",
		SourceRef: "page-feedback",
		Action:    string(ActionAccepted),
		Prompt:    "如何重置账号密码？",
		Answer:    "你可以在登录页点击“忘记密码”，通过邮箱重置。帮助邮箱：lin.yu@example.com，客服电话 13812345678。",
		SubjectID: "user-1001",
	}
	passwordDuplicate := FeedbackInput{
		EventID:   "evt-demo-password-002",
		Source:    "mobile_app",
		SourceRef: "ios-feedback",
		Action:    string(ActionAccepted),
		Prompt:    "如何重置账号密码？！",
		Answer:    "你可以在登录页点击“忘记密码”，通过邮箱重置。帮助邮箱：support@example.org，客服电话 13998765432。",
		SubjectID: "user-1001",
	}
	jsonModified := FeedbackInput{
		EventID:       "evt-demo-json-atomic-003",
		Source:        "api_gateway",
		SourceRef:     "api-feedback",
		Action:        string(ActionModified),
		Prompt:        "Go 1.24 如何用标准库安全写入 JSON 文件？",
		Answer:        "可以直接用 ioutil.WriteFile 写入。",
		RevisedAnswer: "使用 encoding/json 序列化，先写同目录临时文件并调用 Sync，再用 os.Rename 原子替换目标 JSON。",
		Comment:       "原回答缺少原子写入和读取方一致性说明。",
		SubjectID:     "user-2048",
	}
	orderRejected := FeedbackInput{
		EventID:   "evt-demo-order-shipping-004",
		Source:    "support_ticket",
		SourceRef: "ticket-88421",
		Action:    string(ActionRejected),
		Prompt:    "订单 SO-20261203-009 为什么还没有发货？",
		Answer:    "请耐心等待。",
		Comment:   "用户反馈已超过承诺发货时间，工单联系人手机 13700137000。",
		SubjectID: "user-309",
	}
	refundAccepted := FeedbackInput{
		EventID:   "evt-demo-refund-005",
		Source:    "mobile_app",
		SourceRef: "android-feedback",
		Action:    string(ActionAccepted),
		Prompt:    "如何申请退款？",
		Answer:    "在订单详情中选择“申请退款”，填写原因后提交，退款会按原支付渠道返回，并可查看进度。",
		SubjectID: "user-512",
	}

	jsonSampleID, err := ingestSeed(service, jsonModified)
	if err != nil {
		return err
	}
	orderSampleID, err := ingestSeed(service, orderRejected)
	if err != nil {
		return err
	}
	if _, err := ingestSeed(service, passwordInput); err != nil {
		return err
	}
	if _, err := service.Ingest(passwordDuplicate); err != nil {
		return fmt.Errorf("seed duplicate feedback: %w", err)
	}
	if _, err := ingestSeed(service, refundAccepted); err != nil {
		return err
	}

	invalid := FeedbackInput{
		EventID: "evt-demo-invalid-source-006",
		Source:  "random_forum",
		Action:  string(ActionAccepted),
		Prompt:  "来源校验应拒绝未知渠道。",
		Answer:  "这条反馈不会进入候选评测集。",
	}
	if _, err := service.Ingest(invalid); err == nil {
		return errors.New("expected unknown source seed feedback to be rejected")
	}

	if _, err := service.Review(jsonSampleID, ReviewRequest{
		Decision: "approve",
		Reviewer: "reviewer-demo",
		Note:     "去标识化和去重结果正确，修改后的答案可作为正式回归样本。",
	}); err != nil {
		return fmt.Errorf("approve seed sample: %w", err)
	}
	if _, _, err := service.Withdraw(orderSampleID, WithdrawRequest{
		Reason:      "用户行使撤回权，要求停止使用该反馈样本。",
		WithdrawnBy: "compliance-bot",
	}); err != nil {
		return fmt.Errorf("withdraw seed sample: %w", err)
	}
	return nil
}

func ingestSeed(service *Service, input FeedbackInput) (string, error) {
	result, err := service.Ingest(input)
	if err != nil {
		return "", fmt.Errorf("seed feedback %s: %w", input.EventID, err)
	}
	if result.Duplicate || result.Sample == nil {
		return "", fmt.Errorf("seed feedback %s was unexpectedly duplicate", input.EventID)
	}
	return result.Sample.ID, nil
}

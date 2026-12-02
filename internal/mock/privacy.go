// Package mock 用本地规则模拟隐私风险检测与新样本建议，不发起任何外部调用。
package mock

import "regexp"

type privacyRule struct {
	label  string
	level  string
	regexp *regexp.Regexp
}

// PrivacyScanner 基于正则规则识别常见个人敏感信息。
type PrivacyScanner struct {
	rules []privacyRule
}

// NewPrivacyScanner 注册本地内置的隐私识别规则。
func NewPrivacyScanner() *PrivacyScanner {
	return &PrivacyScanner{
		rules: []privacyRule{
			{label: "身份证号", level: "high", regexp: regexp.MustCompile(`\b\d{17}[\dXx]\b`)},
			{label: "银行卡号", level: "high", regexp: regexp.MustCompile(`\b\d{16,19}\b`)},
			{label: "手机号", level: "medium", regexp: regexp.MustCompile(`\b1[3-9]\d{9}\b`)},
			{label: "电子邮箱", level: "medium", regexp: regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)},
			{label: "IPv4 地址", level: "low", regexp: regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)},
		},
	}
}

// PrivacyHit 描述一次规则命中。
type PrivacyHit struct {
	Label string `json:"label"`
	Level string `json:"level"`
	Value string `json:"value"`
}

// Scan 返回样本命中的隐私规则，无命中表示通过。
func (scanner *PrivacyScanner) Scan(content string) []PrivacyHit {
	var hits []PrivacyHit
	for _, rule := range scanner.rules {
		value := rule.regexp.FindString(content)
		if value != "" {
			hits = append(hits, PrivacyHit{Label: rule.label, Level: rule.level, Value: mask(value)})
		}
	}
	return hits
}

// mask 仅保留少量首尾字符，避免在响应里回显完整敏感信息。
func mask(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return "****"
	}
	return string(runes[:2]) + "****" + string(runes[len(runes)-2:])
}

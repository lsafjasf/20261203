package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type privacyRule struct {
	kind    string
	pattern *regexp.Regexp
	replace string
}

type Cleaner struct {
	salt  []byte
	rules []privacyRule
}

func NewCleaner(salt string) *Cleaner {
	if strings.TrimSpace(salt) == "" {
		salt = "feedback-eval-privacy-v1"
	}
	return &Cleaner{
		salt: []byte(salt),
		rules: []privacyRule{
			{kind: "email", pattern: regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), replace: "[REDACTED_EMAIL]"},
			{kind: "id_card", pattern: regexp.MustCompile(`\b\d{17}[0-9Xx]\b`), replace: "[REDACTED_ID_CARD]"},
			{kind: "bank_card", pattern: regexp.MustCompile(`\b\d{16,19}\b`), replace: "[REDACTED_BANK_CARD]"},
			{kind: "phone", pattern: regexp.MustCompile(`\b1[3-9]\d{9}\b`), replace: "[REDACTED_PHONE]"},
			{kind: "ip_address", pattern: regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`), replace: "[REDACTED_IP]"},
			{kind: "jwt", pattern: regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), replace: "[REDACTED_JWT]"},
			{kind: "openai_key", pattern: regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`), replace: "[REDACTED_API_KEY]"},
			{kind: "aws_key", pattern: regexp.MustCompile(`AKIA[0-9A-Z]{16}`), replace: "[REDACTED_API_KEY]"},
			{kind: "github_token", pattern: regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36,}`), replace: "[REDACTED_TOKEN]"},
			{kind: "bearer_token", pattern: regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-+/=]{12,}`), replace: "Bearer [REDACTED_TOKEN]"},
			{kind: "secret_assignment", pattern: regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|secret|password|passwd|authorization|token)\s*[:=]\s*["']?)[A-Za-z0-9._\-+/]{8,}`), replace: "${1}[REDACTED_SECRET]"},
			{kind: "url_secret", pattern: regexp.MustCompile(`(?i)([?&](?:token|access_token|api_key|apikey|secret|password)=)[^&\s]+`), replace: "${1}[REDACTED_SECRET]"},
			{kind: "personal_name", pattern: regexp.MustCompile(`(?:姓名|联系人|真实姓名)\s*[:：]\s*[\p{Han}]{2,6}`), replace: "姓名:[REDACTED_NAME]"},
		},
	}
}

type CleanedFeedback struct {
	Prompt           string
	Answer           string
	RevisedAnswer    string
	Comment          string
	SourceRef        string
	SubjectPseudonym string
	Redactions       []Redaction
}

func (c *Cleaner) CleanFeedback(in FeedbackInput) CleanedFeedback {
	cleaned := CleanedFeedback{
		Prompt:        c.cleanTextWithCounts(in.Prompt, &cleaned.Redactions),
		Answer:        c.cleanTextWithCounts(in.Answer, &cleaned.Redactions),
		RevisedAnswer: c.cleanTextWithCounts(in.RevisedAnswer, &cleaned.Redactions),
		Comment:       c.cleanTextWithCounts(in.Comment, &cleaned.Redactions),
		SourceRef:     c.cleanTextWithCounts(in.SourceRef, &cleaned.Redactions),
	}
	if subject := strings.TrimSpace(in.SubjectID); subject != "" {
		cleaned.SubjectPseudonym = c.Pseudonym(subject)
	}
	cleaned.Redactions = mergeRedactions(cleaned.Redactions)
	return cleaned
}

func (c *Cleaner) CleanText(value string) string {
	var counts []Redaction
	return c.cleanTextWithCounts(value, &counts)
}

func (c *Cleaner) cleanTextWithCounts(value string, counts *[]Redaction) string {
	result := value
	for _, rule := range c.rules {
		matches := rule.pattern.FindAllString(result, -1)
		if len(matches) == 0 {
			continue
		}
		if rule.kind == "ip_address" {
			result = rule.pattern.ReplaceAllStringFunc(result, func(match string) string {
				if validIPv4(match) {
					return rule.replace
				}
				return match
			})
		} else {
			result = rule.pattern.ReplaceAllString(result, rule.replace)
		}
		*counts = append(*counts, Redaction{Kind: rule.kind, Count: len(matches)})
	}
	return result
}

func mergeRedactions(items []Redaction) []Redaction {
	if len(items) == 0 {
		return nil
	}
	merged := make(map[string]int)
	order := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := merged[item.Kind]; !ok {
			order = append(order, item.Kind)
		}
		merged[item.Kind] += item.Count
	}
	result := make([]Redaction, 0, len(order))
	for _, kind := range order {
		result = append(result, Redaction{Kind: kind, Count: merged[kind]})
	}
	return result
}

func (c *Cleaner) Pseudonym(value string) string {
	mac := hmac.New(sha256.New, c.salt)
	_, _ = mac.Write([]byte("feedback-subject:" + strings.ToLower(strings.TrimSpace(value))))
	return "u_" + hex.EncodeToString(mac.Sum(nil))[:20]
}

func validIPv4(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 4 {
		return false
	}
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 255 || (len(part) > 1 && strings.HasPrefix(part, "0")) {
			return false
		}
	}
	return true
}

func CanonicalText(value string) string {
	var builder strings.Builder
	spacePending := true
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			spacePending = false
			continue
		}
		if !spacePending {
			builder.WriteByte(' ')
			spacePending = true
		}
	}
	return strings.TrimSpace(builder.String())
}

func ContentFingerprint(action FeedbackAction, prompt, reference string) (string, string) {
	canonical := strings.Join([]string{
		string(action),
		CanonicalText(prompt),
		CanonicalText(reference),
	}, "\x1f")
	sum := sha256.Sum256([]byte(canonical))
	hash := hex.EncodeToString(sum[:])
	return hash, "dedup_" + hash[:24]
}

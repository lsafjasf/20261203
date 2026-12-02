package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"
)

// NormalizeContent 统一空白并转小写，使去重与污染比对不受排版差异影响。
func NormalizeContent(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	var builder strings.Builder
	builder.Grow(len(content))
	lastSpace := false
	for _, r := range content {
		if unicode.IsSpace(r) {
			if !lastSpace {
				builder.WriteRune(' ')
			}
			lastSpace = true
			continue
		}
		builder.WriteRune(unicode.ToLower(r))
		lastSpace = false
	}
	return strings.TrimSpace(builder.String())
}

// DedupKey 对规范化文本取 SHA-256，作为样本的稳定去重键。
func DedupKey(content string) string {
	normalized := NormalizeContent(content)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

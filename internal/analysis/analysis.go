package analysis

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"logcluster/internal/model"
)

var (
	uuidPattern  = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	timePattern  = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}(?:[T ][0-9:.+-]+Z?)?\b`)
	urlPattern   = regexp.MustCompile(`https?://[^\s"']+`)
	ipPattern    = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	hexPattern   = regexp.MustCompile(`\b(?:0x)?[0-9a-fA-F]{8,}\b`)
	duration     = regexp.MustCompile(`\b\d+(?:\.\d+)?(?:ns|us|ms|s|m|h)\b`)
	number       = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
	spacePattern = regexp.MustCompile(`\s+`)
)

func Clean(value string) string {
	return spacePattern.ReplaceAllString(strings.TrimSpace(value), " ")
}

// DeriveTemplate keeps the stable shape of a message and strips values that
// usually change between retries or requests.
func DeriveTemplate(message string) string {
	template := Clean(message)
	if template == "" {
		return "<empty message>"
	}
	template = uuidPattern.ReplaceAllString(template, "<uuid>")
	template = timePattern.ReplaceAllString(template, "<time>")
	template = urlPattern.ReplaceAllString(template, "<url>")
	template = ipPattern.ReplaceAllString(template, "<ip>")
	template = hexPattern.ReplaceAllString(template, "<hex>")
	template = duration.ReplaceAllString(template, "<duration>")
	template = number.ReplaceAllString(template, "<n>")
	template = Clean(template)
	if len(template) > 400 {
		template = template[:400]
	}
	return template
}

func CanonicalKey(exceptionType, source, template string) string {
	return strings.ToLower(Clean(exceptionType)) + "\x1f" +
		strings.ToLower(Clean(source)) + "\x1f" + Clean(template)
}

func StableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return prefix + hex.EncodeToString(sum[:8])
}

func GroupID(canonicalKey string) string {
	return StableID("grp_", canonicalKey)
}

func StackSignature(stack string) string {
	lines := strings.Split(stack, "\n")
	kept := make([]string, 0, 6)
	for _, line := range lines {
		line = Clean(line)
		if line == "" || strings.HasPrefix(line, "goroutine ") {
			continue
		}
		line = number.ReplaceAllString(line, "<n>")
		line = hexPattern.ReplaceAllString(line, "<hex>")
		kept = append(kept, line)
		if len(kept) == 6 {
			break
		}
	}
	return strings.Join(kept, "\n")
}

func Fingerprint(explicit, canonicalKey, stack string) string {
	if explicit = Clean(explicit); explicit != "" {
		return explicit
	}
	return StableID("fp_", canonicalKey, StackSignature(stack))
}

func DedupeKey(explicit, timestamp, exceptionType, source, template, message, stack string) string {
	if explicit = Clean(explicit); explicit != "" {
		return "key:" + explicit
	}
	return "auto:" + StableID("", timestamp, exceptionType, source, template, message, stack)
}

func NormalizeLevel(level string) string {
	switch strings.ToLower(Clean(level)) {
	case "fatal", "critical", "panic":
		return "fatal"
	case "warn", "warning":
		return "warning"
	case "info", "debug", "trace":
		return strings.ToLower(Clean(level))
	default:
		return "error"
	}
}

func Classify(event model.Event) model.Classification {
	haystack := strings.ToLower(strings.Join([]string{
		event.ExceptionType, event.Source, event.Template, event.Message, event.StackTrace,
	}, " "))
	category := ""
	evidence := ""
	confidence := 0.72

	switch {
	case contains(haystack, "panic", "nil pointer", "index out of range", "invalid memory address"):
		category, evidence, confidence = "panic", "panic/runtime failure signature", 0.94
	case contains(haystack, "deadline", "timeout", "timed out", "context canceled"):
		category, evidence, confidence = "timeout", "deadline or timeout signature", 0.91
	case contains(haystack, "duplicate key", "deadlock", "sql", "database", "db query", "connection pool"):
		category, evidence, confidence = "database", "database signature", 0.88
	case contains(haystack, "dial tcp", "connection reset", "connection refused", "unavailable", "dns", "network", "broken pipe"):
		category, evidence, confidence = "network", "network failure signature", 0.86
	case contains(haystack, "unauthorized", "forbidden", "jwt", "token", "authentication", "permission denied"):
		category, evidence, confidence = "auth", "authentication/authorization signature", 0.84
	case contains(haystack, "validation", "invalid argument", "required field", "must be", "bad request"):
		category, evidence, confidence = "validation", "request validation signature", 0.82
	case contains(haystack, "out of memory", "no space left", "quota exceeded", "rate limit"):
		category, evidence, confidence = "resource", "resource exhaustion signature", 0.83
	}

	if category == "" {
		category = categoryFromType(event.ExceptionType)
		evidence = "exception type fallback"
		confidence = 0.68
	}
	severity := NormalizeLevel(event.Level)
	if severity == "fatal" {
		confidence = minFloat(confidence+0.04, 0.99)
	}
	title := Clean(event.Template)
	if len(title) > 110 {
		title = title[:110]
	}
	if title == "" {
		title = Clean(event.ExceptionType) + " in " + Clean(event.Source)
	}
	return model.Classification{
		Category:   category,
		Severity:   severity,
		Title:      title,
		Evidence:   evidence,
		Confidence: confidence,
		Generator:  "local-mock-v1",
	}
}

func categoryFromType(exceptionType string) string {
	t := strings.ToLower(exceptionType)
	switch {
	case strings.Contains(t, "timeout"), strings.Contains(t, "deadline"):
		return "timeout"
	case strings.Contains(t, "sql"), strings.Contains(t, "database"):
		return "database"
	case strings.Contains(t, "network"), strings.Contains(t, "connection"):
		return "network"
	case strings.Contains(t, "auth"), strings.Contains(t, "permission"):
		return "auth"
	case strings.Contains(t, "validation"), strings.Contains(t, "argument"):
		return "validation"
	case strings.Contains(t, "panic"), strings.Contains(t, "runtime"):
		return "panic"
	default:
		return "application"
	}
}

func contains(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			return true
		}
	}
	return false
}

func Summarize(exceptionType, source, template string) string {
	return fmt.Sprintf("%s in %s: %s", Clean(exceptionType), Clean(source), Clean(template))
}

// Representative chooses one event deterministically. Prefer a complete
// stack trace and a readable message, then the earliest occurrence.
func Representative(events []model.Event) model.Representative {
	if len(events) == 0 {
		return model.Representative{Reason: "no events"}
	}
	candidates := append([]model.Event(nil), events...)
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := representativeScore(candidates[i]), representativeScore(candidates[j])
		if left != right {
			return left > right
		}
		return candidates[i].Timestamp.Before(candidates[j].Timestamp)
	})
	chosen := candidates[0]
	reason := "earliest complete event"
	if len(chosen.StackTrace) > 0 {
		reason = "complete stack trace, local-mock representative"
	}
	return model.Representative{
		EventID:    chosen.ID,
		Timestamp:  chosen.Timestamp,
		Level:      chosen.Level,
		Message:    chosen.Message,
		StackTrace: chosen.StackTrace,
		Reason:     reason,
	}
}

func representativeScore(event model.Event) int {
	score := 0
	switch NormalizeLevel(event.Level) {
	case "fatal":
		score += 5
	case "error":
		score += 3
	case "warning":
		score += 1
	}
	if len(event.StackTrace) > 0 {
		score += 4
	}
	messageLength := len(event.Message)
	if messageLength >= 40 && messageLength <= 400 {
		score += 2
	}
	if event.Message != "" {
		score++
	}
	return score
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

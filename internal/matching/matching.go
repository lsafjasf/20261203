package matching

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"

	"defectreview/internal/model"
)

var subjectPrefixes = []string{
	"re:", "fw:", "fwd:", "回复:", "答复:", "转发:",
	"bug:", "bug：", "缺陷:", "缺陷：", "问题:", "问题：",
}

// Normalize strips mail prefixes, punctuation and spacing so that equivalent
// subjects and descriptions produce the same comparison form.
func Normalize(input string) string {
	text := strings.ToLower(strings.TrimSpace(input))
	for {
		changed := false
		for _, prefix := range subjectPrefixes {
			if strings.HasPrefix(text, prefix) {
				text = strings.TrimSpace(strings.TrimPrefix(text, prefix))
				changed = true
			}
		}
		if strings.HasPrefix(text, "[") {
			if end := strings.IndexByte(text, ']'); end > 0 && end < 20 {
				text = strings.TrimSpace(text[end+1:])
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	var b strings.Builder
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Key is the server-computed duplicate matching key. The title is the primary
// signal; the description is only used when an email has no usable subject.
func Key(title, description string) (key string, basis string) {
	normalized := Normalize(title)
	basis = "title"
	if normalized == "" {
		runes := []rune(Normalize(description))
		if len(runes) > 60 {
			runes = runes[:60]
		}
		normalized = string(runes)
		basis = "description"
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:]), basis
}

func grams(input string) map[string]struct{} {
	runes := []rune(Normalize(input))
	out := make(map[string]struct{})
	if len(runes) == 0 {
		return out
	}
	if len(runes) == 1 {
		out[string(runes[0])] = struct{}{}
		return out
	}
	for i := 0; i < len(runes)-1; i++ {
		out[string(runes[i:i+2])] = struct{}{}
	}
	return out
}

func jaccard(a, b map[string]struct{}) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	inter := 0
	for item := range a {
		if _, ok := b[item]; ok {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func Similarity(leftTitle, leftDescription, rightTitle, rightDescription string) float64 {
	titleScore := jaccard(grams(leftTitle), grams(rightTitle))
	descScore := jaccard(grams(leftDescription), grams(rightDescription))
	combined := 0.6*titleScore + 0.4*descScore
	if titleScore > combined {
		combined = titleScore * 0.95
	}
	if descScore > combined {
		descScore = descScore * 0.9
		if descScore > combined {
			combined = descScore
		}
	}
	return combined
}

type Candidate struct {
	ReportID string  `json:"reportId"`
	Title    string  `json:"title"`
	MatchKey string  `json:"matchKey"`
	Score    float64 `json:"score"`
	ExactKey bool    `json:"exactKey"`
}

func Candidates(reports []*model.Report, title, description string, limit int) []Candidate {
	key, _ := Key(title, description)
	out := make([]Candidate, 0)
	for _, report := range reports {
		if report.ActiveSources() == 0 {
			continue
		}
		score := Similarity(title, description, report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
		exact := report.MatchKey == key
		if !exact && score < 0.45 {
			continue
		}
		out = append(out, Candidate{
			ReportID: report.ID,
			Title:    report.FieldValue(model.FieldTitle),
			MatchKey: report.MatchKey,
			Score:    score,
			ExactKey: exact,
		})
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if out[j].Score > out[j-1].Score || (out[j].Score == out[j-1].Score && out[j].ExactKey && !out[j-1].ExactKey) {
				out[j], out[j-1] = out[j-1], out[j]
				continue
			}
			break
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func FindDuplicate(reports []*model.Report, title, description string) (*model.Report, float64, string) {
	key, _ := Key(title, description)
	for _, report := range reports {
		if report.ActiveSources() > 0 && report.MatchKey == key {
			return report, 1, "match_key"
		}
	}
	var best *model.Report
	bestScore := 0.0
	for _, report := range reports {
		if report.ActiveSources() == 0 {
			continue
		}
		score := Similarity(title, description, report.FieldValue(model.FieldTitle), report.FieldValue(model.FieldDescription))
		if score > bestScore {
			best, bestScore = report, score
		}
	}
	if best != nil && bestScore >= 0.72 {
		return best, bestScore, "similarity"
	}
	return nil, 0, ""
}

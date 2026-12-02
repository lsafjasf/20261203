package normalize

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"specdiff/internal/model"
)

type Result struct {
	Value    string
	Warnings []string
}

var firstNumber = regexp.MustCompile(`[-+]?(?:\d+(?:\.\d*)?|\.\d+)`)

// Field applies the normalization rule declared by the selected spec version.
func Field(def model.FieldDef, raw string) Result {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\u00a0", " "))
	if raw == "" {
		return Result{}
	}

	switch def.Type {
	case "number", "integer":
		return normalizeNumber(def, raw)
	case "boolean":
		return normalizeBoolean(def, raw)
	default:
		return Result{Value: normalizeText(def, raw)}
	}
}

func normalizeNumber(def model.FieldDef, raw string) Result {
	cleaned := strings.ReplaceAll(raw, ",", "")
	cleaned = strings.ReplaceAll(cleaned, "\u3000", "")
	match := firstNumber.FindString(cleaned)
	if match == "" {
		return Result{
			Value:    normalizeText(def, raw),
			Warnings: []string{"未识别到数字，已按文本比较"},
		}
	}

	number, err := strconv.ParseFloat(match, 64)
	if err != nil {
		return Result{
			Value:    normalizeText(def, raw),
			Warnings: []string{"数字解析失败，已按文本比较"},
		}
	}
	if def.Type == "integer" {
		rounded := math.Round(number)
		result := Result{Value: strconv.FormatFloat(rounded, 'f', 0, 64)}
		if rounded != number {
			result.Warnings = append(result.Warnings, "字段要求整数，已四舍五入")
		}
		return result
	}
	return Result{Value: strconv.FormatFloat(number, 'f', -1, 64)}
}

func normalizeBoolean(def model.FieldDef, raw string) Result {
	value := strings.ToLower(normalizeText(model.FieldDef{Normalize: "compact"}, raw))
	switch value {
	case "true", "yes", "y", "1", "是", "支持", "有":
		return Result{Value: "true"}
	case "false", "no", "n", "0", "否", "不支持", "无":
		return Result{Value: "false"}
	default:
		return Result{Value: value, Warnings: []string{"布尔值无法识别，已保留归一文本"}}
	}
}

func normalizeText(def model.FieldDef, raw string) string {
	value := strings.Join(strings.Fields(raw), " ")
	rule := strings.ToLower(strings.TrimSpace(def.Normalize))
	if rule == "compact" {
		value = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, value)
	}
	switch rule {
	case "upper":
		value = strings.ToUpper(value)
	case "lower":
		value = strings.ToLower(value)
	}
	return value
}

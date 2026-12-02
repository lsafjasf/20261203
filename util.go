package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maskedValue = "••••••••"

var emailExpr = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func nowUTC() time.Time {
	return time.Now().UTC().Truncate(time.Second)
}

func normalizeActor(actor string) string {
	actor = strings.TrimSpace(actor)
	actor = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, actor)
	if actor == "" {
		return "匿名编辑者"
	}
	if utf8.RuneCountInString(actor) > 40 {
		runes := []rune(actor)
		return string(runes[:40])
	}
	return actor
}

func normalizeValue(field FieldSchema, raw any) (any, error) {
	switch field.Type {
	case "checkbox":
		switch value := raw.(type) {
		case bool:
			return value, nil
		case nil:
			return false, nil
		case string:
			if value == "" || value == "false" || value == "off" {
				return false, nil
			}
			if value == "true" || value == "on" {
				return true, nil
			}
		}
		return nil, fmt.Errorf("%s 必须为布尔值", field.Label)
	case "number":
		if raw == nil || raw == "" {
			return nil, nil
		}
		var number float64
		switch value := raw.(type) {
		case float64:
			number = value
		case float32:
			number = float64(value)
		case int:
			number = float64(value)
		case int64:
			number = float64(value)
		case json.Number:
			parsed, err := strconv.ParseFloat(string(value), 64)
			if err != nil {
				return nil, fmt.Errorf("%s 必须是数字", field.Label)
			}
			number = parsed
		case string:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return nil, fmt.Errorf("%s 必须是数字", field.Label)
			}
			number = parsed
		default:
			return nil, fmt.Errorf("%s 必须是数字", field.Label)
		}
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("%s 必须是有限数字", field.Label)
		}
		if number < 0 {
			return nil, fmt.Errorf("%s 不能为负数", field.Label)
		}
		return number, nil
	default:
		var text string
		switch value := raw.(type) {
		case nil:
			text = ""
		case string:
			text = value
		case float64:
			text = strconv.FormatFloat(value, 'f', -1, 64)
		default:
			return nil, fmt.Errorf("%s 必须是文本", field.Label)
		}
		text = strings.TrimSpace(text)
		if field.Type == "email" && text != "" && !emailExpr.MatchString(text) {
			return nil, fmt.Errorf("%s 格式不正确", field.Label)
		}
		if field.Type == "date" && text != "" {
			if _, err := time.Parse("2006-01-02", text); err != nil {
				return nil, fmt.Errorf("%s 必须是 YYYY-MM-DD", field.Label)
			}
		}
		if field.Type == "select" && text != "" {
			valid := false
			for _, option := range field.Options {
				if option.Value == text {
					valid = true
					break
				}
			}
			if !valid {
				return nil, fmt.Errorf("%s 的选项无效", field.Label)
			}
		}
		if utf8.RuneCountInString(text) > 2000 {
			return nil, fmt.Errorf("%s 过长", field.Label)
		}
		return text, nil
	}
}

func isEmptyValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case bool:
		return !typed
	case float64:
		return false
	}
	return false
}

func requiredEmpty(field FieldSchema, state *FieldState) bool {
	if !field.Required {
		return false
	}
	if state == nil {
		return true
	}
	return isEmptyValue(state.Value)
}

func cloneFields(fields map[string]*FieldState) map[string]*FieldState {
	cloned := make(map[string]*FieldState, len(fields))
	for key, state := range fields {
		if state == nil {
			continue
		}
		copy := *state
		cloned[key] = &copy
	}
	return cloned
}

func maskedDisplay(field FieldSchema, value any) any {
	if !field.Sensitive {
		return value
	}
	if isEmptyValue(value) {
		return value
	}
	return maskedValue
}

func idempotentID(parts ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:16])
}

func randomID(prefix string) string {
	buffer := make([]byte, 12)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s%s", prefix, strconv.FormatInt(time.Now().UnixNano(), 16))
	}
	return prefix + hex.EncodeToString(buffer)
}

func newFieldState(value any, actor string, at time.Time) *FieldState {
	state := &FieldState{Value: value, Revision: 0, UpdatedAt: &at, UpdatedBy: actor}
	return state
}

func parseVersion(value string) (int64, error) {
	version, err := strconv.ParseInt(value, 10, 64)
	if err != nil || version < 0 {
		return 0, errors.New("invalid version")
	}
	return version, nil
}

package mask

import (
	"strings"

	"github.com/lsafjasf/auditserver/internal/domain"
)

// FieldMeta 描述字段标签与隐私级别。
type FieldMeta struct {
	Label   string
	Privacy domain.Privacy
}

var fieldMeta = map[string]FieldMeta{
	"name":            {"姓名", domain.PrivacyPublic},
	"phone":           {"手机号", domain.PrivacySensitive},
	"id_card":         {"身份证号", domain.PrivacySensitive},
	"email":           {"邮箱", domain.PrivacyInternal},
	"company":         {"单位", domain.PrivacyPublic},
	"activity_level":  {"活动级别", domain.PrivacyPublic},
	"emergency_phone": {"紧急联系电话", domain.PrivacySensitive},
	"address":         {"联系地址", domain.PrivacyInternal},
	"dietary":         {"饮食备注", domain.PrivacyPublic},
}

// Meta 返回字段元数据，未知字段按内部字段处理。
func Meta(key string) FieldMeta {
	if m, ok := fieldMeta[key]; ok {
		return m
	}
	return FieldMeta{Label: key, Privacy: domain.PrivacyInternal}
}

// CanSee 判断角色是否可见某隐私级别的字段明文。
// admin 可见全部；reviewer 可见 public/internal；applicant 仅可见 public。
func CanSee(role string, privacy domain.Privacy) bool {
	switch role {
	case "admin":
		return true
	case "reviewer":
		return privacy != domain.PrivacySensitive
	case "applicant":
		return privacy == domain.PrivacyPublic
	default:
		return false
	}
}

// MaskValue 按字段类型对值进行脱敏。
func MaskValue(key, value string) string {
	if value == "" {
		return value
	}
	switch key {
	case "phone", "emergency_phone":
		return maskMiddle(value, 3, 4)
	case "id_card":
		return maskMiddle(value, 4, 2)
	case "email":
		at := strings.Index(value, "@")
		if at <= 0 {
			return maskMiddle(value, 1, 0)
		}
		return value[:1] + strings.Repeat("*", maxInt(at-1, 1)) + value[at:]
	case "address":
		runes := []rune(value)
		if len(runes) <= 6 {
			return string(runes[:2]) + "***"
		}
		return string(runes[:6]) + "***"
	default:
		return maskMiddle(value, 1, 0)
	}
}

func maskMiddle(value string, keepHead, keepTail int) string {
	runes := []rune(value)
	n := len(runes)
	if n <= keepHead+keepTail {
		return strings.Repeat("*", n)
	}
	return string(runes[:keepHead]) +
		strings.Repeat("*", n-keepHead-keepTail) +
		string(runes[n-keepTail:])
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// MaskField 按角色处理字段值；不可见时整体替换为脱敏占位。
func MaskField(role, key, value string) string {
	meta := Meta(key)
	if CanSee(role, meta.Privacy) {
		return value
	}
	return MaskValue(key, value)
}

// MaskApplication 返回脱敏后的字段副本，不修改原对象。
func MaskApplication(role string, app domain.MergedApplication) domain.MergedApplication {
	out := app
	out.Fields = make([]domain.FieldState, len(app.Fields))
	for i, f := range app.Fields {
		masked := f
		masked.Value = MaskField(role, f.Key, f.Value)
		masked.Values = make([]string, len(f.Values))
		for j, v := range f.Values {
			masked.Values[j] = MaskField(role, f.Key, v)
		}
		if f.SourceSubmissions != nil {
			masked.SourceSubmissions = make(map[string]string, len(f.SourceSubmissions))
			for v, sub := range f.SourceSubmissions {
				masked.SourceSubmissions[MaskField(role, f.Key, v)] = sub
			}
		}
		out.Fields[i] = masked
	}
	return out
}

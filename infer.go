package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// lowConfidenceThreshold 低于该置信度的语义由本地 mock 标记为低置信。
const lowConfidenceThreshold = 0.6

var dateLayouts = []string{
	"2006-01-02", "2006/01/02", "2006-01-02 15:04:05",
	"2006/01/02 15:04:05", time.RFC3339, "20060102",
}

var (
	reEmail    = regexp.MustCompile(`^[\w.+-]+@[\w-]+\.[\w.]+$`)
	rePhoneCN  = regexp.MustCompile(`^1[3-9]\d{9}$`)
	reIDCardCN = regexp.MustCompile(`^\d{17}[\dXx]$`)
	reBankCard = regexp.MustCompile(`^\d{16,19}$`)
)

// headerUnitHints 从表头命名中识别单位。
var headerUnitHints = []struct {
	pattern string
	unit    string
}{
	{`_kg|（kg）|\(kg\)|千克|公斤`, "kg"},
	{`_g\b|（g）|\(g\)`, "g"},
	{`_ms|毫秒`, "ms"},
	{`_s\b|秒`, "s"},
	{`_cny|_rmb|元|¥|￥`, "CNY"},
	{`_usd|美元|\$`, "USD"},
	{`_pct|_percent|百分比|％|%`, "%"},
	{`_km|公里|千米`, "km"},
	{`_cm|厘米`, "cm"},
	{`_m\b|米`, "m"},
	{`_count|_cnt|数量|次数`, "count"},
}

// mockLexicon 本地 mock 语义词典：模拟外部语义服务的判定结果。
var mockLexicon = map[string]string{
	"email": "email", "邮箱": "email", "邮件": "email",
	"phone": "phone", "mobile": "phone", "手机": "phone", "电话": "phone",
	"idcard": "idcard", "id_card": "idcard", "身份证": "idcard",
	"bankcard": "bankcard", "bank_card": "bankcard", "银行卡": "bankcard",
	"name": "name", "姓名": "name", "用户名": "name",
	"address": "address", "addr": "address", "地址": "address",
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// inferType 依据样例值推断类型，返回类型与置信度（匹配值占比）。
func inferType(values []string) (string, float64) {
	vals := nonEmpty(values)
	if len(vals) == 0 {
		return "string", 0.3
	}
	type check struct {
		name string
		ok   func(string) bool
	}
	checks := []check{
		{"bool", func(v string) bool {
			switch strings.ToLower(v) {
			case "true", "false", "yes", "no":
				return true
			}
			return false
		}},
		{"int", func(v string) bool {
			_, err := strconv.ParseInt(v, 10, 64)
			return err == nil
		}},
		{"date", func(v string) bool {
			for _, l := range dateLayouts {
				if _, err := time.Parse(l, v); err == nil {
					return true
				}
			}
			return false
		}},
		{"float", func(v string) bool {
			v = strings.TrimSuffix(strings.TrimLeft(v, "¥￥$"), "%")
			_, err := strconv.ParseFloat(v, 64)
			return err == nil
		}},
	}
	best, bestScore := "string", 0.0
	for _, c := range checks {
		hit := 0
		for _, v := range vals {
			if c.ok(v) {
				hit++
			}
		}
		score := float64(hit) / float64(len(vals))
		if score > bestScore {
			best, bestScore = c.name, score
		}
	}
	if bestScore < 1 {
		// string 是兜底类型：其他类型匹配越少，string 置信度越高
		if conf := 1 - bestScore; conf > 0.5 {
			return "string", conf
		}
		return "string", 0.5
	}
	return best, bestScore
}

// inferUnit 结合表头命名与样例值后缀识别单位。
func inferUnit(header string, values []string) (string, float64) {
	lower := strings.ToLower(header)
	for _, h := range headerUnitHints {
		if regexp.MustCompile(h.pattern).MatchString(lower) {
			return h.unit, 0.9
		}
	}
	vals := nonEmpty(values)
	if len(vals) == 0 {
		return "", 0
	}
	suffixes := []struct{ re, unit string }{
		{`%$`, "%"}, {`kg$`, "kg"}, {`ms$`, "ms"}, {`km$`, "km"},
		{`^[¥￥]`, "CNY"}, {`^\$`, "USD"}, {`元$`, "CNY"},
	}
	for _, sf := range suffixes {
		re := regexp.MustCompile(sf.re)
		hit := 0
		for _, v := range vals {
			if re.MatchString(v) {
				hit++
			}
		}
		if score := float64(hit) / float64(len(vals)); score >= 0.5 {
			return sf.unit, score
		}
	}
	return "", 0
}

// inferPrimaryKey 依据唯一性与命名识别主键。
func inferPrimaryKey(header string, values []string) (bool, float64) {
	vals := nonEmpty(values)
	if len(vals) == 0 {
		return false, 0
	}
	seen := map[string]bool{}
	for _, v := range vals {
		if seen[v] {
			return false, 0.9
		}
		seen[v] = true
	}
	lower := strings.ToLower(header)
	if lower == "id" || strings.HasSuffix(lower, "_id") || strings.HasSuffix(lower, "id") ||
		strings.Contains(header, "编号") || strings.Contains(header, "主键") {
		return true, 0.95
	}
	// 仅唯一但无命名提示：小样本下证据不足，不给主键结论
	return true, 0.5
}

// mockTagSensitivity 本地 mock 语义标记：先值正则，再词典，最后弱命名提示。
// 返回敏感语义、置信度；低置信结果由 mock 标记。
func mockTagSensitivity(header string, values []string) (string, float64) {
	vals := nonEmpty(values)
	if len(vals) > 0 {
		type rule struct {
			re   *regexp.Regexp
			kind string
		}
		rules := []rule{
			{reEmail, "email"}, {rePhoneCN, "phone"},
			{reIDCardCN, "idcard"}, {reBankCard, "bankcard"},
		}
		for _, r := range rules {
			hit := 0
			for _, v := range vals {
				if r.re.MatchString(v) {
					hit++
				}
			}
			if score := float64(hit) / float64(len(vals)); score >= 0.6 {
				return r.kind, score
			}
		}
	}
	lower := strings.ToLower(header)
	for kw, kind := range mockLexicon {
		if strings.Contains(lower, strings.ToLower(kw)) || strings.Contains(header, kw) {
			return kind, 0.75
		}
	}
	return "", 0
}

// InferField 对单个字段做完整自动推断。
func InferField(header string, values []string) Field {
	typ, typeConf := inferType(values)
	unit, unitConf := inferUnit(header, values)
	pk, pkConf := inferPrimaryKey(header, values)
	sens, sensConf := mockTagSensitivity(header, values)

	// 标识类敏感字段（手机号/证件号等）即使全数字也应按字符串处理
	switch sens {
	case "phone", "idcard", "bankcard", "email":
		typ = "string"
	}
	conf := typeConf
	if sens != "" {
		conf = (typeConf + sensConf) / 2
	}
	f := Field{
		Name:         header,
		Type:         typ,
		Unit:         unit,
		IsPrimaryKey: pk && pkConf >= lowConfidenceThreshold,
		Sensitivity:  sens,
		Confidence:   round2(conf),
		Source:       "auto",
	}
	// 低置信语义由本地 mock 标记
	if conf < lowConfidenceThreshold || (sens != "" && sensConf < lowConfidenceThreshold) {
		f.LowConfidence = true
		f.Source = "mock"
	}
	_ = unitConf
	return f
}

func round2(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}

// InferDataset 对整份 CSV 采样做批量推断。
func InferDataset(header []string, samples [][]string) []Field {
	fields := make([]Field, 0, len(header))
	for i, h := range header {
		var col []string
		for _, row := range samples {
			if i < len(row) {
				col = append(col, row[i])
			}
		}
		fields = append(fields, InferField(h, col))
	}
	return fields
}

package ledger

import "strings"

// MockProvider 是本地确定性 mock：许可证异常规则、兼容建议与升级目标目录
// 全部内置，不访问网络。真实环境可替换为实现相同方法的远程客户端。
type MockProvider struct {
	anomalies      []LicenseAnomaly
	upgradeOptions map[string][]UpgradeOption
}

// NewMock 构造内置 mock 数据。
func NewMock() *MockProvider {
	return &MockProvider{
		anomalies:      defaultAnomalyCatalog(),
		upgradeOptions: defaultUpgradeCatalog(),
	}
}

// AnomalyCatalog 返回 mock 维护的全部许可证异常规则/夹具。
func (m *MockProvider) AnomalyCatalog() []LicenseAnomaly {
	out := make([]LicenseAnomaly, len(m.anomalies))
	copy(out, m.anomalies)
	return out
}

// UpgradeOptions 返回某依赖在本地 mock 注册表中的可升级版本。
func (m *MockProvider) UpgradeOptions(depName string) []UpgradeOption {
	if opts, ok := m.upgradeOptions[depName]; ok {
		out := make([]UpgradeOption, len(opts))
		copy(out, opts)
		return out
	}
	return nil
}

// MatchAnomalies 根据应用分发形态与依赖许可证，命中适用的许可证异常。
func (m *MockProvider) MatchAnomalies(app App, dep Dependency) []LicenseAnomaly {
	var hits []LicenseAnomaly
	spdx := ""
	if dep.License != nil {
		spdx = strings.ToUpper(strings.TrimSpace(dep.License.SPDX))
	}
	for _, a := range m.anomalies {
		if a.DepName != "" && a.DepName != dep.Name {
			continue
		}
		if a.LicenseSPDX != "" && !licenseMatch(a.LicenseSPDX, spdx) {
			continue
		}
		if !distributionAllowed(a.Distributions, app.Distribution) {
			continue
		}
		hit := a
		hit.AppID = app.ID
		hit.DepName = dep.Name
		hit.LicenseSPDX = spdx
		hits = append(hits, hit)
	}
	return hits
}

// CompatSuggestions 返回升级前后的兼容建议（来自本地 mock）。
func (m *MockProvider) CompatSuggestions(depName, fromVersion, toVersion string) []Suggestion {
	if opts := m.UpgradeOptions(depName); len(opts) > 0 {
		for _, o := range opts {
			if o.Version == toVersion {
				out := make([]Suggestion, len(o.Suggestions))
				copy(out, o.Suggestions)
				return out
			}
		}
	}
	return []Suggestion{{
		Code:   "MOCK-COMPAT-GENERIC",
		Level:  "info",
		Title:  "本地 mock 未收录该版本的兼容说明",
		Detail: "请在升级前于预发环境运行回归测试，并核对上游 changelog。",
	}}
}

// SuggestionsForRow 返回某清单行的许可证兼容建议（异常处置建议 + mock 通用建议）。
func (m *MockProvider) SuggestionsForRow(app App, dep Dependency, anomalies []LicenseAnomaly) []Suggestion {
	var out []Suggestion
	for _, a := range anomalies {
		out = append(out, Suggestion{
			Code:   "LIC-" + a.Code,
			Level:  severityLevel(a.Severity),
			Title:  a.Title + "处置建议",
			Detail: a.Detail,
			Action: a.Advice,
		})
	}
	if dep.License != nil && isCopyleft(dep.License.SPDX) {
		out = append(out, Suggestion{
			Code:   "MOCK-LICENSE-REPLACEMENT",
			Level:  "warning",
			Title:  "建议评估宽松许可证替代库",
			Detail: "本地 mock 维护了常见 copyleft 依赖的替代清单。",
			Action: "联系合规负责人确认分发方式，或迁移到 MIT/Apache-2.0 替代实现。",
		})
	}
	return out
}

func severityLevel(sev string) string {
	switch sev {
	case "high", "critical":
		return "critical"
	case "medium":
		return "warning"
	default:
		return "info"
	}
}

// licenseMatch 支持前缀匹配，如 GPL-3.0 命中 GPL-3.0-or-later。
func licenseMatch(pattern, actual string) bool {
	if pattern == actual {
		return true
	}
	p := strings.TrimSuffix(strings.ToUpper(pattern), "-OR-LATER")
	a := strings.TrimSuffix(actual, "-OR-LATER")
	return strings.HasPrefix(a, p) || strings.HasPrefix(p, a)
}

func isCopyleft(spdx string) bool {
	s := strings.ToUpper(spdx)
	return strings.HasPrefix(s, "GPL") || strings.HasPrefix(s, "AGPL") ||
		strings.HasPrefix(s, "LGPL") || strings.Contains(s, "SSPL")
}

// distributionAllowed 判断应用分发形态是否在异常的适用范围内；空列表表示全部命中。
func distributionAllowed(allowed []string, distribution string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, d := range allowed {
		if strings.EqualFold(strings.TrimSpace(d), distribution) {
			return true
		}
	}
	return false
}

func defaultAnomalyCatalog() []LicenseAnomaly {
	return []LicenseAnomaly{
		{
			Code:          "COPYLEFT-COMMERCIAL-GPL3",
			Title:         "GPL-3.0 强Copyleft 与商业分发冲突",
			Severity:      "high",
			Rule:          "distribution=commercial",
			Distributions: []string{"commercial"},
			LicenseSPDX:   "GPL-3.0",
			Detail:        "商业闭源分发引入 GPL-3.0 依赖会触发衍生作品开源义务，当前应用分发形态为 commercial。",
			Advice:        "替换为 MIT 许可的 github.com/acme/perm-widget@v1.0.2，或取得法务书面豁免。",
		},
		{
			Code:          "COPYLEFT-INTERNAL-GPL3",
			Title:         "GPL-3.0 依赖用于内部系统需评估合规边界",
			Severity:      "medium",
			Rule:          "distribution=internal",
			Distributions: []string{"internal"},
			LicenseSPDX:   "GPL-3.0",
			Detail:        "内部使用不分发时义务较轻，但若对外提供服务或交付客户，仍可能触发 GPL 条款。",
			Advice:        "登记使用场景并在版本升级时复核；长期建议迁移到宽松许可替代库。",
		},
		{
			Code:          "AGPL-NETWORK-COPYLEFT",
			Title:         "AGPL-3.0 网络Copyleft 影响 SaaS/管道服务",
			Severity:      "high",
			Rule:          "distribution in [commercial, internal]",
			Distributions: []string{"commercial", "internal"},
			LicenseSPDX:   "AGPL-3.0",
			Detail:        "AGPL-3.0 规定通过网络与用户交互也需提供对应源码，数据管道若暴露 worker API 即适用。",
			Advice:        "替换为 Apache-2.0 的 github.com/acme/perm-queue@v2.0.0，或隔离为独立进程并经法务评估。",
		},
		{
			Code:        "SSPL-NON-OSI",
			Title:       "SSPL-1.0 非 OSI 认可许可证且有服务化条件",
			Severity:    "high",
			Rule:        "",
			LicenseSPDX: "SSPL-1.0",
			Detail:      "SSPL 要求提供整个服务栈源码，主流合规清单通常将其列为受限许可证。",
			Advice:      "更换为 Apache-2.0/MIT 等价组件，或申请商业许可。",
		},
		{
			Code:     "LICENSE-TEXT-MISMATCH",
			Title:    "许可证声明与快照文本不一致",
			Severity: "medium",
			Rule:     "",
			DepName:  "github.com/acme/legacy-license-lib",
			Detail:   "导入清单声明 GPL-2.0，但许可证快照文本哈希与标准 GPL-2.0 模板不一致，疑似自定义附加条款。",
			Advice:   "人工核对仓库 LICENSE 文件与清单声明，修正后重新导入许可证快照。",
		},
	}
}

func defaultUpgradeCatalog() map[string][]UpgradeOption {
	return map[string][]UpgradeOption{
		"github.com/acme/jsoncodec": {
			{
				Version:    "v1.2.0",
				License:    &License{SPDX: "Apache-2.0", Name: "Apache License 2.0", Version: "2.0"},
				ReleasedAt: "2025-11-28",
				Notes:      "修复 CVE-2025-10086 深层嵌套解析 DoS；默认关闭宽松数字解析。",
				Suggestions: []Suggestion{
					{
						Code:   "COMPAT-JSONCODEC-12-STRICT",
						Level:  "warning",
						Title:  "v1.2 默认启用严格数字解析",
						Detail: "超过 int64 的数字字面量默认返回错误；旧代码若依赖 float64 隐式转换需显式启用 UseFloat64。",
						Action: "升级后运行金额/报表相关测试，并按需配置 jsoncodec.UseInt64(true)。",
					},
					{
						Code:   "SEC-FIX-CVE-2025-10086",
						Level:  "critical",
						Title:  "包含安全修复 CVE-2025-10086",
						Detail: "该版本修复嵌套深度限制缺失导致的拒绝服务问题，建议尽快升级。",
						Action: "升级后 historical_risks 中对应 open 风险将不再命中当前版本。",
					},
				},
			},
			{
				Version:    "v1.3.1",
				License:    &License{SPDX: "Apache-2.0", Name: "Apache License 2.0", Version: "2.0"},
				ReleasedAt: "2026-01-15",
				Notes:      "性能改进与 Go 1.24 泛型 API 补充。",
				Suggestions: []Suggestion{
					{Code: "COMPAT-JSONCODEC-13", Level: "info", Title: "可选升级到 v1.3.x", Detail: "API 向后兼容，建议先升级到 v1.2.0 验证安全修复后再跟进。"},
				},
			},
		},
		"github.com/acme/authx": {
			{
				Version:    "v1.0.0",
				License:    &License{SPDX: "MIT", Name: "MIT License", Version: "1.0"},
				ReleasedAt: "2026-02-10",
				Notes:      "首个稳定版，补齐 LICENSE 与第三方声明。",
				Suggestions: []Suggestion{
					{
						Code:   "COMPAT-AUTHX-1-BREAK",
						Level:  "warning",
						Title:  "v1.0 有破坏性 API 调整",
						Detail: "令牌校验接口由 Validate 更名为 VerifyToken，刷新策略默认改为旋转刷新令牌。",
						Action: "按迁移指南替换调用点并回归登录/刷新链路；升级后缺失许可证状态变为通过。",
					},
				},
			},
		},
		"github.com/acme/gpl-widget": {
			{
				Version:    "v1.3.0",
				License:    &License{SPDX: "GPL-3.0", Name: "GNU General Public License v3.0", Version: "3.0"},
				ReleasedAt: "2025-12-01",
				Notes:      "缺陷修复版本，许可证仍为 GPL-3.0。",
				Suggestions: []Suggestion{
					{
						Code:   "LIC-GPL-STILL-COPYLEFT",
						Level:  "critical",
						Title:  "升级不会消除 Copyleft 异常",
						Detail: "v1.3.0 仍为 GPL-3.0，商业应用的许可证异常与兼容建议保持不变。",
						Action: "若要消除异常，请改用 github.com/acme/perm-widget@v1.0.2（MIT）。",
					},
				},
			},
		},
		"github.com/acme/legacy-crypto": {
			{
				Version:    "v0.4.2",
				License:    &License{SPDX: "Apache-2.0", Name: "Apache License 2.0", Version: "2.0"},
				ReleasedAt: "2025-09-02",
				Notes:      "移除旧 TLS 配置，默认使用安全密码套件。",
				Suggestions: []Suggestion{
					{Code: "COMPAT-CRYPTO-04", Level: "warning", Title: "默认密码套件变更", Detail: "不再支持 TLS 1.1 与 CBC 套件，旧客户端需升级。", Action: "确认下游客户端 TLS 版本后再升级。"},
				},
			},
		},
	}
}

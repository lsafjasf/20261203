package diag

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type AnalysisInput struct {
	Case        *Case
	Code        CodeVersion
	GeneratedAt time.Time
}

type Analyzer interface {
	Analyze(input AnalysisInput) Analysis
}

type LocalMock struct{}

type mockPattern struct {
	keywords    []string
	cause       string
	confidence  float64
	suggestions []Suggestion
}

var mockPatterns = []mockPattern{
	{
		keywords:   []string{"context deadline exceeded", "i/o timeout", "timed out", "deadline"},
		cause:      "下游依赖未在超时预算内响应，或重试链路耗尽了上下文时间。",
		confidence: 0.78,
		suggestions: []Suggestion{
			{ID: "check-dependency-latency", Priority: "high", Action: "测量依赖调用的 P95/P99 延迟，并确认超时发生在客户端还是服务端。", Rationale: "超时类错误需要先定位延迟来源，避免只调大超时掩盖问题。"},
			{ID: "adjust-timeout-budget", Priority: "medium", Action: "按链路总预算重新分配超时，并保留每次重试的独立上下文。", Rationale: "局部超时相加可能超过整体预算，导致后续重试必然失败。"},
		},
	},
	{
		keywords:   []string{"connection refused", "no such host", "dial tcp", "connection reset", "broken pipe"},
		cause:      "目标依赖不可达、地址配置错误，或网络策略阻断了连接。",
		confidence: 0.74,
		suggestions: []Suggestion{
			{ID: "verify-endpoint", Priority: "high", Action: "核对各环境的目标地址、端口和 TLS 配置，并从失败环境直接发起探测。", Rationale: "连接类错误常由环境间配置漂移造成，需要逐环境验证。"},
			{ID: "check-network-policy", Priority: "medium", Action: "检查 DNS、防火墙、代理和连接池状态，确认是否存在间歇性阻断。", Rationale: "若部分重试成功，网络路径或连接池状态可能参与偶发失败。"},
		},
	},
	{
		keywords:   []string{"nil pointer", "invalid memory address", "index out of range"},
		cause:      "失败的栈顶路径未处理空值或越界输入，破坏了核心不变量。",
		confidence: 0.8,
		suggestions: []Suggestion{
			{ID: "add-nil-guard", Priority: "high", Action: "在栈顶调用前补充输入校验和空值保护，并添加对应边界测试。", Rationale: "空指针和越界通常可由最小输入稳定复现。"},
			{ID: "reproduce-input", Priority: "medium", Action: "保留触发请求或输入快照，在本地用同一代码版本重放。", Rationale: "复现证据能区分输入问题与共享状态问题。"},
		},
	},
	{
		keywords:   []string{"unexpected eof", "io.eof", "short read", "partial write"},
		cause:      "响应或写入在中途结束，可能是连接中断、序列化失败或存储未原子提交。",
		confidence: 0.68,
		suggestions: []Suggestion{
			{ID: "inspect-partial-write", Priority: "high", Action: "检查失败阶段的缓冲区、临时文件和事务边界，确认是否留下半成品。", Rationale: "部分重试失败时，需要保留旧证据并单独标记本次的半完成状态。"},
			{ID: "add-integrity-check", Priority: "medium", Action: "为读写结果增加长度、校验和或事务回滚校验。", Rationale: "完整性检查可以把偶发中断与确定性数据缺陷分开。"},
		},
	},
	{
		keywords:   []string{"permission denied", "operation not permitted"},
		cause:      "运行用户或服务账号缺少目标路径、端口或资源所需的权限。",
		confidence: 0.72,
		suggestions: []Suggestion{
			{ID: "verify-permissions", Priority: "high", Action: "比较各环境的运行用户、文件属主和权限位，并以实际服务账号执行探测。", Rationale: "权限问题通常表现为环境相关的确定性失败。"},
		},
	},
	{
		keywords:   []string{"no space left", "disk quota", "quota exceeded"},
		cause:      "目标磁盘或配额已耗尽，写入失败与当前代码逻辑无关。",
		confidence: 0.82,
		suggestions: []Suggestion{
			{ID: "check-disk-capacity", Priority: "high", Action: "检查失败环境的磁盘使用率、inode 和临时目录配额，并保留清理前后证据。", Rationale: "容量类问题会跨重试稳定复现，但修复后应重新验证。"},
		},
	},
	{
		keywords:   []string{"data race", "concurrent map", "deadlock"},
		cause:      "共享状态缺少同步或锁顺序不一致，时序变化会放大失败概率。",
		confidence: 0.7,
		suggestions: []Suggestion{
			{ID: "run-race-detector", Priority: "high", Action: "用 race detector 或并发压力测试重跑同一代码版本，并保存竞态报告。", Rationale: "并发缺陷常表现为同一错误偶发出现，需要专门工具确认。"},
			{ID: "review-shared-state", Priority: "medium", Action: "梳理锁顺序、goroutine 生命周期和共享缓存的读写边界。", Rationale: "运行次数和机器负载差异会改变调度，从而产生跨环境差异。"},
		},
	},
}

func (LocalMock) Analyze(input AnalysisInput) Analysis {
	now := input.GeneratedAt.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	item := input.Case
	analysis := Analysis{
		Analyzer:       "local-mock",
		CodeRevision:   input.Code.Revision,
		EnvironmentIDs: item.EnvironmentIDs(),
		GeneratedAt:    now,
		Suggestions:    make([]Suggestion, 0, 4),
		Assertions:     make([]Assertion, 0, 2),
	}

	failed, passed, failureEnvs := attemptCounts(item)
	failureEnvs = mergeStrings(failureEnvs, occurrenceEnvironments(item))
	if len(item.Occurrences) > failed {
		failed = len(item.Occurrences)
	}
	classification, reason := classify(failed, passed, failureEnvs)
	analysis.Classification = classification
	analysis.Reason = reason
	analysis.Summary = classificationSummary(classification)

	cause, suggestions, matched := selectCause(item)
	analysis.Assertions = append(analysis.Assertions, Assertion{
		ID:            "assertion-cause",
		Cause:         cause,
		Confidence:    matched,
		Reason:        "本地 mock 根据错误文本、栈帧与重试结果给出的候选原因，不是外部模型结论。",
		SuggestionIDs: suggestionIDs(suggestions),
	})
	analysis.Suggestions = mergeSuggestions(analysis.Suggestions, suggestions)

	classificationSuggestions := classificationHints(classification)
	analysis.Assertions = append(analysis.Assertions, Assertion{
		ID:            "assertion-classification",
		Cause:         classificationCause(classification),
		Confidence:    classificationConfidence(classification),
		Reason:        reason,
		SuggestionIDs: suggestionIDs(classificationSuggestions),
	})
	analysis.Suggestions = mergeSuggestions(analysis.Suggestions, classificationSuggestions)
	return analysis
}

func attemptCounts(item *Case) (failed, passed int, failureEnvs []string) {
	failureEnvs = make([]string, 0, len(item.Attempts))
	for _, attempt := range item.Attempts {
		switch attempt.Outcome {
		case "passed":
			passed++
		case "failed", "partial":
			failed++
			if attempt.Environment.ID != "" {
				failureEnvs = append(failureEnvs, attempt.Environment.ID)
			}
		}
	}
	return failed, passed, uniqueSorted(failureEnvs)
}

func occurrenceEnvironments(item *Case) []string {
	ids := make([]string, 0, len(item.Occurrences))
	for _, occurrence := range item.Occurrences {
		if occurrence.Environment.ID != "" {
			ids = append(ids, occurrence.Environment.ID)
		}
	}
	return uniqueSorted(ids)
}

func classify(failed, passed int, failureEnvs []string) (string, string) {
	if passed > 0 && failed > 0 {
		return "flaky", fmt.Sprintf("同一错误指纹已有 %d 次通过和 %d 次失败，失败不可稳定复现，判定为偶发（flaky）。", passed, failed)
	}
	if failed >= 2 && len(failureEnvs) >= 2 {
		return "deterministic", fmt.Sprintf("同一错误指纹在 %d 个环境中累计失败 %d 次且没有通过记录，判定为跨环境确定性失败。", len(failureEnvs), failed)
	}
	if failed >= 2 {
		return "deterministic", fmt.Sprintf("同一环境下该错误已失败 %d 次且没有通过记录，判定为确定性失败。", failed)
	}
	if failed == 1 {
		return "inconclusive", "目前只有一次失败记录，缺少重试或跨环境对比，暂不能区分偶发与确定性原因。"
	}
	return "inconclusive", "尚无可用于分类的失败尝试，先补充复现步骤和证据。"
}

func classificationSummary(classification string) string {
	switch classification {
	case "flaky":
		return "偶发失败：相同错误在不同重试中并非必然发生。"
	case "deterministic":
		return "确定性失败：相同错误在多次尝试或跨环境时稳定出现。"
	default:
		return "证据不足：需要更多重试或跨环境记录后才能断言。"
	}
}

func classificationCause(classification string) string {
	switch classification {
	case "flaky":
		return "失败与通过并存，优先排查时序、共享状态、网络抖动或资源竞争。"
	case "deterministic":
		return "失败可重复且跨环境一致，优先排查代码缺陷、共同配置或稳定不可用依赖。"
	default:
		return "当前证据不足以断言根因，不能把单次失败当作确定结论。"
	}
}

func classificationConfidence(classification string) float64 {
	switch classification {
	case "flaky":
		return 0.76
	case "deterministic":
		return 0.84
	default:
		return 0.3
	}
}

func classificationHints(classification string) []Suggestion {
	switch classification {
	case "flaky":
		return []Suggestion{
			{ID: "run-repeated-tests", Priority: "high", Action: "在同一代码版本上固定环境重跑至少 10 次，记录每次结果与耗时。", Rationale: "重复运行能验证失败是否与调度、网络或资源时序相关。"},
			{ID: "isolate-timing-state", Priority: "medium", Action: "对比通过和失败尝试的时间、环境差异及共享状态，保留两组证据。", Rationale: "偶发原因通常藏在重试差异里，而不是错误文本本身。"},
		}
	case "deterministic":
		return []Suggestion{
			{ID: "compare-shared-config", Priority: "high", Action: "比较失败环境共用的配置、依赖版本和部署参数，确认是否存在共同缺陷。", Rationale: "跨环境稳定复现通常意味着共同代码或共同配置问题。"},
			{ID: "bisect-code-version", Priority: "medium", Action: "从当前版本向前二分代码变更，并在每个版本保留一次复现结果。", Rationale: "代码变化会使旧结论过期，需要用版本证据重新确认。"},
		}
	default:
		return []Suggestion{
			{ID: "capture-minimal-repro", Priority: "high", Action: "补充最小复现命令、输入和完整堆栈，并在相同环境再试一次。", Rationale: "至少需要重试或跨环境样本才能区分偶发与确定性。"},
			{ID: "compare-environments", Priority: "medium", Action: "记录第二个环境或第二个代码版本的结果，避免单点样本。", Rationale: "跨环境证据是分类的核心输入。"},
		}
	}
}

func selectCause(item *Case) (string, []Suggestion, float64) {
	haystack := strings.ToLower(item.Message + "\n" + item.ErrorType)
	for _, occurrence := range item.Occurrences {
		haystack += "\n" + strings.ToLower(occurrence.Message)
		for _, frame := range occurrence.Frames {
			haystack += "\n" + strings.ToLower(frame.Function+" "+frame.File)
		}
	}
	for _, attempt := range item.Attempts {
		haystack += "\n" + strings.ToLower(attempt.ErrorText+" "+attempt.Step)
	}
	for _, pattern := range mockPatterns {
		for _, keyword := range pattern.keywords {
			if strings.Contains(haystack, keyword) {
				return pattern.cause, pattern.suggestions, pattern.confidence
			}
		}
	}
	return "错误文本尚未命中本地 mock 的已知模式；需要补充可复现输入和相关段落后再断言。",
		[]Suggestion{
			{ID: "capture-minimal-repro", Priority: "high", Action: "补充最小复现命令、输入和完整堆栈，并再次执行。", Rationale: "本地 mock 需要足够证据才能给出候选原因。"},
			{ID: "inspect-stack-context", Priority: "medium", Action: "查看栈顶帧对齐的源码段落，确认错误发生前后的不变量。", Rationale: "相邻源码通常比异常消息更接近根因。"},
		}, 0.35
}

func mergeSuggestions(target []Suggestion, incoming []Suggestion) []Suggestion {
	seen := make(map[string]bool, len(target))
	for _, suggestion := range target {
		seen[suggestion.ID] = true
	}
	for _, suggestion := range incoming {
		if seen[suggestion.ID] {
			continue
		}
		seen[suggestion.ID] = true
		target = append(target, suggestion)
	}
	return target
}

func suggestionIDs(suggestions []Suggestion) []string {
	ids := make([]string, 0, len(suggestions))
	for _, suggestion := range suggestions {
		ids = append(ids, suggestion.ID)
	}
	return ids
}

func uniqueSorted(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func mergeStrings(first, second []string) []string {
	return uniqueSorted(append(append([]string{}, first...), second...))
}

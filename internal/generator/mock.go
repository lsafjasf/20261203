package generator

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"example.com/codexplain/internal/domain"
)

const Version = "local-mock/v1"

type Mock struct {
	Version string
}

func NewMock() *Mock {
	return &Mock{Version: Version}
}

func (m *Mock) Generate(symbol domain.Symbol, snapshot domain.Snapshot) domain.AutoExplanation {
	purpose := purposeFor(symbol)
	caveats := caveatsFor(symbol, snapshot)
	return domain.AutoExplanation{
		Purpose: purpose, Caveats: caveats, Generator: m.Version,
		GeneratedAt: time.Now().UTC(),
	}
}

func purposeFor(symbol domain.Symbol) string {
	action := actionFor(strings.ToLower(symbol.Name))
	prefix := "函数"
	if symbol.Kind == "method" {
		prefix = symbol.Receiver + " 的方法"
	}
	if symbol.Doc != "" {
		return fmt.Sprintf("%s %s 的用途：%s", prefix, symbol.Name, strings.TrimSpace(symbol.Doc))
	}
	purpose := fmt.Sprintf("%s %s 用于%s。", prefix, symbol.Name, action)
	if returns := returnType(symbol.Signature); returns != "" {
		purpose += fmt.Sprintf("结果类型为 %s。", returns)
	}
	if len(symbol.DependencyRefs) > 0 {
		deps := append([]string(nil), symbol.DependencyRefs...)
		sort.Strings(deps)
		purpose += "依赖 " + strings.Join(deps, "、") + "。"
	}
	return purpose
}

func caveatsFor(symbol domain.Symbol, snapshot domain.Snapshot) []string {
	code := symbol.Code
	lower := strings.ToLower(code)
	var caveats []string
	if strings.Contains(lower, "nil") {
		caveats = append(caveats, "调用方需要区分 nil 与零值，避免把合法零值当成缺失数据。")
	}
	if strings.Contains(lower, "error") || strings.Contains(lower, "err !=") {
		caveats = append(caveats, "返回错误时必须在调用侧检查，不能只依赖日志。")
	}
	if strings.Contains(lower, "go func") || strings.Contains(lower, "go ") || strings.Contains(lower, "goroutine") {
		caveats = append(caveats, "包含并发执行路径；共享状态需要同步，并明确 goroutine 的生命周期。")
	}
	if strings.Contains(lower, "sync.") || strings.Contains(lower, "mutex") || strings.Contains(lower, "lock(") {
		caveats = append(caveats, "持锁期间不要执行阻塞 I/O，避免锁竞争与死锁。")
	}
	if strings.Contains(lower, "panic(") {
		caveats = append(caveats, "代码可能 panic；服务边界应统一恢复并转换为错误响应。")
	}
	if strings.Contains(lower, "map[") {
		caveats = append(caveats, "并发写入 map 不安全；若运行在多 goroutine 中需由调用方保证隔离。")
	}
	if strings.Contains(lower, "sql.") || strings.Contains(lower, "tx.") || strings.Contains(lower, "transaction") {
		caveats = append(caveats, "涉及持久化操作时应在事务边界内处理，并考虑重试幂等性。")
	}
	if len(symbol.DependencyRefs) > 0 {
		var pins []string
		for _, name := range symbol.DependencyRefs {
			if dep, ok := snapshot.Dependencies.Dependencies[name]; ok {
				pins = append(pins, name+"@"+dep.Version)
			}
		}
		sort.Strings(pins)
		if len(pins) > 0 {
			caveats = append(caveats, "语义绑定依赖快照 "+strings.Join(pins, "、")+"；升级后需复核返回值和错误契约。")
		}
	}
	if !startsExported(symbol.Name) {
		caveats = append(caveats, "该符号未导出，重构时仍应保留其稳定标识和现有调用约定。")
	}
	if len(caveats) == 0 {
		caveats = append(caveats, "当前 mock 未识别到特殊风险；仍需结合调用方的上下文验证边界条件。")
	}
	return caveats
}

func actionFor(name string) string {
	switch {
	case strings.HasPrefix(name, "load"), strings.HasPrefix(name, "read"), strings.HasPrefix(name, "fetch"), strings.HasPrefix(name, "get"):
		return "读取并组装所需数据"
	case strings.HasPrefix(name, "save"), strings.HasPrefix(name, "write"), strings.HasPrefix(name, "store"), strings.HasPrefix(name, "put"):
		return "持久化或更新数据"
	case strings.HasPrefix(name, "calc"), strings.HasPrefix(name, "compute"), strings.HasPrefix(name, "price"), strings.HasPrefix(name, "sum"):
		return "根据输入计算业务结果"
	case strings.HasPrefix(name, "render"), strings.HasPrefix(name, "format"), strings.HasPrefix(name, "build"):
		return "构造输出内容"
	case strings.HasPrefix(name, "validate"), strings.HasPrefix(name, "check"), strings.HasPrefix(name, "verify"):
		return "校验输入与业务约束"
	case strings.HasPrefix(name, "handle"), strings.HasPrefix(name, "process"):
		return "处理业务流程并协调下游操作"
	case strings.HasPrefix(name, "new"), strings.HasPrefix(name, "create"), strings.HasPrefix(name, "make"):
		return "创建并初始化对象"
	default:
		return "封装可复用的业务逻辑"
	}
}

func returnType(signature string) string {
	parts := strings.Split(signature, ") (")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSuffix(parts[len(parts)-1], ")")
}

func startsExported(name string) bool {
	for _, r := range name {
		return unicode.IsUpper(r)
	}
	return false
}

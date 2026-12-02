package mock

import "fmt"

// Suggester 根据当前覆盖短板给出新样本建议，数据全部来自本地模板。
type Suggester struct{}

// NewSuggester 构造本地建议器。
func NewSuggester() *Suggester { return &Suggester{} }

// Suggest 针对未覆盖或样本偏少的标签生成候选内容，供导入时参考。
func (Suggester) Suggest(tag string, count int) string {
	return fmt.Sprintf("请构造一条覆盖【%s】标签的评测样本（当前该标签仅有 %d 条样本）", tag, count)
}

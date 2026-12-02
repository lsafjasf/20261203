package seed

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"chartadvisor/internal/domain"
)

func Initial(now time.Time) ([]domain.Dataset, []domain.Goal) {
	sales := newDataset(
		"sales", "区域销售（完整样本）",
		"覆盖大区、省、市、商圈与时间层级的完整销售样本。",
		"sales-v1", 240,
		map[string][]string{
			"region":  {"大区", "省", "城市"},
			"date":    {"年", "季度", "月"},
			"channel": {"渠道类型", "渠道"},
			"product": {"品类", "子类"},
		},
		now,
	)
	trial := newDataset(
		"trial", "新品试采（小样本）",
		"仅 7 条试采记录，用于演示样本不足时拒绝强推。",
		"trial-v1", 7,
		map[string][]string{
			"region":  {"大区", "省", "城市"},
			"date":    {"年", "季度"},
			"channel": {"渠道类型", "渠道"},
			"product": {"品类", "子类"},
		},
		now,
	)
	goals := []domain.Goal{
		newGoal("trend", "趋势", "观察指标随连续时间的变化、拐点与节奏。", now),
		newGoal("comparison", "比较", "比较不同分组的规模、水平或排名差异。", now),
		newGoal("composition", "构成", "观察同一整体内部各部分的占比与结构。", now),
		newGoal("distribution", "分布", "观察数值集中区间、离散程度与长尾。", now),
		newGoal("relationship", "关系", "观察两个数值指标之间的相关性与异常点。", now),
	}
	return []domain.Dataset{sales, trial}, goals
}

func Aggregations() []domain.Aggregation {
	return []domain.Aggregation{
		{ID: "sum", Name: "求和", Description: "适合总量、累计量级与构成占比。"},
		{ID: "avg", Name: "平均值", Description: "适合比较典型水平，降低分组规模差异。"},
		{ID: "count", Name: "计数", Description: "适合观察记录数、频次与样本分布。"},
		{ID: "max", Name: "最大值", Description: "适合识别峰值与上限。"},
		{ID: "min", Name: "最小值", Description: "适合识别低点与下限。"},
	}
}

func newDataset(id, name, description, seedText string, baseRows int, activeLevels map[string][]string, now time.Time) domain.Dataset {
	dataset := domain.Dataset{
		ID: id, Name: name, Description: description, Version: "",
		Revision: 1, Seed: seedText, BaseRows: baseRows, UpdatedAt: now,
		Dimensions: []domain.Dimension{
			newDimension("region", "区域", "categorical", []string{"大区", "省", "城市", "商圈"}, activeLevels["region"]),
			newDimension("date", "日期", "time", []string{"年", "季度", "月", "周"}, activeLevels["date"]),
			newDimension("channel", "渠道", "categorical", []string{"渠道类型", "渠道", "活动位"}, activeLevels["channel"]),
			newDimension("product", "商品", "categorical", []string{"品类", "子类", "SKU", "规格"}, activeLevels["product"]),
		},
		Measures: []domain.Measure{
			{ID: "sales", Name: "销售额", Unit: "元", Kind: "numeric", Aggregations: []string{"sum", "avg", "max", "min"}},
			{ID: "orders", Name: "订单数", Unit: "单", Kind: "numeric", Aggregations: []string{"sum", "avg", "count", "max", "min"}},
			{ID: "unit_price", Name: "客单价", Unit: "元/单", Kind: "numeric", Aggregations: []string{"avg", "max", "min"}},
			{ID: "profit", Name: "毛利", Unit: "元", Kind: "numeric", Aggregations: []string{"sum", "avg", "max", "min"}},
		},
	}
	dataset.Rows = GenerateRows(&dataset, seedText, baseRows)
	dataset.Version = ComputeVersion(&dataset)
	return dataset
}

func newDimension(id, name, kind string, available, active []string) domain.Dimension {
	if len(active) == 0 {
		active = []string{available[0]}
	}
	d := domain.Dimension{
		ID: id, Name: name, Kind: kind,
		AvailableLevels: append([]string(nil), available...),
		Levels:          append([]string(nil), active...),
	}
	d.Version = DimensionVersion(d)
	return d
}

func newGoal(id, name, description string, now time.Time) domain.Goal {
	g := domain.Goal{ID: id, Name: name, Description: description, UpdatedAt: now, Note: "seed"}
	g.Version = GoalVersion(g)
	return g
}

func GenerateRows(dataset *domain.Dataset, seedText string, count int) []domain.Row {
	if count < 0 {
		count = 0
	}
	key := sha256.Sum256([]byte(seedText))
	rng := rand.New(rand.NewChaCha8(key))
	regions := regionPaths()
	channels := channelPaths()
	products := productPaths()
	rows := make([]domain.Row, 0, count)
	for i := 0; i < count; i++ {
		week := rng.IntN(52)
		paths := map[string][]string{}
		for _, dim := range dataset.Dimensions {
			switch dim.ID {
			case "region":
				paths[dim.ID] = append([]string(nil), regions[rng.IntN(len(regions))]...)
			case "date":
				paths[dim.ID] = datePath(week)
			case "channel":
				paths[dim.ID] = append([]string(nil), channels[rng.IntN(len(channels))]...)
			case "product":
				paths[dim.ID] = append([]string(nil), products[rng.IntN(len(products))]...)
			default:
				value := "全部"
				paths[dim.ID] = make([]string, len(dim.AvailableLevels))
				for j := range paths[dim.ID] {
					paths[dim.ID][j] = value
				}
			}
		}
		sales := round(480+rng.Float64()*6200, 2)
		orders := float64(1 + rng.IntN(36))
		unitPrice := round(sales/orders, 2)
		profit := round(sales*(0.08+rng.Float64()*0.22), 2)
		rows = append(rows, domain.Row{
			Paths: paths,
			Values: map[string]float64{
				"sales": sales, "orders": orders, "unit_price": unitPrice, "profit": profit,
			},
		})
	}
	return rows
}

func ComputeVersion(dataset *domain.Dataset) string {
	payload := struct {
		Dimensions []domain.Dimension `json:"dimensions"`
		Measures   []domain.Measure   `json:"measures"`
		Rows       []domain.Row       `json:"rows"`
	}{dataset.Dimensions, dataset.Measures, dataset.Rows}
	encoded, _ := json.Marshal(payload)
	sum := sha256.Sum256(encoded)
	return "data-" + hex.EncodeToString(sum[:])[:10]
}

func DimensionVersion(d domain.Dimension) string {
	payload := fmt.Sprintf("%s|%s|%s|%v|%v", d.ID, d.Name, d.Kind, d.AvailableLevels, d.Levels)
	sum := sha256.Sum256([]byte(payload))
	return "dim-" + hex.EncodeToString(sum[:])[:8]
}

func GoalVersion(g domain.Goal) string {
	payload := fmt.Sprintf("%s|%s|%s|%s", g.ID, g.Name, g.Description, g.Note)
	sum := sha256.Sum256([]byte(payload))
	return "goal-" + hex.EncodeToString(sum[:])[:8]
}

func round(value float64, places int) float64 {
	scale := math.Pow10(places)
	return math.Round(value*scale) / scale
}

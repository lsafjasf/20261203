package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"chartadvisor/internal/domain"
)

type groupBucket struct {
	Label  string
	Values []float64
	Count  int
}

func collectGroups(dataset *domain.Dataset, dimensionID string, levelIndex int, measureID, aggregation string) (int, []groupBucket) {
	buckets := map[string]*groupBucket{}
	sampleSize := 0
	for _, row := range dataset.Rows {
		path := row.Paths[dimensionID]
		if levelIndex < 0 || levelIndex >= len(path) {
			continue
		}
		label := strings.TrimSpace(path[levelIndex])
		if label == "" {
			continue
		}
		bucket, ok := buckets[label]
		if !ok {
			bucket = &groupBucket{Label: label}
			buckets[label] = bucket
		}
		if aggregation != "count" {
			value, found := row.Values[measureID]
			if !found {
				continue
			}
			bucket.Values = append(bucket.Values, value)
		}
		bucket.Count++
		sampleSize++
	}
	groups := make([]groupBucket, 0, len(buckets))
	for _, bucket := range buckets {
		groups = append(groups, *bucket)
	}
	return sampleSize, groups
}

func aggregateBucket(bucket groupBucket, aggregation string) float64 {
	switch aggregation {
	case "count":
		return float64(bucket.Count)
	case "max":
		if len(bucket.Values) == 0 {
			return 0
		}
		result := bucket.Values[0]
		for _, value := range bucket.Values[1:] {
			result = math.Max(result, value)
		}
		return result
	case "min":
		if len(bucket.Values) == 0 {
			return 0
		}
		result := bucket.Values[0]
		for _, value := range bucket.Values[1:] {
			result = math.Min(result, value)
		}
		return result
	case "avg":
		if len(bucket.Values) == 0 {
			return 0
		}
		sum := 0.0
		for _, value := range bucket.Values {
			sum += value
		}
		return sum / float64(len(bucket.Values))
	default:
		sum := 0.0
		for _, value := range bucket.Values {
			sum += value
		}
		return sum
	}
}

func buildPreview(chartType string, dataset *domain.Dataset, dim domain.Dimension, measure domain.Measure, agg domain.Aggregation, levelIndex int, groups []groupBucket, sampleSize int, maxPreviewGroups int) *domain.Preview {
	if maxPreviewGroups <= 0 {
		maxPreviewGroups = 16
	}
	preview := &domain.Preview{
		ChartType: chartType, Metric: measure.Name, Unit: measure.Unit,
		Aggregation: agg.ID,
	}
	if chartType == "histogram" {
		labels, counts := histogramBins(dataset, dim.ID, levelIndex, measure.ID)
		preview.Labels = labels
		preview.Values = counts
		preview.Note = fmt.Sprintf("对“%s”的 %d 条有效取值等宽分箱", measure.Name, sampleSize)
		return preview
	}
	if chartType == "scatter" {
		points := make([]domain.Point, 0, len(groups))
		for _, group := range groups {
			points = append(points, domain.Point{
				Label: group.Label, X: float64(group.Count), Y: round2(aggregateBucket(group, agg.ID)),
			})
		}
		sort.Slice(points, func(i, j int) bool {
			if points[i].X != points[j].X {
				return points[i].X < points[j].X
			}
			return points[i].Label < points[j].Label
		})
		preview.Points = points
		preview.Note = fmt.Sprintf("横轴为分组记录数，纵轴为“%s”的%s结果", measure.Name, agg.Name)
		return preview
	}
	type labeledValue struct {
		Label string
		Value float64
	}
	items := make([]labeledValue, 0, len(groups))
	for _, group := range groups {
		items = append(items, labeledValue{Label: group.Label, Value: round2(aggregateBucket(group, agg.ID))})
	}
	if dim.Kind == "time" {
		sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	} else {
		sort.Slice(items, func(i, j int) bool {
			if items[i].Value != items[j].Value {
				return items[i].Value > items[j].Value
			}
			return items[i].Label < items[j].Label
		})
	}
	limit := maxPreviewGroups
	if chartType == "pie" && limit > 6 {
		limit = 6
	}
	if chartType == "stacked" && limit > 10 {
		limit = 10
	}
	if len(items) > limit {
		preview.Note = fmt.Sprintf("仅展示前 %d 组，共 %d 组", limit, len(items))
		items = items[:limit]
	}
	for _, item := range items {
		preview.Labels = append(preview.Labels, item.Label)
		preview.Values = append(preview.Values, item.Value)
	}
	if preview.Note == "" {
		preview.Note = fmt.Sprintf("%d 条样本按“%s”聚合后展示", sampleSize, agg.Name)
	}
	return preview
}

func histogramBins(dataset *domain.Dataset, dimensionID string, levelIndex int, measureID string) ([]string, []float64) {
	values := make([]float64, 0, len(dataset.Rows))
	for _, row := range dataset.Rows {
		path := row.Paths[dimensionID]
		if levelIndex < 0 || levelIndex >= len(path) || strings.TrimSpace(path[levelIndex]) == "" {
			continue
		}
		if value, ok := row.Values[measureID]; ok {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return nil, nil
	}
	minimum, maximum := values[0], values[0]
	for _, value := range values[1:] {
		minimum = math.Min(minimum, value)
		maximum = math.Max(maximum, value)
	}
	if minimum == maximum {
		return []string{formatNumber(minimum)}, []float64{float64(len(values))}
	}
	const binCount = 8
	width := (maximum - minimum) / binCount
	counts := make([]float64, binCount)
	for _, value := range values {
		index := int((value - minimum) / width)
		if index >= binCount {
			index = binCount - 1
		}
		counts[index]++
	}
	labels := make([]string, binCount)
	for i := range labels {
		low := minimum + float64(i)*width
		high := low + width
		labels[i] = formatNumber(low) + "–" + formatNumber(high)
	}
	return labels, counts
}

func formatNumber(value float64) string {
	if value >= 1000 {
		return fmt.Sprintf("%.0f", value)
	}
	if value >= 10 {
		return fmt.Sprintf("%.1f", value)
	}
	return fmt.Sprintf("%.2f", value)
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

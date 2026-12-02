package main

import "time"

// Field 描述一个 CSV 字段的元数据。
type Field struct {
	Name          string  `json:"name"`
	Type          string  `json:"type"` // string | int | float | bool | date
	Unit          string  `json:"unit,omitempty"`
	IsPrimaryKey  bool    `json:"isPrimaryKey"`
	Sensitivity   string  `json:"sensitivity,omitempty"` // none|email|phone|idcard|bankcard|name|address
	Description   string  `json:"description,omitempty"`
	Confidence    float64 `json:"confidence"`
	Source        string  `json:"source"` // auto | manual | mock
	Locked        bool    `json:"locked"` // 人工确认后锁定，自动推断不得覆盖
	LowConfidence bool    `json:"lowConfidence"`
}

// Dataset 是一份 CSV 及其字段元数据。
type Dataset struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Header    []string   `json:"header"`
	Samples   [][]string `json:"samples"` // 采样行
	Fields    []Field    `json:"fields"`
	Version   int        `json:"version"`
	CreatedAt time.Time  `json:"createdAt"`
}

// FieldChange 描述一次字段重命名或类型迁移。
type FieldChange struct {
	Field   string `json:"field"`
	NewName string `json:"newName,omitempty"`
	NewType string `json:"newType,omitempty"`
}

// Mapping 是一次版本映射记录（写入映射历史 JSON）。
type Mapping struct {
	ID             string        `json:"id"`
	DatasetID      string        `json:"datasetId"`
	FromVersion    int           `json:"fromVersion"`
	ToVersion      int           `json:"toVersion"`
	Changes        []FieldChange `json:"changes"`
	AffectedAssets []string      `json:"affectedAssets"`
	Status         string        `json:"status"` // applied | failed | rolled_back
	Error          string        `json:"error,omitempty"`
	CreatedAt      time.Time     `json:"createdAt"`
}

// VersionSnapshot 保存某版本的字段快照，用于回退。
type VersionSnapshot struct {
	DatasetID string    `json:"datasetId"`
	Version   int       `json:"version"`
	Fields    []Field   `json:"fields"`
	CreatedAt time.Time `json:"createdAt"`
}

// Asset 是引用字段的下游资产（报表/看板/查询）。
type Asset struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"` // report | dashboard | query
	DatasetID string   `json:"datasetId"`
	Fields    []string `json:"fields"` // 引用的字段名
}

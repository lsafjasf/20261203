package main

import (
	"fmt"
	"time"
)

func seedRecords() []Record {
	names := []string{
		"云帆科技", "星图数据", "阔野制造", "沐光医疗", "澄明金融", "拾光教育", "北岸物流", "青屿能源",
		"禾木零售", "远川软件", "白鹭传媒", "纽扣电商", "澄海半导体", "慢行文旅", "同频咨询", "象限机器人",
		"山川农业", "蓝港汽车", "零一安全", "半亩食品", "元象游戏", "松果家居", "极昼航空", "春潮生物",
		"飞地建筑", "见山环保", "月台交通", "光年材料", "序章出版", "茶山饮品", "本色纺织", "天秤资本",
	}
	industries := []string{
		"SaaS", "制造", "医疗", "金融", "教育", "物流", "能源", "电商",
		"传媒", "咨询", "制造", "SaaS", "SaaS", "医疗", "金融", "制造",
		"物流", "能源", "电商", "传媒", "咨询", "金融", "教育", "SaaS",
		"制造", "能源", "物流", "制造", "传媒", "电商", "SaaS", "金融",
	}
	regions := []string{
		"华东", "华南", "华北", "西南", "华东", "华中", "华南", "华北",
		"华东", "海外", "西南", "华东", "华中", "华南", "华北", "海外",
		"华东", "华南", "华北", "西南", "华中", "华东", "华南", "华北",
		"西南", "华东", "华中", "海外", "华南", "华北", "华东", "海外",
	}
	employees := []int{
		1280, 520, 2900, 96, 760, 340, 180, 4300, 640, 260, 880, 150, 2100, 430, 1120, 72,
		560, 3700, 980, 230, 1450, 390, 310, 680, 5200, 830, 460, 95, 760, 1600, 280, 940,
	}
	revenue := []float64{
		860, 140, 3200, 65, 480, 720, 110, 9100, 360, 540, 1260, 95, 2300, 280, 1500, 45,
		390, 4200, 680, 120, 1180, 820, 240, 570, 6800, 920, 310, 78, 460, 2100, 170, 2400,
	}
	health := []int{
		82, 55, 91, 47, 76, 63, 38, 88, 69, 58, 85, 44, 93, 52, 79, 36,
		64, 87, 73, 49, 81, 68, 42, 77, 90, 66, 57, 39, 62, 72, 45, 83,
	}
	lastActive := []int{
		7, 45, 12, 90, 22, 68, 130, 4, 35, 52, 18, 74, 9, 41, 27, 103,
		61, 3, 16, 88, 31, 54, 96, 11, 6, 47, 72, 115, 39, 24, 81, 14,
	}
	owners := []string{
		"周宁", "林然", "陈默", "苏晴", "周宁", "林然", "陈默", "苏晴",
		"周宁", "林然", "陈默", "苏晴", "周宁", "林然", "陈默", "苏晴",
		"周宁", "林然", "陈默", "苏晴", "周宁", "林然", "陈默", "苏晴",
		"周宁", "林然", "陈默", "苏晴", "周宁", "林然", "陈默", "苏晴",
	}
	statuses := []string{
		"重点客户", "跟进中", "已成交", "流失风险", "重点客户", "跟进中", "流失风险", "已成交",
		"重点客户", "潜客", "跟进中", "流失风险", "已成交", "重点客户", "跟进中", "流失风险",
		"潜客", "已成交", "重点客户", "跟进中", "已成交", "重点客户", "流失风险", "跟进中",
		"已成交", "重点客户", "跟进中", "流失风险", "潜客", "已成交", "流失风险", "重点客户",
	}

	records := make([]Record, 0, len(names))
	for i, name := range names {
		tags := []string{industries[i], regions[i]}
		if health[i] >= 80 {
			tags = append(tags, "健康增长")
		}
		if revenue[i] >= 1000 {
			tags = append(tags, "高价值")
		}
		records = append(records, Record{
			ID:             fmt.Sprintf("C%03d", i+1),
			Name:           name,
			Industry:       industries[i],
			Region:         regions[i],
			Employees:      employees[i],
			Revenue:        revenue[i],
			Health:         health[i],
			LastActiveDays: lastActive[i],
			Owner:          owners[i],
			Status:         statuses[i],
			Tags:           tags,
			UpdatedAt:      "2026-11-28T09:30:00+08:00",
		})
	}
	return records
}

func newRuntimeState() RuntimeState {
	versions := make(map[string]int, len(fieldCatalog))
	for _, field := range fieldCatalog {
		versions[field.Key] = 1
	}
	return RuntimeState{
		SourceRevision:     1,
		FieldVersions:      versions,
		RevokedPermissions: []string{},
		PermissionVersion:  1,
		LastChangeKind:     "seed",
		LastChangeAt:       time.Now().UTC(),
	}
}

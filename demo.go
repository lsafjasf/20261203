package main

import (
	"fmt"
	"slices"
	"time"
)

type DemoMutation struct {
	Report      ReconcileReport `json:"report"`
	State       RuntimeState    `json:"state"`
	ChangedRows int             `json:"changedRows"`
}

func (a *App) DemoSourceUpdate(fieldKey string) (DemoMutation, error) {
	a.dataMu.Lock()
	defer a.dataMu.Unlock()
	field, ok := fieldByKey(fieldKey)
	if !ok {
		return DemoMutation{}, &AppError{Status: 400, Code: "unknown_field", Message: "无法更新未知字段"}
	}
	records, state := a.store.Data()
	now := time.Now().UTC()
	changed := 0
	for i := range records {
		if i%3 != 0 {
			continue
		}
		records[i] = mutateRecord(records[i], field.Key)
		records[i].UpdatedAt = now.Format(time.RFC3339)
		changed++
	}
	state.SourceRevision++
	state.FieldVersions[field.Key]++
	state.LastChangeKind = "source_updated"
	state.LastChangeField = field.Key
	state.LastChangeAt = now
	if err := a.store.UpdateRuntime(records, state); err != nil {
		return DemoMutation{}, err
	}
	report := a.ReconcileAll("source_updated")
	report.Field = field.Key
	return DemoMutation{Report: report, State: state, ChangedRows: changed}, nil
}

func (a *App) DemoRevokePermission(permission string) (DemoMutation, error) {
	a.dataMu.Lock()
	defer a.dataMu.Unlock()
	if !permissionExists(permission) {
		return DemoMutation{}, &AppError{Status: 400, Code: "unknown_permission", Message: "权限标识不存在"}
	}
	records, state := a.store.Data()
	now := time.Now().UTC()
	if !slices.Contains(state.RevokedPermissions, permission) {
		state.RevokedPermissions = append(state.RevokedPermissions, permission)
	}
	state.PermissionVersion++
	state.LastChangeKind = "permission_revoked"
	state.LastChangeField = permission
	state.LastChangeAt = now
	if err := a.store.UpdateRuntime(records, state); err != nil {
		return DemoMutation{}, err
	}
	report := a.ReconcileAll("permission_revoked")
	report.Permission = permission
	return DemoMutation{Report: report, State: state}, nil
}

func (a *App) DemoRestorePermissions() (DemoMutation, error) {
	a.dataMu.Lock()
	defer a.dataMu.Unlock()
	records, state := a.store.Data()
	if len(state.RevokedPermissions) == 0 {
		return DemoMutation{
			Report: ReconcileReport{Kind: "permission_restored", Details: []ReconcileDetail{}, At: time.Now().UTC()},
			State:  state,
		}, nil
	}
	state.RevokedPermissions = []string{}
	state.PermissionVersion++
	state.LastChangeKind = "permission_restored"
	state.LastChangeField = ""
	state.LastChangeAt = time.Now().UTC()
	if err := a.store.UpdateRuntime(records, state); err != nil {
		return DemoMutation{}, err
	}
	report := a.ReconcileAll("permission_restored")
	return DemoMutation{Report: report, State: state}, nil
}

func permissionExists(permission string) bool {
	for _, field := range fieldCatalog {
		if field.Permission == permission {
			return true
		}
	}
	return false
}

func mutateRecord(record Record, field string) Record {
	switch field {
	case "industry":
		options := []string{"SaaS", "制造", "医疗", "金融", "教育", "物流", "能源", "电商", "传媒", "咨询"}
		record.Industry = nextOption(record.Industry, options)
	case "region":
		options := []string{"华东", "华南", "华北", "西南", "华中", "海外"}
		record.Region = nextOption(record.Region, options)
	case "employees":
		record.Employees += 365
	case "revenue":
		record.Revenue = float64(int(record.Revenue*1.09) + 7)
	case "health":
		record.Health -= 9
		if record.Health < 25 {
			record.Health = 25
		}
	case "lastActiveDays":
		record.LastActiveDays += 21
	case "owner":
		record.Owner = nextOption(record.Owner, []string{"周宁", "林然", "陈默", "苏晴"})
	case "status":
		record.Status = nextOption(record.Status, []string{"重点客户", "跟进中", "流失风险", "已成交", "潜客"})
	}
	return record
}

func nextOption(current string, options []string) string {
	idx := slices.Index(options, current)
	if idx < 0 {
		return options[0]
	}
	return options[(idx+1)%len(options)]
}

func demoSummary(state RuntimeState) string {
	change := state.LastChangeKind
	if change == "" || change == "seed" {
		return "演示数据处于初始状态"
	}
	if state.LastChangeField != "" {
		return fmt.Sprintf("最近变更：%s · %s", change, state.LastChangeField)
	}
	return "最近变更：" + change
}

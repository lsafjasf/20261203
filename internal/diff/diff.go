package diff

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"apidiff/mock"
)

// Compare 计算两个接口版本之间的方法与字段差异，并提炼破坏性变更。
// 迁移步骤来自新版本 mock 定义本身，不由扫描过程发明。
func Compare(oldV, newV mock.Interface) Report {
	rep := Report{
		FromVersion: oldV.Version,
		ToVersion:   newV.Version,
	}

	oldMethods := indexMethods(oldV.Methods)
	newMethods := indexMethods(newV.Methods)

	for _, om := range oldV.Methods {
		nm, ok := newMethods[om.Name]
		if !ok {
			rep.MethodDiffs = append(rep.MethodDiffs, MethodDiff{
				Method:  om.Name,
				OldPath: om.HTTPPath,
				Removed: true,
			})
			rep.Breaking = append(rep.Breaking, makeBreaking(
				oldV, newV, om.Name, KindMethodRemoved, "", "",
				fmt.Sprintf("方法 %s 在 %s 中被移除", om.Name, newV.Version),
				[]string{om.HTTPPath}, newV.MigrationSteps,
			))
			continue
		}
		md := MethodDiff{Method: om.Name, OldPath: om.HTTPPath, NewPath: nm.HTTPPath}
		if om.HTTPPath != nm.HTTPPath {
			md.FieldChanges = append(md.FieldChanges, FieldChange{
				Kind:   KindPathChanged,
				Field:  "http_path",
				Detail: fmt.Sprintf("%s -> %s", om.HTTPPath, nm.HTTPPath),
			})
			rep.Breaking = append(rep.Breaking, makeBreaking(
				oldV, newV, om.Name, KindPathChanged, "", "",
				fmt.Sprintf("方法路径由 %s 变为 %s", om.HTTPPath, nm.HTTPPath),
				[]string{"http_path"}, newV.MigrationSteps,
			))
		}
		md.FieldChanges = append(md.FieldChanges, compareFields(om.Name, DirectionRequest, om.Request, nm.Request, oldV, newV, &rep)...)
		md.FieldChanges = append(md.FieldChanges, compareFields(om.Name, DirectionResponse, om.Response, nm.Response, oldV, newV, &rep)...)
		rep.MethodDiffs = append(rep.MethodDiffs, md)
	}

	for _, nm := range newV.Methods {
		if _, ok := oldMethods[nm.Name]; !ok {
			rep.MethodDiffs = append(rep.MethodDiffs, MethodDiff{
				Method:  nm.Name,
				NewPath: nm.HTTPPath,
				Added:   true,
			})
			rep.Breaking = append(rep.Breaking, makeBreaking(
				oldV, newV, nm.Name, KindMethodAdded, "", "",
				fmt.Sprintf("新增方法 %s（不影响存量调用，可按需接入）", nm.Name),
				nil, newV.MigrationSteps,
			))
		}
	}

	for _, md := range rep.MethodDiffs {
		rep.FieldChanges = append(rep.FieldChanges, md.FieldChanges...)
	}
	return rep
}

func compareFields(method string, dir Direction, oldFields, newFields []mock.Field,
	oldV, newV mock.Interface, rep *Report) []FieldChange {

	oldIdx := indexFields(oldFields)
	newIdx := indexFields(newFields)
	var changes []FieldChange

	// 以旧版字段顺序为基准，保证删除/改类型的输出稳定。
	for _, of := range oldFields {
		nf, ok := newIdx[of.Name]
		if !ok {
			fc := FieldChange{
				Kind:      KindFieldRemoved,
				Direction: dir,
				Field:     of.Name,
				OldType:   of.Type,
				Detail:    fmt.Sprintf("%s 字段 %s(%s) 被移除", dir, of.Name, of.Type),
			}
			changes = append(changes, fc)
			rep.Breaking = append(rep.Breaking, makeBreaking(
				oldV, newV, method, KindFieldRemoved, dir, of.Name, fc.Detail,
				[]string{of.Name}, newV.MigrationSteps,
			))
			continue
		}
		if of.Type != nf.Type {
			fc := FieldChange{
				Kind:      KindTypeChanged,
				Direction: dir,
				Field:     of.Name,
				OldType:   of.Type,
				NewType:   nf.Type,
				Detail:    fmt.Sprintf("%s 字段 %s 类型 %s -> %s", dir, of.Name, of.Type, nf.Type),
			}
			changes = append(changes, fc)
			rep.Breaking = append(rep.Breaking, makeBreaking(
				oldV, newV, method, KindTypeChanged, dir, of.Name, fc.Detail,
				[]string{of.Name}, newV.MigrationSteps,
			))
		}
		if !of.Required && nf.Required && dir == DirectionRequest {
			fc := FieldChange{
				Kind:      KindRequiredAdded,
				Direction: dir,
				Field:     nf.Name,
				NewType:   nf.Type,
				Detail:    fmt.Sprintf("请求字段 %s 由可选变为必填", nf.Name),
			}
			changes = append(changes, fc)
			rep.Breaking = append(rep.Breaking, makeBreaking(
				oldV, newV, method, KindRequiredAdded, dir, nf.Name, fc.Detail,
				[]string{nf.Name}, newV.MigrationSteps,
			))
		}
	}

	for _, nf := range newFields {
		if _, ok := oldIdx[nf.Name]; !ok {
			changes = append(changes, FieldChange{
				Kind:      KindFieldAdded,
				Direction: dir,
				Field:     nf.Name,
				NewType:   nf.Type,
				Detail:    fmt.Sprintf("%s 新增字段 %s(%s)", dir, nf.Name, nf.Type),
			})
		}
	}
	return changes
}

func makeBreaking(oldV, newV mock.Interface, method string, kind ChangeKind,
	dir Direction, field, detail string, affected []string, steps []string) BreakingChange {

	fp := Fingerprint(method, kind, dir, field)
	return BreakingChange{
		ID:             "bc-" + fp[:12],
		Fingerprint:    fp,
		Service:        newV.Service,
		Method:         method,
		Kind:           kind,
		Direction:      dir,
		Field:          field,
		Severity:       breakingSeverity(kind),
		Title:          titleFor(kind, method, field),
		Detail:         detail,
		IntroducedIn:   newV.Version,
		FixedIn:        newV.Version,
		AffectedFields: affected,
		MigrationSteps: steps,
		Lifecycle:      "open",
	}
}

// Fingerprint 生成与扫描结果无关的稳定指纹，用于跨重扫关联人工判断。
func Fingerprint(method string, kind ChangeKind, dir Direction, field string) string {
	raw := fmt.Sprintf("%s|%s|%s|%s", method, kind, dir, field)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func titleFor(kind ChangeKind, method, field string) string {
	switch kind {
	case KindMethodRemoved:
		return fmt.Sprintf("方法 %s 被移除", method)
	case KindMethodAdded:
		return fmt.Sprintf("新增方法 %s", method)
	case KindPathChanged:
		return fmt.Sprintf("%s 路径变更", method)
	case KindFieldRemoved:
		return fmt.Sprintf("%s 字段 %s 被移除", method, field)
	case KindTypeChanged:
		return fmt.Sprintf("%s 字段 %s 类型变更", method, field)
	case KindRequiredAdded:
		return fmt.Sprintf("%s 字段 %s 变为必填", method, field)
	default:
		return fmt.Sprintf("%s: %s", method, kind)
	}
}

func indexMethods(ms []mock.Method) map[string]mock.Method {
	out := make(map[string]mock.Method, len(ms))
	for _, m := range ms {
		out[m.Name] = m
	}
	return out
}

func indexFields(fs []mock.Field) map[string]mock.Field {
	out := make(map[string]mock.Field, len(fs))
	for _, f := range fs {
		out[f.Name] = f
	}
	return out
}

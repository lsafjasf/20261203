package ledger

import "strings"

// noteKey 生成“应用 × 依赖”用途说明的稳定键。
func noteKey(appID, depName string) string { return appID + "/" + depName }

// upsertNoteLocked 在导入/批量路径中写入用途说明。
// 核心保护规则：已存在 source=manual 的人工说明时，任何批量/导入调用都不得覆盖，
// 仅把键记入 protected 返回；人工说明只能通过显式编辑接口修改。
// 调用方必须持有 store.mu 写锁。
func (svc *Service) upsertNoteLocked(appID, depName, text, source, actor string, protected *[]string) {
	text = strings.TrimSpace(text)
	if text == "" || appID == "" || depName == "" {
		return
	}
	key := noteKey(appID, depName)
	now := nowUTC()
	if existing, ok := svc.store.Notes[key]; ok {
		if existing.Source == NoteSourceManual {
			// 人工说明不可被批量（导入/同步）覆盖；即使携带相同来源声明也保留原文。
			*protected = append(*protected, key)
			return
		}
		existing.Text = text
		existing.Source = source
		if actor != "" {
			existing.UpdatedBy = actor
		}
		existing.UpdatedAt = now
		return
	}
	svc.store.Notes[key] = &UsageNote{
		Key: key, AppID: appID, DepName: depName, Text: text,
		Source: source, UpdatedBy: actor, UpdatedAt: now,
	}
}

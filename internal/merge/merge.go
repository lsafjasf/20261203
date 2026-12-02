package merge

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lsafjasf/auditserver/internal/domain"
)

// NormalizeIdentity 对身份标识做归一化：去空格、统一大小写。
// 身份证号末位 X 统一为大写；手机号去除分隔符。
func NormalizeIdentity(idType, idValue string) string {
	value := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(idValue), " ", ""))
	if idType == "phone" {
		value = strings.ReplaceAll(value, "-", "")
	}
	return strings.ToLower(strings.TrimSpace(idType)) + ":" + value
}

// Merge 按身份归并提交，并按提交时间排序后形成申请。
func Merge(submissions []domain.RawSubmission) []domain.MergedApplication {
	groups := make(map[string][]domain.RawSubmission)
	order := make([]string, 0)
	for _, sub := range submissions {
		if _, ok := groups[sub.IdentityKey]; !ok {
			order = append(order, sub.IdentityKey)
		}
		groups[sub.IdentityKey] = append(groups[sub.IdentityKey], sub)
	}

	apps := make([]domain.MergedApplication, 0, len(order))
	for idx, key := range order {
		subs := groups[key]
		sort.Slice(subs, func(i, j int) bool {
			return subs[i].SubmittedAt.Before(subs[j].SubmittedAt)
		})
		apps = append(apps, buildApplication(idx+1, key, subs))
	}
	return apps
}

func buildApplication(seq int, key string, subs []domain.RawSubmission) domain.MergedApplication {
	app := domain.MergedApplication{
		ApplicationID: fmt.Sprintf("APP-%04d", seq),
		IdentityKey:   key,
		FirstSubmitAt: subs[0].SubmittedAt,
		LastSubmitAt:  subs[len(subs)-1].SubmittedAt,
		CurrentRound:  1,
		Status:        "open",
		Version:       1,
	}

	fieldOrder := make([]string, 0)
	seen := make(map[string]bool)
	fieldValues := make(map[string][]string)
	fieldSources := make(map[string]map[string]string)

	for _, sub := range subs {
		app.SubmissionIDs = append(app.SubmissionIDs, sub.SubmissionID)
		keys := make([]string, 0, len(sub.Fields))
		for k := range sub.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := strings.TrimSpace(sub.Fields[k])
			if !seen[k] {
				seen[k] = true
				fieldOrder = append(fieldOrder, k)
				fieldSources[k] = make(map[string]string)
			}
			if !contains(fieldValues[k], v) {
				fieldValues[k] = append(fieldValues[k], v)
				fieldSources[k][v] = sub.SubmissionID
			}
		}
	}

	for _, k := range fieldOrder {
		values := fieldValues[k]
		fs := domain.FieldState{
			Key:               k,
			Values:            values,
			Conflicting:       len(values) > 1,
			SourceSubmissions: fieldSources[k],
		}
		if len(values) == 1 {
			fs.Value = values[0]
		} else {
			// 多次提交冲突时，默认以最新一次提交的值作为候选值。
			fs.Value = latestValue(subs, k)
		}
		app.Fields = append(app.Fields, fs)
	}

	app.Rounds = []domain.ReviewRound{{
		Round:     1,
		Reviewer:  "",
		StartedAt: time.Now().UTC(),
		Decision:  "pending",
	}}
	return app
}

func latestValue(subs []domain.RawSubmission, key string) string {
	for i := len(subs) - 1; i >= 0; i-- {
		if v, ok := subs[i].Fields[key]; ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// HasConflict 判断申请是否包含冲突字段。
func HasConflict(app domain.MergedApplication) bool {
	for _, f := range app.Fields {
		if f.Conflicting {
			return true
		}
	}
	return false
}

// ConflictFields 返回申请中所有冲突字段。
func ConflictFields(app domain.MergedApplication) []domain.FieldState {
	out := make([]domain.FieldState, 0)
	for _, f := range app.Fields {
		if f.Conflicting {
			out = append(out, f)
		}
	}
	return out
}

package service

import "github.com/lsafjasf/auditserver/internal/domain"

// 通过 JSON 往返实现深拷贝，数据量小，足以保证调用方无法绕过锁修改内部状态。
func deepCopy(st domain.State) domain.State {
	apps := make([]domain.MergedApplication, len(st.Applications))
	for i, app := range st.Applications {
		apps[i] = deepCopyApp(app)
	}
	mats := make(map[string]domain.Material, len(st.Materials))
	for k, v := range st.Materials {
		mats[k] = v
	}
	subs := make([]domain.RawSubmission, len(st.Submissions))
	copy(subs, st.Submissions)
	return domain.State{Submissions: subs, Materials: mats, Applications: apps}
}

func deepCopyApp(app domain.MergedApplication) domain.MergedApplication {
	out := app
	out.SubmissionIDs = cloneSlice(app.SubmissionIDs)
	out.Fields = make([]domain.FieldState, len(app.Fields))
	for i, f := range app.Fields {
		cp := f
		cp.Values = cloneSlice(f.Values)
		cp.Evidence = cloneSlice(f.Evidence)
		if f.SourceSubmissions != nil {
			cp.SourceSubmissions = make(map[string]string, len(f.SourceSubmissions))
			for k, v := range f.SourceSubmissions {
				cp.SourceSubmissions[k] = v
			}
		}
		out.Fields[i] = cp
	}
	out.Conclusions = cloneSliceStruct(app.Conclusions)
	out.Rounds = cloneSliceStruct(app.Rounds)
	out.History = cloneSliceStruct(app.History)
	return out
}

func cloneSlice(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneSliceStruct[T any](in []T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	copy(out, in)
	return out
}

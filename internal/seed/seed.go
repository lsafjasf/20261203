// Package seed 在首次启动时写入本地演示数据。
package seed

import (
	"os"

	"contractdispatch/internal/domain"
	"contractdispatch/internal/store"
)

func reviewers() []domain.Reviewer {
	return []domain.Reviewer{
		{
			ID:             "rv-li",
			Name:           "李敏",
			ClauseVersions: []string{"v1", "v2"},
			Capacity:       3,
			Specialties:    []string{"付款", "违约"},
		},
		{
			ID:             "rv-wang",
			Name:           "王浩",
			ClauseVersions: []string{"v2", "v3"},
			Capacity:       2,
			Specialties:    []string{"知识产权", "保密"},
		},
		{
			ID:             "rv-zhao",
			Name:           "赵琳",
			ClauseVersions: []string{"v1", "v2", "v3"},
			Capacity:       4,
			Specialties:    []string{"交付", "争议解决"},
		},
		{
			ID:             "rv-chen",
			Name:           "陈晨",
			ClauseVersions: []string{"v3"},
			Capacity:       2,
			Specialties:    []string{"终止", "一般条款"},
		},
	}
}

// Ensure 数据目录为空时写入审阅人种子数据并返回 true。
func Ensure(st *store.Store, marker string) (bool, error) {
	if _, err := os.Stat(marker); err == nil {
		return false, nil
	}
	existing, err := st.LoadReviewers()
	if err != nil {
		return false, err
	}
	if len(existing) > 0 {
		return false, nil
	}
	if err := st.SaveReviewers(reviewers()); err != nil {
		return false, err
	}
	if err := os.WriteFile(marker, []byte("seeded"), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

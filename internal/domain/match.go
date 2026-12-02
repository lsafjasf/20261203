package domain

// UniqueStrings 去重并保留首次出现顺序。
func UniqueStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

// Intersect 返回两个字符串集合的交集（按 left 的出现顺序）。
func Intersect(left, right []string) []string {
	rightSet := make(map[string]struct{}, len(right))
	for _, item := range right {
		rightSet[item] = struct{}{}
	}
	out := make([]string, 0)
	for _, item := range left {
		if _, ok := rightSet[item]; ok {
			out = append(out, item)
		}
	}
	return UniqueStrings(out)
}

// Contains 判断集合中是否包含目标值。
func Contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// Project 根据 ID 在项目列表中查找项目。
func (st State) Project(projectID string) (Project, bool) {
	for _, project := range st.Projects {
		if project.ID == projectID {
			return project, true
		}
	}
	return Project{}, false
}

// Resource 根据 ID 在资料池中查找资料。
func (st State) Resource(resourceID string) (Resource, bool) {
	for _, resource := range st.Resources {
		if resource.ID == resourceID {
			return resource, true
		}
	}
	return Resource{}, false
}

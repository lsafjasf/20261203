package domain

import (
	"strconv"
	"strings"
)

// CompareVersion 比较两段语义化版本号（如 1.10.2 与 1.2.0），返回 -1/0/1。
// 非数字段按 0 处理，避免字符串比较把 1.10 误判为小于 1.2。
func CompareVersion(left, right string) int {
	leftParts := versionParts(left)
	rightParts := versionParts(right)
	width := len(leftParts)
	if len(rightParts) > width {
		width = len(rightParts)
	}
	for index := 0; index < width; index++ {
		leftValue, rightValue := 0, 0
		if index < len(leftParts) {
			leftValue = leftParts[index]
		}
		if index < len(rightParts) {
			rightValue = rightParts[index]
		}
		if leftValue != rightValue {
			if leftValue < rightValue {
				return -1
			}
			return 1
		}
	}
	return 0
}

// VersionSatisfied 判断资源版本是否落在上下文版本允许的范围内：
// 资源要求的最低版本不高于上下文版本，且资源自身版本不高于上下文版本。
func VersionSatisfied(resourceVersion, minVersion, contextVersion string) bool {
	if CompareVersion(minVersion, contextVersion) > 0 {
		return false
	}
	return CompareVersion(resourceVersion, contextVersion) <= 0
}

func versionParts(version string) []int {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		return nil
	}
	parts := strings.Split(version, ".")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		number, _ := strconv.Atoi(strings.TrimSpace(part))
		out = append(out, number)
	}
	return out
}

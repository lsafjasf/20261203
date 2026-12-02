package ledger

import (
	"strconv"
	"strings"
)

// parseSemver 解析形如 v1.2.3 / 1.2 / v1.2.3-rc1 的版本为数字段与预发布标识。
func parseSemver(v string) (nums []int, prerelease string, ok bool) {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return nil, "", false
	}
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		rest := s[idx+1:]
		s = s[:idx]
		if strings.Contains(v, "-") {
			prerelease = strings.SplitN(rest, "+", 2)[0]
		}
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" {
			return nil, "", false
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, "", false
		}
		nums = append(nums, n)
	}
	if len(nums) == 0 {
		return nil, "", false
	}
	return nums, prerelease, true
}

// compareSemver 返回 -1/0/1：a < b / a == b / a > b。无法解析时退化为字符串比较。
func compareSemver(a, b string) int {
	an, ap, aok := parseSemver(a)
	bn, bp, bok := parseSemver(b)
	if !aok || !bok {
		return strings.Compare(a, b)
	}
	n := len(an)
	if len(bn) > n {
		n = len(bn)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(an) {
			ai = an[i]
		}
		if i < len(bn) {
			bi = bn[i]
		}
		if ai < bi {
			return -1
		}
		if ai > bi {
			return 1
		}
	}
	// 数字段相同：有预发布标识的版本低于正式版；两个预发布按字符串比较。
	switch {
	case ap == "" && bp == "":
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	case ap < bp:
		return -1
	case ap > bp:
		return 1
	default:
		return 0
	}
}

// versionLessEqual 判断 current <= bound（用于 affectedUpTo 区间）。
func versionLessEqual(current, bound string) bool {
	if bound == "" {
		return true
	}
	return compareSemver(current, bound) <= 0
}

// versionAtLeastFixed 判断 current >= fixedIn（即已包含修复）。
func versionFixed(current, fixedIn string) bool {
	if fixedIn == "" {
		return false
	}
	return compareSemver(current, fixedIn) >= 0
}

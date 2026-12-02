// Package mockgen produces change purposes and affected modules fully
// locally. It is deterministic: the same change type, path and stats
// always yield the same insight, and no network call is ever made.
package mockgen

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"sort"
	"strings"

	"codesum/internal/model"
)

const sourceLabel = "local-mock:v1"

var purposeByStatus = map[string]string{
	"A": "introduce new capability",
	"M": "refine existing implementation",
	"D": "retire obsolete functionality",
	"R": "relocate implementation while preserving identity",
	"C": "split shared logic into a dedicated unit",
	"T": "align file type with current usage",
}

// Insight builds a deterministic MockInsight for one changed path.
func Insight(status, path string, add, del int) model.MockInsight {
	statusKey := status
	if statusKey == "" {
		statusKey = "M"
	}
	purpose, ok := purposeByStatus[statusKey]
	if !ok {
		purpose = "update implementation details"
	}
	seed := hash(fmt.Sprintf("%s|%s|%d|%d", string(statusKey), path, add, del))
	templates := []string{
		"%s; net churn %d; fingerprint %04x",
		"%s; touched %s; fingerprint %04x",
		"%s; churn %d; fingerprint %04x",
	}
	template := templates[int(seed)%len(templates)]
	args := []any{purpose, add - del, seed & 0xffff}
	if strings.Contains(template, "touched") {
		args[1] = filepath.Base(path)
	}
	detail := fmt.Sprintf(template, args...)

	modules := affectedModules(path)
	return model.MockInsight{
		Purpose:         detail,
		AffectedModules: modules,
		Source:          sourceLabel,
	}
}

func affectedModules(path string) []string {
	clean := filepath.ToSlash(path)
	parts := strings.Split(filepath.Dir(clean), "/")
	seen := map[string]bool{}
	var modules []string
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || seen[part] {
			continue
		}
		seen[part] = true
		modules = append(modules, part)
	}
	if len(modules) == 0 {
		modules = append(modules, "root")
	}
	base := strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))
	if base != "" && !seen[base] {
		modules = append(modules, base)
	}
	sort.Strings(modules)
	return modules
}

func hash(input string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(input))
	return h.Sum32()
}

package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"example.com/codexplain/internal/domain"
)

type moduleFile struct {
	Path       string
	ModulePath string
	Modules    map[string]string
	Checksums  map[string]string
}

func dependencySnapshot(root string, overrides map[string]string) (domain.DependencySnapshot, error) {
	mod, err := readModule(root)
	if err != nil {
		return domain.DependencySnapshot{}, err
	}
	deps := make(map[string]domain.Dependency)
	for name, version := range mod.Modules {
		deps[name] = domain.Dependency{
			Name: name, Version: version,
			Checksum: mod.Checksums[name+"@"+version], Source: "go.mod",
		}
	}
	for name, version := range overrides {
		if strings.TrimSpace(version) == "" {
			continue
		}
		dep, ok := deps[name]
		if !ok {
			dep = domain.Dependency{Name: name, Source: "override"}
		}
		dep.Version = version
		dep.Source = "override"
		dep.Checksum = "h1:mock-" + hashBytes([]byte(name + "@" + version))[:24]
		deps[name] = dep
	}
	payload, _ := json.Marshal(struct {
		Dependencies map[string]domain.Dependency `json:"dependencies"`
	}{deps})
	return domain.DependencySnapshot{Digest: hashBytes(payload), Dependencies: deps}, nil
}

func readModule(root string) (moduleFile, error) {
	result := moduleFile{Modules: make(map[string]string), Checksums: make(map[string]string)}
	modPath := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(modPath)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("read go.mod: %w", err)
	}
	result.Path = "go.mod"
	inRequire := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if index := strings.Index(line, "//"); index >= 0 {
			line = strings.TrimSpace(line[:index])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "require (") {
			inRequire = true
			continue
		}
		if inRequire && line == ")" {
			inRequire = false
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if (fields[0] == "require" && len(fields) >= 3) || (inRequire && len(fields) >= 2) {
			name, version := fields[len(fields)-2], fields[len(fields)-1]
			if fields[0] == "require" {
				name, version = fields[1], fields[2]
			}
			if strings.HasPrefix(version, "v") || strings.HasPrefix(version, "0") || strings.Contains(version, ".") {
				result.Modules[name] = version
			}
		}
		if fields[0] == "module" && len(fields) >= 2 {
			result.ModulePath = fields[1]
		}
	}

	sumData, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err == nil {
		for _, line := range strings.Split(string(sumData), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 3 || strings.HasSuffix(fields[1], "/go.mod") {
				continue
			}
			result.Checksums[fields[0]+"@"+fields[1]] = fields[2]
		}
	}
	return result, nil
}

func moduleForImport(importPath string, deps domain.DependencySnapshot, selfModule string) string {
	if importPath == selfModule || strings.HasPrefix(importPath, selfModule+"/") {
		return ""
	}
	best := ""
	for name := range deps.Dependencies {
		if importPath == name || strings.HasPrefix(importPath, name+"/") {
			if len(name) > len(best) {
				best = name
			}
		}
	}
	return best
}

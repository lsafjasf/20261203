package main

import (
	"fmt"
	"time"
)

func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

// overrideFor 查找人工修订。
func overrideFor(s *Store, routeID, key string) (Override, bool) {
	for _, o := range s.Overrides {
		if o.RouteID == routeID && o.FieldName == key {
			return o, true
		}
	}
	return Override{}, false
}

// generateDoc 依据 Schema 生成文档；人工修订优先，不被全量重生成覆盖。
func generateDoc(s *Store, route *Route, schema *SchemaVersion) Doc {
	doc := Doc{
		RouteID:       route.ID,
		Method:        route.Method,
		Path:          route.Path,
		SchemaVersion: schema.Version,
		GeneratedAt:   nowISO(),
	}
	for _, f := range schema.Fields {
		df := DocField{
			Name:        f.Name,
			Type:        f.Type,
			Required:    f.Required,
			Description: mockDescribe(f),
			Source:      "mock",
		}
		if o, ok := overrideFor(s, route.ID, f.Name); ok {
			df.Description = o.Text
			df.Source = "manual"
		}
		doc.Fields = append(doc.Fields, df)
	}
	for _, sc := range schema.StatusCodes {
		entry := sc
		if o, ok := overrideFor(s, route.ID, fmt.Sprintf("status:%d", sc.Code)); ok {
			entry.Description = o.Text
		}
		doc.StatusCodes = append(doc.StatusCodes, entry)
	}
	for _, ec := range schema.ErrorCodes {
		entry := ec
		if o, ok := overrideFor(s, route.ID, "error:"+ec.Code); ok {
			entry.Message = o.Text
		}
		doc.ErrorCodes = append(doc.ErrorCodes, entry)
	}
	for _, ex := range s.Examples {
		if ex.RouteID == route.ID && ex.Valid && !ex.Stale {
			doc.ExampleIDs = append(doc.ExampleIDs, ex.ID)
		}
	}
	return doc
}

// upsertDoc 写入或替换路由当前文档。
func upsertDoc(s *Store, doc Doc) {
	for i := range s.Docs {
		if s.Docs[i].RouteID == doc.RouteID {
			s.Docs[i] = doc
			return
		}
	}
	s.Docs = append(s.Docs, doc)
}

// takeSnapshot 保存当前文档快照，供回滚使用。
func takeSnapshot(s *Store, routeID, reason string) *Snapshot {
	doc := s.docByRoute(routeID)
	if doc == nil {
		return nil
	}
	snap := Snapshot{
		ID:        fmt.Sprintf("snap-%d", len(s.Snapshots)+1),
		RouteID:   routeID,
		Doc:       *doc,
		CreatedAt: nowISO(),
		Reason:    reason,
	}
	s.Snapshots = append(s.Snapshots, snap)
	return &snap
}

// affectedCallers 返回路由登记在册的调用方。
func affectedCallers(s *Store, route *Route) []Caller {
	var out []Caller
	for _, id := range route.CallerIDs {
		for _, c := range s.Callers {
			if c.ID == id {
				out = append(out, c)
			}
		}
	}
	return out
}

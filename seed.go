package main

// seed 首次启动时写入示例数据，便于预览页直接演示。
func seed(s *Store) error {
	s.mu.Lock()
	empty := len(s.Schemas) == 0 && len(s.Routes) == 0
	s.mu.Unlock()
	if !empty {
		return nil
	}
	return s.locked(func() error {
		s.Schemas = append(s.Schemas, SchemaVersion{
			ID:      "schema-v1",
			Version: 1,
			Fields: []Field{
				{Name: "id", Type: "string", Required: true},
				{Name: "name", Type: "string", Required: true},
				{Name: "email", Type: "string"},
				{Name: "age", Type: "integer"},
				{Name: "created_at", Type: "string", Required: true},
			},
			StatusCodes: []StatusCode{
				{Code: 200, Description: "查询成功"},
				{Code: 404, Description: "用户不存在"},
			},
			ErrorCodes: []ErrorCode{
				{Code: "E1001", Message: "参数缺失", HTTP: 400},
				{Code: "E1404", Message: "用户不存在", HTTP: 404},
			},
			CreatedAt: timeNow(),
		})
		s.Callers = append(s.Callers,
			Caller{ID: "caller-1", Name: "订单服务", Contact: "order-team@example.com"},
			Caller{ID: "caller-2", Name: "运营后台", Contact: "ops@example.com"},
		)
		s.Routes = append(s.Routes, Route{
			ID:            "route-1",
			Method:        "GET",
			Path:          "/api/users/{id}",
			SchemaVersion: 1,
			CallerIDs:     []string{"caller-1", "caller-2"},
			CreatedAt:     nowISO(),
		})
		s.Examples = append(s.Examples,
			Example{
				ID: "ex-1", RouteID: "route-1", Kind: "response", StatusCode: 200,
				Body:  `{"id":"u-1","name":"张三","email":"zs@example.com","age":30,"created_at":"2026-01-01T00:00:00Z"}`,
				Valid: true,
			},
			Example{
				ID: "ex-2", RouteID: "route-1", Kind: "response", StatusCode: 404,
				Body:  `{"id":"","name":"","created_at":"2026-01-01T00:00:00Z"}`,
				Valid: true,
			},
		)
		rt := s.routeByID("route-1")
		schema := s.schemaByVersion(1)
		doc := generateDoc(s, rt, schema)
		upsertDoc(s, doc)
		takeSnapshot(s, "route-1", "初始版本快照")
		return nil
	})
}

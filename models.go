package main

import "time"

// Field 描述 Schema 中的单个字段。
type Field struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // string|number|integer|boolean|object|array
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// StatusCode 描述一个响应状态码及其说明。
type StatusCode struct {
	Code        int    `json:"code"`
	Description string `json:"description"`
}

// ErrorCode 描述业务错误码。
type ErrorCode struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	HTTP    int    `json:"http"`
}

// SchemaVersion 是一份带版本号的接口结构定义。
type SchemaVersion struct {
	ID          string       `json:"id"`
	Version     int          `json:"version"`
	Fields      []Field      `json:"fields"`
	StatusCodes []StatusCode `json:"statusCodes"`
	ErrorCodes  []ErrorCode  `json:"errorCodes"`
	CreatedAt   time.Time    `json:"createdAt"`
}

// Route 绑定路由、Schema 源版本与调用方。
type Route struct {
	ID            string   `json:"id"`
	Method        string   `json:"method"`
	Path          string   `json:"path"`
	SchemaVersion int      `json:"schemaVersion"`
	CallerIDs     []string `json:"callerIds"`
	CreatedAt     string   `json:"createdAt"`
}

// Caller 是登记在册的调用方。
type Caller struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Contact string `json:"contact"`
}

// Example 是请求或响应示例。
type Example struct {
	ID            string `json:"id"`
	RouteID       string `json:"routeId"`
	Kind          string `json:"kind"` // request|response
	StatusCode    int    `json:"statusCode"`
	Body          string `json:"body"` // JSON 文本
	Valid         bool   `json:"valid"`
	InvalidReason string `json:"invalidReason,omitempty"`
	Stale         bool   `json:"stale"` // 因 Schema 变更被标记失效
}

// Override 是人工修订，重新生成时不得被覆盖。
type Override struct {
	RouteID   string `json:"routeId"`
	FieldName string `json:"fieldName"` // 字段名、或 "status:200"、"error:E1001"
	Text      string `json:"text"`
	UpdatedAt string `json:"updatedAt"`
}

// DocField 是生成文档中的字段条目。
type DocField struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Source      string `json:"source"` // mock|manual
}

// Doc 是某个路由当前生成的文档。
type Doc struct {
	RouteID       string       `json:"routeId"`
	Method        string       `json:"method"`
	Path          string       `json:"path"`
	SchemaVersion int          `json:"schemaVersion"`
	Fields        []DocField   `json:"fields"`
	StatusCodes   []StatusCode `json:"statusCodes"`
	ErrorCodes    []ErrorCode  `json:"errorCodes"`
	ExampleIDs    []string     `json:"exampleIds"`
	GeneratedAt   string       `json:"generatedAt"`
}

// Snapshot 是文档旧版本快照，用于回滚。
type Snapshot struct {
	ID        string `json:"id"`
	RouteID   string `json:"routeId"`
	Doc       Doc    `json:"doc"`
	CreatedAt string `json:"createdAt"`
	Reason    string `json:"reason"`
}

// FieldError 是逐字段校验产生的一条错误。
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

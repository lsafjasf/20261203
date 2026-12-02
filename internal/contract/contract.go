package contract

// Contract is the source of truth for a mock API surface.
type Contract struct {
	Version   string      `json:"version"`
	Resources []Resource  `json:"resources"`
	Errors    []ErrorDesc `json:"errors"`
}

// Resource describes one API endpoint and the responses it may return.
type Resource struct {
	Name        string        `json:"name"`
	Method      string        `json:"method"`
	Path        string        `json:"path"`
	Description string        `json:"description,omitempty"`
	Responses   []APIResponse `json:"responses"`
}

// APIResponse binds a status code to a response schema and related resources.
type APIResponse struct {
	Status      int           `json:"status"`
	Kind        string        `json:"kind"`
	Description string        `json:"description,omitempty"`
	Schema      *Schema       `json:"schema,omitempty"`
	Related     []RelatedLink `json:"related,omitempty"`
	Error       *ErrorBody    `json:"error,omitempty"`
}

// RelatedLink binds a response to another contract resource.
type RelatedLink struct {
	Rel    string `json:"rel"`
	Method string `json:"method"`
	Path   string `json:"path"`
}

// ErrorBody references an error code described in Contract.Errors.
type ErrorBody struct {
	Code string `json:"code"`
}

// ErrorDesc is the locally served explanation of an error code.
type ErrorDesc struct {
	Status      int    `json:"status"`
	Code        string `json:"code"`
	Message     string `json:"message"`
	Description string `json:"description,omitempty"`
}

// Schema is a minimal field-based JSON schema.
type Schema struct {
	Type   string   `json:"type"`
	Fields []Field  `json:"fields,omitempty"`
	Items  *Schema  `json:"items,omitempty"`
	Enum   []string `json:"enum,omitempty"`
}

// Field is one typed property of an object schema.
type Field struct {
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Fields []Field  `json:"fields,omitempty"`
	Items  *Schema  `json:"items,omitempty"`
	Enum   []string `json:"enum,omitempty"`
}

// FindResponse locates the response bound to method/path/status.
func (c *Contract) FindResponse(method, path string, status int) (*Resource, *APIResponse) {
	for i := range c.Resources {
		res := &c.Resources[i]
		if res.Method != method || res.Path != path {
			continue
		}
		for j := range res.Responses {
			if res.Responses[j].Status == status {
				return res, &res.Responses[j]
			}
		}
	}
	return nil, nil
}

// FindError resolves an error code to its local description.
func (c *Contract) FindError(code string) *ErrorDesc {
	for i := range c.Errors {
		if c.Errors[i].Code == code {
			return &c.Errors[i]
		}
	}
	return nil
}

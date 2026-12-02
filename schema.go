package main

import (
	"errors"
	"fmt"
)

type Schema struct {
	Version int           `json:"version"`
	Pages   []PageSchema  `json:"pages"`
	Fields  []FieldSchema `json:"fields"`
}

type PageSchema struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type FieldSchema struct {
	Key       string   `json:"key"`
	Page      string   `json:"page"`
	Label     string   `json:"label"`
	Type      string   `json:"type"`
	Required  bool     `json:"required"`
	Sensitive bool     `json:"sensitive"`
	SourceRef string   `json:"sourceRef,omitempty"`
	Help      string   `json:"help,omitempty"`
	Options   []Option `json:"options,omitempty"`
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type SchemaIndex struct {
	Schema    Schema
	Pages     map[string]PageSchema
	Fields    map[string]FieldSchema
	PageOrder []string
}

func NewSchemaIndex(schema Schema) (*SchemaIndex, error) {
	if len(schema.Pages) == 0 || len(schema.Fields) == 0 {
		return nil, errors.New("schema has no pages or fields")
	}
	index := &SchemaIndex{
		Schema: schema,
		Pages:  make(map[string]PageSchema, len(schema.Pages)),
		Fields: make(map[string]FieldSchema, len(schema.Fields)),
	}
	for i, page := range schema.Pages {
		if page.ID == "" || page.Title == "" {
			return nil, fmt.Errorf("page %d is incomplete", i)
		}
		if _, exists := index.Pages[page.ID]; exists {
			return nil, fmt.Errorf("duplicate page %q", page.ID)
		}
		index.Pages[page.ID] = page
		index.PageOrder = append(index.PageOrder, page.ID)
	}
	for i, field := range schema.Fields {
		if field.Key == "" || field.Label == "" || field.Type == "" {
			return nil, fmt.Errorf("field %d is incomplete", i)
		}
		if _, exists := index.Fields[field.Key]; exists {
			return nil, fmt.Errorf("duplicate field %q", field.Key)
		}
		if _, exists := index.Pages[field.Page]; !exists {
			return nil, fmt.Errorf("field %q references unknown page %q", field.Key, field.Page)
		}
		switch field.Type {
		case "text", "textarea", "email", "tel", "date", "number", "select", "checkbox":
		default:
			return nil, fmt.Errorf("field %q has unsupported type %q", field.Key, field.Type)
		}
		if field.Type == "select" && len(field.Options) == 0 {
			return nil, fmt.Errorf("select field %q has no options", field.Key)
		}
		index.Fields[field.Key] = field
	}
	return index, nil
}

func (s *SchemaIndex) PageFields(page string) []FieldSchema {
	fields := make([]FieldSchema, 0, 8)
	for _, field := range s.Schema.Fields {
		if field.Page == page {
			fields = append(fields, field)
		}
	}
	return fields
}

func (s *SchemaIndex) PageNumber(page string) int {
	for i, id := range s.PageOrder {
		if id == page {
			return i + 1
		}
	}
	return 0
}

func (s *SchemaIndex) NextPage(page string) string {
	for i, id := range s.PageOrder {
		if id == page && i+1 < len(s.PageOrder) {
			return s.PageOrder[i+1]
		}
	}
	return ""
}

func (s *SchemaIndex) PreviousPage(page string) string {
	for i, id := range s.PageOrder {
		if id == page && i > 0 {
			return s.PageOrder[i-1]
		}
	}
	return ""
}

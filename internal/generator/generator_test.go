package generator

import (
	"reflect"
	"testing"

	"mockcontract/internal/contract"
	"mockcontract/internal/fingerprint"
)

func prov() contract.Provenance {
	return contract.Provenance{SourcePath: "contract.json", SHA256: "abc", Version: "1.0.0"}
}

func sampleResource() (*contract.Resource, *contract.APIResponse) {
	r := &contract.Resource{Name: "users", Method: "GET", Path: "/users/{id}"}
	resp := &contract.APIResponse{
		Status: 200,
		Kind:   "success",
		Schema: &contract.Schema{
			Type: "object",
			Fields: []contract.Field{
				{Name: "id", Type: "integer"},
				{Name: "name", Type: "string"},
				{Name: "role", Type: "string", Enum: []string{"admin", "member"}},
				{
					Name:  "tags",
					Type:  "array",
					Items: &contract.Schema{Type: "string"},
				},
				{
					Name: "profile",
					Type: "object",
					Fields: []contract.Field{
						{Name: "city", Type: "string"},
						{Name: "score", Type: "number"},
					},
				},
			},
		},
	}
	return r, resp
}

func TestGenerateIsDeterministic(t *testing.T) {
	r, resp := sampleResource()
	fp := fingerprint.Of(r, resp)
	first := Generate(fp, r, resp, prov())
	second := Generate(fp, r, resp, prov())
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated generation differs:\n%#v\n%#v", first, second)
	}
}

func TestGenerateHonorsSchemaTypes(t *testing.T) {
	r, resp := sampleResource()
	fp := fingerprint.Of(r, resp)
	fixture := Generate(fp, r, resp, prov())
	body := fixture.Body.(map[string]any)
	if _, ok := body["id"].(int); !ok {
		t.Fatalf("id should be int, got %T", body["id"])
	}
	if _, ok := body["name"].(string); !ok {
		t.Fatalf("name should be string, got %T", body["name"])
	}
	role := body["role"].(string)
	if role != "admin" && role != "member" {
		t.Fatalf("role outside enum: %v", role)
	}
	tags, ok := body["tags"].([]any)
	if !ok || len(tags) != 2 {
		t.Fatalf("tags should be a 2-element array, got %#v", body["tags"])
	}
	profile := body["profile"].(map[string]any)
	if _, ok := profile["score"].(float64); !ok {
		t.Fatalf("score should be float64, got %T", profile["score"])
	}
}

func TestErrorFixtureBindsCode(t *testing.T) {
	r := &contract.Resource{Name: "users", Method: "GET", Path: "/users/{id}"}
	resp := &contract.APIResponse{
		Status: 404, Kind: "error", Error: &contract.ErrorBody{Code: "user_not_found"},
	}
	fp := fingerprint.Of(r, resp)
	fixture := Generate(fp, r, resp, prov())
	errBody := fixture.Body.(map[string]any)["error"].(map[string]any)
	if errBody["code"] != "user_not_found" {
		t.Fatalf("unexpected error code: %v", errBody["code"])
	}
}

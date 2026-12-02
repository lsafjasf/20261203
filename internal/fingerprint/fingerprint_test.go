package fingerprint

import (
	"testing"

	"mockcontract/internal/contract"
)

func sampleUserResponse() (*contract.Resource, *contract.APIResponse) {
	r := &contract.Resource{Name: "users", Method: "GET", Path: "/users/{id}"}
	resp := &contract.APIResponse{
		Status: 200,
		Kind:   "success",
		Schema: &contract.Schema{
			Type: "object",
			Fields: []contract.Field{
				{Name: "id", Type: "integer"},
				{Name: "name", Type: "string"},
			},
		},
		Related: []contract.RelatedLink{
			{Rel: "orders", Method: "GET", Path: "/users/{id}/orders"},
		},
	}
	return r, resp
}

func TestFingerprintStableAcrossCalls(t *testing.T) {
	r, resp := sampleUserResponse()
	first := Of(r, resp)
	second := Of(r, resp)
	if first != second {
		t.Fatalf("fingerprint not stable: %s != %s", first, second)
	}
}

func TestFingerprintIgnoresFieldOrder(t *testing.T) {
	r, resp := sampleUserResponse()
	original := Of(r, resp)
	resp.Schema.Fields[0], resp.Schema.Fields[1] = resp.Schema.Fields[1], resp.Schema.Fields[0]
	if got := Of(r, resp); got != original {
		t.Fatalf("field reordering changed fingerprint: %s != %s", got, original)
	}
}

func TestFingerprintChangesOnFieldDelete(t *testing.T) {
	r, resp := sampleUserResponse()
	original := Of(r, resp)
	resp.Schema.Fields = resp.Schema.Fields[:1]
	if got := Of(r, resp); got == original {
		t.Fatal("deleting a field did not change the fingerprint")
	}
}

func TestFingerprintChangesOnTypeChange(t *testing.T) {
	r, resp := sampleUserResponse()
	original := Of(r, resp)
	resp.Schema.Fields[0].Type = "string"
	if got := Of(r, resp); got == original {
		t.Fatal("changing a field type did not change the fingerprint")
	}
}

func TestFingerprintChangesOnStatusChange(t *testing.T) {
	r, resp := sampleUserResponse()
	original := Of(r, resp)
	resp.Status = 201
	if got := Of(r, resp); got == original {
		t.Fatal("changing status code did not change the fingerprint")
	}
}

func TestFingerprintChangesOnRelatedChange(t *testing.T) {
	r, resp := sampleUserResponse()
	original := Of(r, resp)
	resp.Related[0].Path = "/users/{id}/invoices"
	if got := Of(r, resp); got == original {
		t.Fatal("changing related resource did not change the fingerprint")
	}
}

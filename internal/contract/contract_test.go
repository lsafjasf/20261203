package contract

import "testing"

func TestValidateRejectsUnknownErrorCode(t *testing.T) {
	c := &Contract{
		Version: "1.0.0",
		Resources: []Resource{{
			Name: "users", Method: "GET", Path: "/users",
			Responses: []APIResponse{
				{Status: 500, Kind: "error", Error: &ErrorBody{Code: "mystery"}},
			},
		}},
		Errors: []ErrorDesc{{Status: 404, Code: "user_not_found", Message: "x"}},
	}
	if err := c.Validate(); err == nil {
		t.Fatal("expected validation error for unknown error code")
	}
}

func TestValidateRejectsSuccessWithoutSchema(t *testing.T) {
	c := &Contract{
		Version: "1.0.0",
		Resources: []Resource{{
			Name: "users", Method: "GET", Path: "/users",
			Responses: []APIResponse{{Status: 200, Kind: "success"}},
		}},
	}
	if err := c.Validate(); err == nil {
		t.Fatal("expected validation error for success response without schema")
	}
}

func TestFindResponseAndError(t *testing.T) {
	c := &Contract{
		Version: "1.0.0",
		Resources: []Resource{{
			Name: "users", Method: "GET", Path: "/users",
			Responses: []APIResponse{
				{Status: 200, Kind: "success", Schema: &Schema{Type: "object"}},
				{Status: 404, Kind: "error", Error: &ErrorBody{Code: "nf"}},
			},
		}},
		Errors: []ErrorDesc{{Status: 404, Code: "nf", Message: "not found"}},
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, resp := c.FindResponse("GET", "/users", 404); resp == nil || resp.Error.Code != "nf" {
		t.Fatal("FindResponse did not locate the error response")
	}
	if e := c.FindError("nf"); e == nil || e.Message != "not found" {
		t.Fatal("FindError did not resolve the error description")
	}
	if _, resp := c.FindResponse("GET", "/users", 418); resp != nil {
		t.Fatal("unexpected response for unbound status")
	}
}

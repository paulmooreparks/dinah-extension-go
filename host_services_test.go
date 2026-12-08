package extension

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The two new permissions are valid, raise the release a manifest needs, and
// asking a model is effectful, so such an action runs at most once.
func TestModelAndDataPermissions(t *testing.T) {
	if !ValidPermission(PermissionModelsAsk) || !ValidPermission(PermissionDataPrivate) {
		t.Fatal("a new permission is not valid")
	}
	if !Effectful([]string{PermissionModelsAsk}) || Effectful([]string{PermissionDataPrivate}) {
		t.Fatal("asking a model must be effectful and private data must not")
	}
	if got := (Manifest{Permissions: []string{PermissionDataPrivate}}).MinimumSDK(); got != "0.2.0" {
		t.Fatalf("minimum SDK %q", got)
	}
}

// The host calls name their tools, and Ask returns a failed call's cost with
// its error.
func TestModelAndDataHostCalls(t *testing.T) {
	var tools []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req HostRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		tools = append(tools, req.Tool)
		var result any
		switch req.Tool {
		case "host.models":
			result = []Model{{Provider: "invented", Model: "small", Name: "Small", Unit: "tokens", Local: true}}
		case "host.ask":
			result = AskResult{Provider: "invented", Model: "small", Cost: Cost{Unit: "tokens", In: 5, Out: 1}, Error: "the invented model stopped"}
		case "host.data":
			result = DataResult{Names: []string{"table"}, Found: true, Document: json.RawMessage(`{"seats":4}`)}
		}
		data, _ := json.Marshal(result)
		json.NewEncoder(w).Encode(HostResponse{Result: data})
	}))
	defer srv.Close()
	h := &Host{Scope: Scope{URL: srv.URL, Token: "invented"}}
	ctx := context.Background()
	models, err := h.Models(ctx)
	if err != nil || len(models) != 1 || !models[0].Local {
		t.Fatalf("models %+v %v", models, err)
	}
	out, err := h.Ask(ctx, AskInput{Provider: "invented", Model: "small", System: "rules", Input: "{}"})
	if err == nil || out.Cost.In != 5 {
		t.Fatalf("a failed ask lost its cost or error: %+v %v", out, err)
	}
	doc, found, err := h.ReadData(ctx, "table")
	if err != nil || !found || string(doc) != `{"seats":4}` {
		t.Fatalf("read %s %v %v", doc, found, err)
	}
	if names, err := h.ListData(ctx); err != nil || len(names) != 1 {
		t.Fatalf("list %v %v", names, err)
	}
	if len(tools) != 4 || tools[0] != "host.models" || tools[1] != "host.ask" || tools[2] != "host.data" {
		t.Fatalf("tools %v", tools)
	}
}

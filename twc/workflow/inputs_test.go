package workflow

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func TestPrepareInputsDefaultsRequiredAndTypes(t *testing.T) {
	dag := &project.WorkflowDAG{Inputs: map[string]project.WorkflowInput{
		"slug":    {Type: "string", Required: true, Description: "page slug"},
		"content": {Type: "string", Default: json.RawMessage(`""`)},
		"count":   {Type: "number"},
	}}
	if _, err := PrepareInputs(dag, nil); err == nil || !strings.Contains(err.Error(), "slug") || !strings.Contains(err.Error(), "page slug") {
		t.Fatalf("missing required input should mention name+description: %v", err)
	}
	if _, err := PrepareInputs(dag, map[string]json.RawMessage{"slug": json.RawMessage(`1`)}); err == nil || !strings.Contains(err.Error(), "类型") {
		t.Fatalf("wrong type should fail: %v", err)
	}
	if _, err := PrepareInputs(dag, map[string]json.RawMessage{"slug": json.RawMessage(`"x"`), "unknown": json.RawMessage(`1`)}); err == nil || !strings.Contains(err.Error(), "未知") {
		t.Fatalf("unknown should fail: %v", err)
	}
	got, err := PrepareInputs(dag, map[string]json.RawMessage{"slug": json.RawMessage(`"x"`), "count": json.RawMessage(`3`)})
	if err != nil || string(got["slug"]) != `"x"` || string(got["content"]) != `""` || string(got["count"]) != "3" {
		t.Fatalf("prepared inputs wrong: %#v err=%v", got, err)
	}
}

func TestBuildInputAcceptsInputsRefsAndJSONLiterals(t *testing.T) {
	dag := &project.WorkflowDAG{Inputs: map[string]project.WorkflowInput{"slug": {Type: "string"}, "n": {Type: "number"}}}
	inputs, _ := PrepareInputs(dag, map[string]json.RawMessage{"slug": json.RawMessage(`"page"`), "n": json.RawMessage(`2`)})
	n := project.WorkflowNode{Inputs: map[string]json.RawMessage{
		"slug":  json.RawMessage(`"${inputs.slug}"`),
		"count": json.RawMessage(`"${inputs.n}"`),
		"lit":   json.RawMessage(`{"x":1}`),
		"plain": json.RawMessage(`"hello"`),
	}}
	out, err := buildInput(n, nil, "/p", inputs)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["slug"] != "page" || m["count"] != float64(2) || m["plain"] != "hello" || m["lit"].(map[string]any)["x"] != float64(1) {
		t.Fatalf("buildInput wrong: %s", out)
	}
}

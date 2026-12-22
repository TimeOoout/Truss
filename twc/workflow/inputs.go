// 本文件（inputs.go）：workflow 0088 输入声明 preflight（default/required/类型/未知 key）。
//
// truss: v2.5.8-alpha

package workflow

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

func workflowInputMatches(typ string, raw json.RawMessage) bool {
	var v any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return false
	}
	switch typ {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	}
	return false
}

// PrepareInputs merges defaults, rejects unknown keys/missing required/type mismatch.
func PrepareInputs(dag *project.WorkflowDAG, supplied map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	for k := range supplied {
		if _, ok := dag.Inputs[k]; !ok {
			return nil, fmt.Errorf("未知 workflow input %q", k)
		}
	}
	out := map[string]json.RawMessage{}
	for name, spec := range dag.Inputs {
		raw, ok := supplied[name]
		if !ok {
			if len(spec.Default) > 0 && strings.TrimSpace(string(spec.Default)) != "null" {
				out[name] = spec.Default
				continue
			}
			if spec.Required {
				msg := fmt.Sprintf("缺少必需 workflow input %q", name)
				if spec.Description != "" {
					msg += ": " + spec.Description
				}
				return nil, fmt.Errorf("%s", msg)
			}
			continue
		}
		if !workflowInputMatches(spec.Type, raw) {
			return nil, fmt.Errorf("workflow input %q 类型应为 %s（%s）", name, spec.Type, spec.Description)
		}
		out[name] = raw
	}
	return out, nil
}

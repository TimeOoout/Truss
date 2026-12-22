// 本文件（run_inputs.go）：0088 workflow inputs 的 HTTP→app 上下文传递。
//
// truss: v2.5.8-alpha

package httpapi

import (
	"context"
	"encoding/json"
)

type runInputsKey struct{}

func WithRunInputs(ctx context.Context, inputs map[string]json.RawMessage) context.Context {
	return context.WithValue(ctx, runInputsKey{}, inputs)
}

func RunInputsFromContext(ctx context.Context) map[string]json.RawMessage {
	in, _ := ctx.Value(runInputsKey{}).(map[string]json.RawMessage)
	return in
}

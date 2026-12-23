// 本文件（callmarker_test.go）：CR-364 wasm 延迟自订阅上下文剥离重入标记回归。
//
// truss: v2.5.9-alpha

package runtime

import (
	"context"
	"testing"
)

func TestWithoutWasmCallMarker(t *testing.T) {
	w := &Wasm{}
	ctx := WithCallDepth(context.WithValue(context.Background(), wasmCallKey{}, w), 2)
	// 自订阅延迟投递等价路径：context.WithoutCancel 保留 value，必须先剥离标记。
	stripped := WithoutWasmCallMarker(context.WithoutCancel(ctx))
	if stripped.Value(wasmCallKey{}) != nil {
		t.Fatal("WithoutWasmCallMarker 仍暴露 wasmCallKey")
	}
	if got := CallDepth(stripped); got != 2 {
		t.Fatalf("剥离标记不应丢掉调用深度: got=%d", got)
	}
	if ctx.Value(wasmCallKey{}) != w {
		t.Fatal("原 ctx 的标记不应被修改")
	}
}

// 本文件（callmarker.go）：剥离 wasm 同步调用重入标记的上下文视图（CR-364）。
//
// wasmCallKey 只应约束一次同步 Call 的能力回调；延迟到 AfterCall 的事件投递
// 若继承 context.WithoutCancel 的 value 会误带旧调用标记，被当成本实例重入。
//
// truss: v2.5.9-alpha

package runtime

import "context"

type withoutWasmCallMarker struct {
	context.Context
}

// WithoutWasmCallMarker hides wasmCallKey from ctx while preserving depth/deadline values.
func WithoutWasmCallMarker(ctx context.Context) context.Context {
	if ctx == nil {
		return nil
	}
	return withoutWasmCallMarker{Context: ctx}
}

func (c withoutWasmCallMarker) Value(key any) any {
	if _, ok := key.(wasmCallKey); ok {
		return nil
	}
	return c.Context.Value(key)
}

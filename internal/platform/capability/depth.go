// 本文件（depth.go）：事件投递深度的 context 辅助（httpapi 不直接 import runtime，避免 runtime 测试的 import cycle）。
//
// truss: v2.3.0-alpha
package capability

import "context"

type depthKey struct{}

func WithCallDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, depthKey{}, depth)
}

func CallDepth(ctx context.Context) int {
	if v, ok := ctx.Value(depthKey{}).(int); ok {
		return v
	}
	return 0
}

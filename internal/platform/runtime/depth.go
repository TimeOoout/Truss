// 本文件（depth.go）：插件→插件调用的嵌套深度上下文（M22）。
//
// 宿主通过 HTTP header X-Truss-Call-Depth 把深度传进插件；SDK 在进入工具 Run 前设置回 ctx，
// sdk.Call 再把 depth+1 传回宿主。httpapi 在入口处拒绝超过 capability.MaxPluginCallDepth 的调用。
//
// 技术路线：该深度是防失控的“约定 + 宿主门槛”，恶意插件可以不守约定；不是安全边界（权限仍靠能力与依赖边）。
//
// truss: v2.0.0-alpha

package runtime

import "context"

// CallDepthHeader 是宿主→插件与插件→宿主传递调用深度的 HTTP header。
const CallDepthHeader = "X-Truss-Call-Depth"

type callDepthKey struct{}

// WithCallDepth 把本次插件调用的嵌套深度放入 ctx。
func WithCallDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, callDepthKey{}, depth)
}

// CallDepth 返回 ctx 中的嵌套深度（0 表示最外层 workflow/宿主调用）。
func CallDepth(ctx context.Context) int {
	if v, ok := ctx.Value(callDepthKey{}).(int); ok {
		return v
	}
	return 0
}

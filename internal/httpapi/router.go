// Package httpapi 只负责 HTTP 编解码与路由分发，不承载任何业务逻辑。
//
// 这是 CONVENTIONS.md 里定下的第三条纪律：handler 只做「解码 → 调用 → 编码」，
// 业务规则一律下沉到 internal/gate、internal/scheduler 等包。
// 这样做的实际收益是：换掉 HTTP 框架时，业务代码一行都不用改。
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewRouter 构造框架对外的 HTTP 路由。
//
// 第一版只暴露健康检查与插件列表占位端点；
// 完整的 UI 契约（安装 / 调用 / 事件流）见 docs/api.md。
func NewRouter(version string) http.Handler {
	// 用 gin.New() 而不是 gin.Default()：
	// Default 会自带 Logger 中间件，把访问日志打到 stdout，
	// 我们的日志统一走 log/slog，两者混在一起会出现双份日志、格式还不一样。
	// 所以只保留 Recovery，日志中间件以后自己写。
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()

	// Recovery 保证任何 handler 里的 panic 不会打垮整个进程，
	// 而是转成 500 响应。对插件宿主来说这一条尤其重要：
	// 插件的错误不能传染给框架。
	r.Use(gin.Recovery())

	// 健康检查：给托盘、外部探活和运维用。
	// 不挂 /v1 前缀，因为它描述的是进程本身，不是业务资源。
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"version": version,
		})
	})

	// 业务接口统一挂在 /v1 下，为将来 breaking change 留出版本切换空间。
	v1 := r.Group("/v1")
	{
		// 插件列表与依赖图。
		// 现在返回空数组占位，等 internal/registry 就绪后替换。
		// 注意：这里用 []any{} 而不是 nil——nil 会被序列化成 null，
		// 前端拿到 null 还要额外判空，返回 [] 更省事。
		v1.GET("/plugins", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"plugins": []any{}})
		})

		// 安装前校验：把一批清单交给 TrussGate，拿回结构化诊断。
		// 这是「校验」能力的对外出口，安装流程后续会复用同一套规则，
		// 保证「接口里能查到的」和「安装时真正执行的」是同一份逻辑。
		v1.POST("/check", handleCheck)
	}

	return r
}

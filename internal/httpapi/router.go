// Package httpapi 只负责 HTTP 编解码与路由分发，不承载任何业务逻辑。
//
// 约束见 CONVENTIONS.md：handler 只做解码、调用、编码；业务规则一律下沉到
// internal/gate、internal/scheduler 等包。
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewRouter 构造框架对外的 HTTP 路由。
//
// 第一版只暴露健康检查与插件列表占位端点，后续按 docs/api.md 的契约扩展。
func NewRouter(version string) http.Handler {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"version": version,
		})
	})

	v1 := r.Group("/v1")
	{
		// 插件列表与依赖图（占位，等待 internal/registry 就绪）
		v1.GET("/plugins", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"plugins": []any{}})
		})
	}

	return r
}

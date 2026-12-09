package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/TimeOoout/truss/internal/gate"
	"github.com/TimeOoout/truss/internal/manifest"
)

// checkRequest 是 POST /v1/check 的请求体。
//
// 语义是「这一批插件能不能共存」，通常等于「已安装 + 准备安装」。
// 做成批量而不是单个，是因为依赖图的缺陷（环、幻影）本质上只在集合上才可见——
// 单独看一份清单永远发现不了「A 依赖 B，B 却不存在」。
type checkRequest struct {
	Manifests []*manifest.Manifest `json:"manifests" binding:"required"`
}

// checkResponse 是校验结果。
//
// OK 的语义是「没有阻塞级问题」，而不是「完全没有问题」：
// 警告（如过度声明）不会让 OK 变成 false。
type checkResponse struct {
	OK         bool                 `json:"ok"`
	Unverified bool                 `json:"unverified"`
	Violations []manifest.Violation `json:"violations"`
}

// handleCheck 执行 TrussGate 校验。
//
// 严格遵守 CONVENTIONS 第 3 条：只做解码、调用、编码，不含任何业务规则。
// 规则判断全部在 gate.Check 里，handler 换个框架也不用改。
func handleCheck(c *gin.Context) {
	var req checkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "请求体不是合法的插件清单集合: " + err.Error(),
		})
		return
	}

	res, err := gate.Check(req.Manifests)
	if err != nil {
		// 建图失败说明清单本身有结构性错误（如版本号非法）。
		// 这类问题已经由 gate.Check 记进 Violations，所以仍然返回 200，
		// 把诊断交给调用方，而不是用一个 500 把它盖掉。
		c.PureJSON(http.StatusOK, checkResponse{
			OK:         false,
			Unverified: res.Unverified,
			Violations: nonNil(res.Violations),
		})
		return
	}

	c.PureJSON(http.StatusOK, checkResponse{
		OK:         !res.Blocking(),
		Unverified: res.Unverified,
		Violations: nonNil(res.Violations),
	})
}

// nonNil 保证 JSON 里出现的是 [] 而不是 null。
//
// 前端拿到 null 还要额外判空；返回空数组可以让调用方直接遍历。
func nonNil(vs []manifest.Violation) []manifest.Violation {
	if vs == nil {
		return []manifest.Violation{}
	}
	return vs
}

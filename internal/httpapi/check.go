package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/TimeOoout/truss/internal/gate"
	"github.com/TimeOoout/truss/internal/manifest"
)

// maxCheckBody 限制请求体大小（1 MiB）。
//
// 一次校验的输入是一批清单，正常只有几十 KB。设上限是为了防止
// 畸形请求把内存吃掉——HTTP 服务暴露给本机界面，但也不该无限信任输入。
const maxCheckBody = 1 << 20

// checkRequest 是 POST /v1/check 的请求体。
//
// 语义是「这一批插件能不能共存」，通常等于「已安装 + 准备安装」。
// 做成批量而不是单个，是因为依赖图的缺陷（环、幻影）本质上只在集合上才可见——
// 单独看一份清单永远发现不了「A 依赖 B，B 却不存在」。
type checkRequest struct {
	Manifests []*manifest.Manifest `json:"manifests"`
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
func handleCheck(w http.ResponseWriter, r *http.Request) {
	// 限制读取大小，避免超大请求体。
	body := http.MaxBytesReader(w, r.Body, maxCheckBody)

	dec := json.NewDecoder(body)

	// 拒绝未知字段：LLM 生成请求体时最容易把字段名拼错，
	// 宽松解析会让这类错误静默通过，最后以「什么都没发生」的形式呈现。
	dec.DisallowUnknownFields()

	var req checkRequest
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "请求体不是合法的插件清单集合: " + err.Error(),
		})
		return
	}

	// 显式区分「没传字段」和「传了空数组」：
	// 前者是用法错误，后者是合法的（空集合没有任何违规）。
	if req.Manifests == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "缺少 manifests 字段",
		})
		return
	}

	res, err := gate.Check(req.Manifests)
	if err != nil {
		// 建图失败说明清单本身有结构性错误（如版本号非法）。
		// 这类问题已经由 gate.Check 记进 Violations，所以仍然返回 200，
		// 把诊断交给调用方，而不是用一个 500 把它盖掉。
		writeJSON(w, http.StatusOK, checkResponse{
			OK:         false,
			Unverified: res.Unverified,
			Violations: nonNil(res.Violations),
		})
		return
	}

	writeJSON(w, http.StatusOK, checkResponse{
		OK:         !res.Blocking(),
		Unverified: res.Unverified,
		Violations: nonNil(res.Violations),
	})
}

// nonNil 保证 JSON 里出现的是 [] 而不是 null。
//
// 调用方拿到 null 还要额外判空；返回空数组可以直接遍历。
func nonNil(vs []manifest.Violation) []manifest.Violation {
	if vs == nil {
		return []manifest.Violation{}
	}
	return vs
}

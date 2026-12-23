// 本文件（repair.go）：/v1/repair 端点，返回修复计划与修好的清单。
//
// 把计划与结果一起返回：调用方既能读人话（ops），也能直接使用（repaired）；status 三档说明结论强度，避免把“没查”当成“通过”。
//
// truss: v1.0.9-beta.2

package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/contract/repair"
)

// repairRequest 是 POST /v1/repair 的请求体。
//
// Budget 语义：0 或不传 = 不限制预算（只用于实验对照）；
// 正数 = 总代价上限，超出则该方案判为不可行。
type repairRequest struct {
	Manifests []*manifest.Manifest `json:"manifests"`
	Budget    int                  `json:"budget"`
}

// repairResponse 是修复结果。
//
// 把「计划」和「修复后的清单」一起返回，是为了让调用方既能看人话
// （ops 列表），又能直接拿去用（repaired），不必自己再执行一遍计划。
type repairResponse struct {
	// Feasible 表示方案是否可用：没有遗留的阻塞问题，且代价不超过预算。
	// 注意它和 Plan.Unresolved 的区别：超预算时 Unresolved 为空但 Feasible 为 false。
	Feasible bool `json:"feasible"`

	// Status 用一句话说明这次结论的强度，避免调用方只盯着 feasible 一个布尔值：
	//
	//	verified        全部校验执行完毕，且方案可行
	//	structural_only 有清单缺 observed，G-004/5/6 没执行（"没报错"不等于"查过了"）
	//	unverified      方案不可行，结论不可依赖
	Status string `json:"status"`

	// Unverified 与 Status 表达同一件事，保留布尔形式方便客户端判断。
	Unverified bool `json:"unverified"`

	Plan repair.Plan `json:"plan"`

	Before []manifest.Violation `json:"beforeViolations"`
	After  []manifest.Violation `json:"afterViolations"`
	Fixed  []*manifest.Manifest `json:"repaired"`
}

// handleRepair 执行带预算的贪心修复。
//
// 与 /v1/check 的分工：check 只判定，repair 判定 + 出修复方案。
// 两者共用同一套 Gate 规则，所以「修复完能不能过校验」是自洽的。
func handleRepair(w http.ResponseWriter, r *http.Request) {
	// 默认预算封顶，避免 budget=0 的指数级修复把宿主 CPU 吃满。
	body := http.MaxBytesReader(w, r.Body, maxBody)

	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	var req repairRequest
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "请求体不合法: " + err.Error(),
		})
		return
	}
	if req.Manifests == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "缺少 manifests 字段",
		})
		return
	}
	if req.Budget < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "budget 不能为负数",
		})
		return
	}
	if tooManyManifests(w, len(req.Manifests)) {
		return
	}
	if req.Budget == 0 {
		req.Budget = 2000
	} // CPU 工作量封顶，防无限预算请求

	res, err := repair.Repair(req.Manifests, repair.Config{Budget: req.Budget})
	if err != nil {
		// 走到这里说明清单本身结构性错误（版本号非法等），连图都建不起来。
		// 这属于请求内容问题，用 400 而不是 500。
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "无法修复: " + err.Error(),
		})
		return
	}

	fixed := res.Manifests
	if fixed == nil {
		fixed = []*manifest.Manifest{}
	}

	feasible := res.Plan.Feasible()
	status := "verified"
	switch {
	case !feasible:
		status = "unverified"
	case res.Unverified:
		status = "structural_only"
	}

	writeJSON(w, http.StatusOK, repairResponse{
		Feasible:   feasible,
		Status:     status,
		Unverified: res.Unverified,
		Plan:       res.Plan,
		Before:     nonNil(res.Before),
		After:      nonNil(res.After),
		Fixed:      fixed,
	})
}

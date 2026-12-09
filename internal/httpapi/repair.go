package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/repair"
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
	// Feasible 表示方案是否既在预算内、又没有遗留问题。
	// 注意它和 Plan.Unresolved 的区别：超预算时 Unresolved 为空但 Feasible 为 false。
	Feasible bool `json:"feasible"`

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

	writeJSON(w, http.StatusOK, repairResponse{
		Feasible: res.Plan.Feasible(),
		Plan:     res.Plan,
		Before:   nonNil(res.Before),
		After:    nonNil(res.After),
		Fixed:    fixed,
	})
}

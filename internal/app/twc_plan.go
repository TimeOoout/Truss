// 本文件（twc_plan.go）：TWC planner 的宿主适配与 L1 校验反馈循环（M22 后续）。
//
// 职责：用 scheduler.CallByName 调 SDK 插件工具 TwcPlan；把候选写入临时项目目录跑 twc/project 的 CheckProjectDir；
// 有问题时把 Violation 反馈给 planner 有限次重试。候选不落地到真实项目——写文件由宿主在外部另行确认（当前未接）。
//
// truss: v2.0.0-alpha
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/twc/planner"
	"github.com/TimeOoout/truss/twc/project"
)

const maxPlannerAttempts = 3

// planTWC 调 provider（已安装插件短名）执行 TwcPlan；校验失败时最多尝试 MaxAttempts 次（默认 2，上限 3）。
func (s *stack) planTWC(ctx context.Context, provider string, req planner.Request) (planner.Response, []project.Violation, error) {
	var last planner.Response
	var lastVs []project.Violation
	if provider == "" {
		return last, nil, fmt.Errorf("TWC planner provider 不能为空")
	}
	attempts := req.Limits.MaxAttempts
	if attempts <= 0 {
		attempts = 2
	}
	if attempts > maxPlannerAttempts {
		attempts = maxPlannerAttempts
	}
	sched := s.schedNow()
	if sched == nil {
		return last, nil, fmt.Errorf("调度器未就绪")
	}
	for i := 0; i < attempts; i++ {
		rawReq, err := json.Marshal(req)
		if err != nil {
			return last, nil, err
		}
		raw, err := sched.CallByName(ctx, provider, planner.ToolName, rawReq)
		if err != nil {
			return last, lastVs, fmt.Errorf("调用 TWC planner %s.%s 失败: %w", provider, planner.ToolName, err)
		}
		var resp planner.Response
		if err := json.Unmarshal(raw, &resp); err != nil {
			return last, lastVs, fmt.Errorf("planner 响应不是合法 JSON: %w", err)
		}
		if rw := strings.TrimSpace(req.Workflow); rw != "" {
			// 请求明确指定目标时以请求为准，防止 provider 把候选写到别的 workflow。
			resp.Candidate.WorkflowID = rw
		}
		last = resp
		lastVs = s.validateTWCCandidateFull(resp.Candidate)
		errors := 0
		for _, v := range lastVs {
			if v.Severity == project.SeverityError {
				errors++
			}
		}
		if errors == 0 {
			return resp, lastVs, nil
		}
		for _, v := range lastVs {
			b, _ := json.Marshal(v)
			req.Violations = append(req.Violations, json.RawMessage(b))
		}
	}
	return last, lastVs, fmt.Errorf("TWC planner 候选未通过 L1 检查（尝试 %d 次）", attempts)
}

// validateTWCCandidate 把候选写到临时 truss.project/ 下并跑同一个 CheckProjectDir（不在真实项目写任何东西）。
func validateTWCCandidate(c planner.Candidate) []project.Violation {
	dir, err := os.MkdirTemp("", "truss-twc-plan-*")
	if err != nil {
		return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: "临时目录创建失败: " + err.Error()}}
	}
	defer os.RemoveAll(dir)
	pj := filepath.Join(dir, project.DirName)
	if err := os.MkdirAll(pj, 0o755); err != nil {
		return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: err.Error()}}
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), c.Project, 0o644); err != nil {
		return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: err.Error()}}
	}
	if err := os.MkdirAll(filepath.Join(pj, "workflows"), 0o755); err != nil {
		return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: err.Error()}}
	}
	wfID := strings.TrimSpace(c.WorkflowID)
	if wfID == "" {
		wfID = "default"
	}
	rel, rerr := project.WorkflowRelPath(wfID)
	if rerr != nil {
		return []project.Violation{{RuleID: "P-023", Severity: project.SeverityError, Path: "planner", Message: rerr.Error()}}
	}
	if err := os.WriteFile(filepath.Join(pj, filepath.FromSlash(rel)), c.Workflow, 0o644); err != nil {
		return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: err.Error()}}
	}
	if len(c.GapPlugins) > 0 {
		gapDir := filepath.Join(pj, "gap-plugins")
		if err := os.MkdirAll(gapDir, 0o755); err != nil {
			return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: err.Error()}}
		}
		for i, g := range c.GapPlugins {
			if err := os.WriteFile(filepath.Join(gapDir, fmt.Sprintf("gap-%d.json", i)), g, 0o644); err != nil {
				return []project.Violation{{RuleID: "P-000", Severity: project.SeverityError, Path: "planner", Message: err.Error()}}
			}
		}
	}
	return project.CheckProjectDir(pj).Violations
}

// resolveTWCProvider 解析 planner provider（归一化成插件短名）。
// 优先级：显式参数 > project.twc.planner > workspace.twc.planner > TRUSS_TWC_PLANNER。
func (s *stack) resolveTWCProvider(explicit string) string {
	raw := strings.TrimSpace(explicit)
	if raw == "" && s.proj != nil && s.proj.TWC != nil {
		raw = strings.TrimSpace(s.proj.TWC.Planner)
	}
	if raw == "" && s.ws != nil && s.ws.TWC != nil {
		raw = strings.TrimSpace(s.ws.TWC.Planner)
	}
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("TRUSS_TWC_PLANNER"))
	}
	if raw == "" {
		return ""
	}
	if i := strings.LastIndex(raw, "/"); i >= 0 {
		raw = raw[i+1:]
	}
	return raw
}

// planTWCHTTP 是 httpapi 调用的形状：返回 response + violations；失败也带 result 供诊断。
// provider 为空时按 project > workspace > TRUSS_TWC_PLANNER 解析；apply=true 且候选通过 L1 后写回真实项目。
func (s *stack) planTWCHTTP(ctx context.Context, provider string, req planner.Request, apply bool, dir string) (any, error) {
	// 未指定目标 workflow 时，从已有目标项目唯一 workflow 取得 id；多个 workflow 必须显式选择。
	if strings.TrimSpace(req.Workflow) == "" {
		target := strings.TrimSpace(dir)
		if target == "" {
			target = s.projectRootDir()
		}
		if target != "" {
			if pjDir, ferr := project.FindProjectRoot(target); ferr == nil {
				wf, rerr := project.ResolveWorkflowForWrite(pjDir, "")
				if rerr != nil {
					return nil, rerr
				}
				req.Workflow = wf.ID
			}
		}
	}
	provider = s.resolveTWCProvider(provider)
	if provider == "" {
		return nil, fmt.Errorf("%w（请求 provider / project.twc.planner / workspace.twc.planner / TRUSS_TWC_PLANNER 都为空）", httpapi.ErrProviderRequired)
	}
	resp, vs, err := s.planTWC(ctx, provider, req)
	out := map[string]any{"response": resp, "violations": vs}
	if err != nil {
		return out, err
	}
	if apply {
		info, aerr := s.applyTWCCandidate(dir, resp.Candidate)
		out["applied"] = aerr == nil
		out["applyResult"] = info
		if aerr != nil {
			return out, aerr
		}
	}
	return out, nil
}

// installedManifests 读取已安装清单（与 runProject 同一来源）供候选的激活检查使用。
func (s *stack) installedManifests() []*manifest.Manifest {
	var out []*manifest.Manifest
	if s.reg == nil {
		return out
	}
	for _, rec := range s.reg.List() {
		m, _, err := manifest.Parse(rec.Manifest)
		if err == nil && m != nil {
			out = append(out, m)
		}
	}
	return out
}

// validateTWCCandidateFull = L1 project check（临时目录）+ 激活检查 P-018（引用插件已安装/版本/硬依赖闭包）。
// 候选不携带插件清单：gate.Check（清单间 G-*）不在候选校验层重复；安装期 CheckInstall 已覆盖结构/依赖/能力规则。
func (s *stack) validateTWCCandidateFull(c planner.Candidate) []project.Violation {
	vs := validateTWCCandidate(c)
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return vs
		}
	}
	spec, _ := project.ParseProjectSpec(c.Project)
	dag, _ := project.ParseWorkflowDAG(c.Workflow)
	if spec == nil || dag == nil {
		return vs
	}
	wfID := strings.TrimSpace(c.WorkflowID)
	if wfID == "" {
		wfID = "default"
	}
	rel, rerr := project.WorkflowRelPath(wfID)
	if rerr != nil {
		rel = "workflow.json"
	}
	return append(vs, project.CheckActivationAt(spec, dag, s.installedManifests(), rel)...)
}

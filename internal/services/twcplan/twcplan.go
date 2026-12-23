// 本文件（twcplan.go）：TWC planner 调用、候选 L1/激活校验与有限重试；依赖通过函数端口注入。
//
// truss: v2.5.8-alpha

package twcplan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/twc/planner"
	"github.com/TimeOoout/truss/twc/project"
)

// ErrSchedulerNotReady 表示宿主调度器尚未就绪（Call 端口返回它时保持原始错误文本）。
var ErrSchedulerNotReady = errors.New("调度器未就绪")

// Service 依赖调用方注入的 planner 调用端口和已安装清单端口。
type Service struct {
	Call               func(ctx context.Context, provider string, raw []byte) ([]byte, error)
	InstalledManifests func() []*manifest.Manifest
}

const maxPlannerAttempts = 3

// planTWC 调 provider（已安装插件短名）执行 TwcPlan；校验失败时最多尝试 MaxAttempts 次（默认 2，上限 3）。
func (s *Service) Plan(ctx context.Context, provider string, req planner.Request) (planner.Response, []project.Violation, error) {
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
	if s.Call == nil {
		return last, nil, ErrSchedulerNotReady
	}
	for i := 0; i < attempts; i++ {
		rawReq, err := json.Marshal(req)
		if err != nil {
			return last, nil, err
		}
		raw, err := s.Call(ctx, provider, rawReq)
		if err != nil {
			if errors.Is(err, ErrSchedulerNotReady) {
				return last, lastVs, err
			}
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
func ValidateCandidate(c planner.Candidate) []project.Violation {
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

// ResolveProvider 解析 planner provider（归一化成插件短名）。
// 优先级：显式参数 > project.twc.planner > TRUSS_TWC_PLANNER。
func ResolveProvider(explicit, projectPlanner string) string {
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		raw = strings.TrimSpace(projectPlanner)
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

// validateTWCCandidateFull = L1 project check（临时目录）+ 激活检查 P-018（引用插件已安装/版本/硬依赖闭包）。
// 候选不携带插件清单：gate.Check（清单间 G-*）不在候选校验层重复；安装期 CheckInstall 已覆盖结构/依赖/能力规则。
func (s *Service) validateTWCCandidateFull(c planner.Candidate) []project.Violation {
	vs := ValidateCandidate(c)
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
	var installed []*manifest.Manifest
	if s.InstalledManifests != nil {
		installed = s.InstalledManifests()
	}
	return append(vs, project.CheckActivationAt(spec, dag, installed, rel)...)
}

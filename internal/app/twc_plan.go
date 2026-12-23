// 本文件（twc_plan.go）：app 对 internal/services/twcplan 的 HTTP/provider 适配与依赖端口接线。
//
// planner 重试、候选 L1/激活校验、真实写回/回滚都在 internal/services/twcplan；这里只解析
// HTTP 入口的默认 workflow/provider，并把 scheduler/registry 能力注入 twcplan.Service。
//
// truss: v2.5.8-alpha
package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/services/twcplan"
	"github.com/TimeOoout/truss/twc/planner"
	"github.com/TimeOoout/truss/twc/project"
)

func (s *stack) twcPlanService() *twcplan.Service {
	return &twcplan.Service{
		Call: func(ctx context.Context, provider string, raw []byte) ([]byte, error) {
			sched := s.schedNow()
			if sched == nil {
				return nil, twcplan.ErrSchedulerNotReady
			}
			return sched.CallByName(ctx, provider, planner.ToolName, raw)
		},
		InstalledManifests: s.installedManifests,
	}
}

func (s *stack) planTWC(ctx context.Context, provider string, req planner.Request) (planner.Response, []project.Violation, error) {
	return s.twcPlanService().Plan(ctx, provider, req)
}

func (s *stack) resolveTWCProvider(explicit string) string {
	projectPlanner := ""
	if spec := s.projectSpec(); spec != nil && spec.TWC != nil {
		projectPlanner = spec.TWC.Planner
	}
	return twcplan.ResolveProvider(explicit, projectPlanner)
}

func (s *stack) applyTWCCandidate(dir string, c planner.Candidate) (map[string]any, error) {
	root := strings.TrimSpace(dir)
	if root == "" {
		root = s.projectRootDir()
	}
	return s.twcPlanService().Apply(root, c)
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

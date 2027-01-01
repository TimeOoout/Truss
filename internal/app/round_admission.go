// 本文件（round_admission.go）：app 的 run 准入适配（credentials 从 HTTP context 取，再交 roundhost）。
//
// workflow 用本次 run 实际解析出的 workflow id（而非请求里的原始值）参与准入比对（CR-390）。
//
// truss: v2.7.10-alpha
package app

import (
	"context"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/services/roundhost"
)

func (s *stack) checkRoundRunAdmission(ctx context.Context, projectRoot, workflow string) error {
	creds := httpapi.RoundCredentialsFromContext(ctx)
	return roundhost.CheckRunAdmission(projectRoot, s.dataDir, roundhost.RunCredentials{RoundID: creds.RoundID, Fencing: creds.Fencing, Workflow: workflow})
}

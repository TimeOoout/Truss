// 本文件（round_admission.go）：app 的 run 准入适配（credentials 从 HTTP context 取，再交 roundhost）。
//
// truss: v2.5.8-alpha
package app

import (
	"context"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/services/roundhost"
)

func (s *stack) checkRoundRunAdmission(ctx context.Context, projectRoot string) error {
	creds := httpapi.RoundCredentialsFromContext(ctx)
	return roundhost.CheckRunAdmission(projectRoot, s.dataDir, roundhost.RunCredentials{RoundID: creds.RoundID, Fencing: creds.Fencing})
}

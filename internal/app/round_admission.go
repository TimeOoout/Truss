// 本文件（round_admission.go）：run 准入读取项目 active round，要求匹配 roundId+fencing（0082 I11）。
//
// run 准入直接读宿主 dataDir 下的 rounds.json（与 round.Store 同一路径）；不再回退本地 .truss。
//
// truss: v2.5.7-alpha
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/twc/round"
)

func (s *stack) checkRoundRunAdmission(ctx context.Context, projectRoot string) error {
	if s.dataDir == "" {
		return nil
	}
	store, err := round.OpenStore(projectRoot, s.dataDir)
	if err != nil {
		return err
	}
	st, err := store.State()
	if err != nil {
		return fmt.Errorf("读取 round 状态失败: %w", err)
	}
	if st.Round == nil || st.Round.Status != "started" || time.Now().After(st.Round.LeaseExpiresAt) {
		return nil
	}
	creds := httpapi.RoundCredentialsFromContext(ctx)
	if creds.RoundID == st.Round.ID && creds.Fencing == st.Round.FencingToken {
		return nil
	}
	return fmt.Errorf("项目有活动 round %s；请先 finish round，或携带匹配的 roundId+fencing 启动 run", st.Round.ID)
}

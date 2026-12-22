// 本文件（admission.go）：run 准入读取项目 active round，要求匹配 roundId+fencing（0082 I11）。
//
// 直接读宿主 dataDir 下的 round.Store（与 CLI/host 同一份 rounds.json）；不回退项目本地 .truss。
//
// truss: v2.5.8-alpha

package roundhost

import (
	"fmt"
	"time"

	"github.com/TimeOoout/truss/twc/round"
)

// RunCredentials 是 HTTP/CLI 进入 run 时携带的 round 凭据。
type RunCredentials struct {
	RoundID string
	Fencing uint64
}

// CheckRunAdmission enforces active round credentials for a run.
func CheckRunAdmission(projectRoot, dataDir string, creds RunCredentials) error {
	if dataDir == "" {
		return nil
	}
	store, err := round.OpenStore(projectRoot, dataDir)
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
	if creds.RoundID == st.Round.ID && creds.Fencing == st.Round.FencingToken {
		return nil
	}
	return fmt.Errorf("项目有活动 round %s；请先 finish round，或携带匹配的 roundId+fencing 启动 run", st.Round.ID)
}

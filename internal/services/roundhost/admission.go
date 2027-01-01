// 本文件（admission.go）：run 准入读取项目 active round，要求匹配 roundId+fencing+workflow（0082 I11 / CR-390）。
//
// 直接读宿主 dataDir 下的 round.Store（与 CLI/host 同一份 rounds.json）；不回退项目本地 .truss。
//
// truss: v2.7.10-alpha

package roundhost

import (
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/round"
)

// RunCredentials 是 HTTP/CLI 进入 run 时携带的 round 凭据。
type RunCredentials struct {
	RoundID  string
	Fencing  uint64
	Workflow string // 本次 run 实际解析出的 workflow id；必须与 active round 的 workflow 一致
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
	if creds.RoundID != st.Round.ID || creds.Fencing != st.Round.FencingToken {
		return fmt.Errorf("项目有活动 round %s；请先 finish round，或携带匹配的 roundId+fencing 启动 run", st.Round.ID)
	}
	// CR-390：round 凭据只在同一 work unit（workflow）内有效；跨 workflow 复用会让
	// round journal 的 run 绑定失真（run 记到不属于它的 round 上）。
	if wf := strings.TrimSpace(creds.Workflow); wf != strings.TrimSpace(st.Round.Workflow) {
		return fmt.Errorf("项目活动 round %s 属于 workflow %q，本次 run 的 workflow 为 %q；拒绝跨 workflow 复用 round 凭据（请先 finish round，或运行与该 round 匹配的 workflow）", st.Round.ID, st.Round.Workflow, wf)
	}
	return nil
}

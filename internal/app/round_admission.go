// 本文件（round_admission.go）：run 准入读取项目 active round，要求匹配 roundId+fencing（0082 I11）。
//
// 当前先兼容 rounds.json 存储；后续切片再把 round 状态迁入 Host。
//
// truss: v2.5.7-alpha
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/twc/project"
)

func (s *stack) checkRoundRunAdmission(ctx context.Context, projectRoot string) error {
	var raw []byte
	var err error
	if s.dataDir != "" {
		id := projectIDFor(filepath.Join(projectRoot, project.DirName))
		raw, err = os.ReadFile(filepath.Join(s.dataDir, "projects", id, "rounds.json"))
	} else {
		raw, err = os.ReadFile(filepath.Join(projectRoot, ".truss", "rounds.json"))
	}
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var st struct {
		Round *struct {
			ID             string    `json:"id"`
			Status         string    `json:"status"`
			FencingToken   uint64    `json:"fencingToken"`
			LeaseExpiresAt time.Time `json:"leaseExpiresAt"`
		} `json:"round"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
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

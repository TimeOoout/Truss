// 本文件（activity.go）：app 对 host.PublishActivity 的 activeRun 端口适配。
//
// 快照结构、活动 round 读取与原子写 activity.json 在 internal/host。
//
// truss: v2.5.8-alpha
package app

import "github.com/TimeOoout/truss/internal/host"

func (s *stack) publishActivity(pc *projectContext, generation uint64) {
	if pc == nil || s.dataDir == "" {
		return
	}
	activeRunID := ""
	s.runStateMu.Lock()
	for id, sc := range s.activeRuns {
		if canonicalProjectDir(sc.projectRoot) == canonicalProjectDir(pc.Root) {
			activeRunID = id
			break
		}
	}
	s.runStateMu.Unlock()
	host.PublishActivity(s.dataDir, pc.ID, pc.Root, activeRunID, generation)
}

// 本文件（workflow_decisions.go）：app 的 run decision 回答入口薄适配。
//
// decision 等待事务、答案文件与 RoundJournal 写入在 internal/services/runhost.Interactor/AnswerRun。
//
// truss: v2.5.8-alpha
package app

import "github.com/TimeOoout/truss/internal/services/runhost"

// answerRun 由宿主 HTTP/CLI 调用：向等待中的 run 写入一个字符串答案。
func (s *stack) answerRun(runID, node, answer string) error {
	return runhost.AnswerRun(s.runStore(), runID, node, answer)
}

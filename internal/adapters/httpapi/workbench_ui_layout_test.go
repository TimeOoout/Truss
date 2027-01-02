// 本文件（workbench_ui_layout_test.go）：0117 工作台静态资源约束——
// Logs 左右分栏/窄屏堆叠、Hooks 分组导航与宽编辑区（textarea 全宽、最小高度 240px、
// 自动增高/固定保存栏）、Workflow 用途说明、本机免登录标识与 17 个 hook key 均已落到
// 内嵌 HTML/CSS/JS。运行期行为见 workbench_logs_ui_test.go、workbench_hooks_ui_test.go、
// workbench_local_ui_test.go 与 workbench_details_ui_test.go。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"strings"
	"testing"
)

func TestWorkbenchAssets0117LayoutAndCopy(t *testing.T) {
	html, err := workbenchAssets.ReadFile("workbench_assets/workbench.html")
	if err != nil {
		t.Fatal(err)
	}
	css, err := workbenchAssets.ReadFile("workbench_assets/workbench.css")
	if err != nil {
		t.Fatal(err)
	}
	js, err := workbenchAssets.ReadFile("workbench_assets/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	htmlText, cssText, jsText := string(html), string(css), string(js)

	// HTML：本机免登录标识与严格模式登录/退出控件都保留在页面骨架中。
	for _, want := range []string{
		`id="local-noauth"`, `data-i18n="localNoAuthBadge"`, `id="signin"`, `id="app"`, `id="logout"`,
		`id="signin" class="signin" hidden`, `id="booting"`,
		`id="token-form"`, `id="auto-toggle"`, `id="toast"`, `/workbench/workbench.css`, `/workbench/workbench.js`,
	} {
		if !strings.Contains(htmlText, want) {
			t.Fatalf("workbench.html missing %q", want)
		}
	}

	// CSS：Logs 左右分栏（左 3fr / 右 2fr ≈ 60/40）且窄屏上下堆叠。
	for _, want := range []string{
		`.logs-split{display:grid;grid-template-columns:minmax(0,3fr) minmax(0,2fr);gap:16px;align-items:start}`,
		`.log-list{display:block;max-height:calc(100vh - 320px);min-height:180px;overflow:auto}`,
		`@media(max-width:1180px){`,
		`.logs-split{grid-template-columns:1fr}`,
		`.log-detail-panel{position:static}`,
		`.log-entry[aria-selected="true"]`,
	} {
		if !strings.Contains(cssText, want) {
			t.Fatalf("workbench.css missing logs layout rule %q", want)
		}
	}
	// CSS：Hooks 宽编辑区、240px 最小高度、自动增高锚点与固定操作栏、整页主题变量。
	for _, want := range []string{
		`.hooks-split{display:grid;grid-template-columns:minmax(230px,280px) minmax(0,1fr);gap:16px;align-items:start}`,
		`.hook-template{display:block;width:100%;min-height:240px;resize:vertical;`,
		`font-family:"Cascadia Code",Consolas,monospace`,
		`.hook-editor-bar{position:sticky;top:0;`,
		`.hook-nav-item.active`,
		`.local-noauth{`,
		`.booting{min-height:100vh;`,
		`.workflow-purpose{`,
		`.run-table-foot{`,
		`.run-detail-state{`,
		`.run-detail-loading::before{`,
		`:root[data-theme=dark]`,
	} {
		if !strings.Contains(cssText, want) {
			t.Fatalf("workbench.css missing 0117 style %q", want)
		}
	}

	// JS：17 个 hook key 全部分组并带中英文说明；未知 key 归入其他。
	hookKeys := []string{
		"sessionStartIntro", "sessionStartWorkflows", "sessionStartOwnedRound", "sessionStartInheritedRound",
		"sessionStartOtherWriteRound", "sessionStartReadRounds", "sessionStartGoal",
		"preToolNoRound", "preToolOtherOwner", "preToolGoalStageMismatch", "postToolVerify",
		"stopRoundOpen", "stopGoalBlocked", "stopGoalExhausted", "stopGoalDone", "stopGoalHalted", "stopGoalHostError",
	}
	for _, key := range hookKeys {
		if !strings.Contains(jsText, key+": { en:[") {
			t.Fatalf("workbench.js missing hook meta for %q", key)
		}
	}
	for _, want := range []string{
		`hookGroupSessionStart`, `hookGroupPreEdit`, `hookGroupPostEdit`, `hookGroupStopGoal`, `hookGroupOther`,
		`data-hook-group=`, `data-hook-select=`, `hook-char-count`, `data-hook-source=`, `hook-dirty-flag`,
		`id="hook-save"`, `id="hook-reset"`, `data-hook-param=`,
		`workflowPurposeMissing`, `workflow-purpose`, `w.description`, `workflowPurpose`,
		`http.request`, `hideHttp`, `logHideHttp`, `data-log-key`, `logExplanation`, `localNoAuth`, `applyLocalMode`,
		`Local no-login`, `本机免登录`, `recoverSessionAfter401`, `sessionRecovered`, `hookDiscardConfirm`,
		`hookByteLength`, `logRedactAssetPath`, `logRedactValue`, `refreshMe`, `csrfRefreshed`, `needsAuthRecovery`,
		`data-run-detail=`, `run-detail-loading`, `data-action="load-more-runs"`, `runDetailLoading`, `runDetailLoadFail`,
		`runShowing`, `runsRenderedSig`, `runSummarySignature`,
	} {
		if !strings.Contains(jsText, want) {
			t.Fatalf("workbench.js missing 0117 marker %q", want)
		}
	}

	// 内嵌资源不引用外部 CDN/字体/脚本（CSP default-src 'self'）。
	for _, forbidden := range []string{`http://`, `https://`, `//cdn`} {
		if strings.Contains(htmlText, forbidden) || strings.Contains(cssText, forbidden) {
			t.Fatalf("embedded workbench HTML/CSS must not reference external URL %q", forbidden)
		}
	}
}

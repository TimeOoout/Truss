(() => {
  "use strict";
  window.addEventListener("error", (e) => {
    try {
      let pre = document.getElementById("boot-error");
      if (!pre) { pre = document.createElement("pre"); pre.id = "boot-error"; document.body.appendChild(pre); }
      pre.style.cssText = "position:fixed;left:16px;top:16px;z-index:99999;color:#fff;background:#8b0000;padding:12px;white-space:pre-wrap;max-width:90vw";
      pre.textContent = "Workbench JS error: " + e.message + " @ " + (e.filename || "") + ":" + e.lineno + ":" + e.colno;
    } catch {}
  });
  window.addEventListener("unhandledrejection", (e) => {
    try {
      let pre = document.getElementById("boot-error");
      if (!pre) { pre = document.createElement("pre"); pre.id = "boot-error"; document.body.appendChild(pre); }
      pre.style.cssText = "position:fixed;left:16px;top:16px;z-index:99999;color:#fff;background:#8b0000;padding:12px;white-space:pre-wrap;max-width:90vw";
      pre.textContent = "Workbench JS rejection: " + (e.reason && (e.reason.stack || e.reason.message) || e.reason);
    } catch {}
  });
  const $ = (s, root = document) => root.querySelector(s);
  const $$ = (s, root = document) => [...root.querySelectorAll(s)];
  const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
  const state = { view: "overview", me: null, snap: null, logQuery: "", logLevel: "", logProject: "", logHideHttp: true, logSelected: "", lang: "en", autoRefresh: true, openRun: "", runLimit: 50, runDetails: {}, runOpenIds: {}, runsRenderedSig: "", journals: {}, hookProjectId: "", hookScope: "project", hookData: null, hookLoading: "", hookLoadedKey: "", hookError: "", hookDirty: false, hookActiveKey: "", signin: {key:"signinDefault", vars:{}, error:false} };
  const dict = {
    en: {
      signinEyebrow:"LOCAL ADMIN CONSOLE", signinTitle:"Sign in to Truss Workbench",
      signinDefault:"Run truss workbench to open a ticket-signed page, or enter from a workstation entry.",
      signinHint:"First entry needs a one-time ticket exchanged for a truss_workbench HttpOnly session. This page never auto-issues a ticket and never stores the admin token.",
      signinTokenError:"Token login failed", manualLabel:"Manual token fallback (login exchange only)", login:"Sign in",
      signinPlaceholder:"Paste <data>/admin.token", signinTicketError:"Invalid, used or expired sign-in ticket. Run truss workbench again.",
      signinExpired:"Session expired. Run truss workbench again or use the token fallback.", signinLoggedOut:"Signed out of the workbench.", signinNoCookie:"Run truss workbench, or use the token fallback below.",
      signinRefreshErr:"Unable to refresh", signingOut:"Signing out…", mainEyebrow:"TRUSS / WORKBENCH", loading:"Loading…", refresh:"Refresh",
      connected:"CONNECTED", activeBadge:"{n} ACTIVE", activeBadgeLower:"{n} active", viewAll:"View all →", signOut:"Sign out", themeToggle:"Light / Dark", langToggle:"English / 中文",
      title_overview:"Overview", title_logs:"Log viewer", title_projects:"Projects", title_choreographer:"Workflow choreographer", title_runs:"Workflow runs", title_rounds:"Rounds & journal", title_plugins:"Plugin manager", title_build:"Build plugins", title_goals:"Goals & approvals",
      projects:"Projects", plugins:"Plugins", workflowRuns:"Workflow runs", rounds:"Rounds", registeredHint:"registered / runtime contexts", installedHint:"installed", active:"{n} active", roundsHint:"project states with rounds.json",
      activeRecentRuns:"Active / recent runs", noActiveRun:"No active run.", inspectRunHistory:"Inspect run history", recentRounds:"Recent rounds", noRoundState:"No round state found under dataDir.",
      workspace:"Workspace", version:"Version", dataDirectory:"Data directory", goals:"Goals", pendingApprovals:"Pending approvals",
      localProjects:"Local projects", projectRegistry:"Project registry", project:"Project", id:"ID", root:"Root", source:"Source", noProjects:"No projects registered in this dataDir. Run truss run --project <dir> once.",
      runNotice:"Read-only run history from runstore. Result details may contain potentially sensitive output; review before sharing.", runHistory:"Run history", runCount:"{n} runs", runId:"Run ID", status:"Status", projectColumn:"Project", started:"Started", finished:"Finished", detail:"Detail", json:"JSON", noRuns:"No workflow runs.",
      roundNotice:"Active write round is shown per project with its state version, fencing token, node and lease expiry. Journal actions and checks are read-only.", activeCurrent:"Active / current", lastFinished:"Last finished", round:"Round", workflowNode:"Workflow / node", ownerSession:"Owner session", fencing:"Fencing", leaseExpires:"Lease expires", outcome:"Outcome", journal:"Journal", noRoundObject:"No round object.", noLastRound:"No last round.", rawRounds:"Raw rounds state", noRounds:"No rounds.json under dataDir/projects.",
      installedPlugins:"Installed plugins", installedCount:"{n} installed", publisher:"Publisher", installed:"Installed", ui:"UI", hash:"Hash", openUI:"Open UI ↗", noPlugins:"No plugins installed.", pluginNotice:"Plugin actions reuse the host plugin APIs with workbench cookie + CSRF; direct plugin calls are stored under runs/plugins. Config values are masked before rendering.",
      noGoalFiles:"No goal files under dataDir/projects/<id>/goals.", goal:"Goal", stages:"Stages", roundsColumn:"Rounds", noPending:"No pending approvals in loaded project runtimes.", approvalId:"ID", plugin:"Plugin", capability:"Capability", run:"Run", reason:"Reason", approvalHistory:"Approval history", requested:"Requested", noApprovalRecords:"No approval records in memory.",
      filterPlaceholder:"Filter events…", eventsCount:"{n} / {total} events", time:"Time", level:"Level", event:"Event", fields:"Fields", fieldsTitle:"fields", rawJson:"Raw JSON", noFields:"No fields", noLogs:"No recent events.",
      workflowNotice:"Workflow definitions are read from each registered project's truss.project/workflows/ directory. Editing remains file/CLI based in this slice.", nodes:"{n} nodes", workflowJson:"Workflow JSON", noWorkflows:"No workflow definitions found for registered projects.", node:"node",
      buildNotice:"Read-only build view. Actual builds still run from the CLI with truss build; the workbench build flow is not enabled in this slice.", sourceFolders:"Source folders", sourceFoldersHint:"<dataDir>/src entries", files:"{n} files", updated:"Updated", noSources:"No source folders under <dataDir>/src.", buildPlan:"Build plan / CLI", buildPlanText:"Run truss build <source dir> → then truss plugin install <zip>. Source folders appear here once created by the host workflow.", buildHistory:"Build history / events", noBuildEvents:"No build-related log events in this snapshot.",
      loadSnapshotFail:"Failed to load snapshot: {message}", openUiFail:"Cannot open plugin UI: {message}", unknownView:"Unknown view.", goalNoGoal:"No active goal.",
      snapshotStamp:"Snapshot {time}", noData:"—",
      langButtonTitle:"Switch language"
    },
    zh: {
      signinEyebrow:"本地管理控制台", signinTitle:"登录 Truss Workbench",
      signinDefault:"运行 truss workbench 打开已签票的页面，或从本机工作台入口进入。",
      signinHint:"首次进入需要一次性 ticket 换 truss_workbench HttpOnly 会话；页面不会自动签发 ticket，也不会保存管理员 token。",
      signinTokenError:"token 登录失败", manualLabel:"手动 token 兜底（仅用于登录换会话）", login:"登录",
      signinPlaceholder:"粘贴 <data>/admin.token", signinTicketError:"登录 ticket 无效、已使用或已过期。请重新运行 truss workbench。",
      signinExpired:"工作台会话已过期。请重新运行 truss workbench，或使用手动 token 兜底。", signinLoggedOut:"已退出工作台登录。", signinNoCookie:"请运行 truss workbench，或使用下方的手动 token 兜底。",
      signinRefreshErr:"刷新失败", signingOut:"正在退出…", mainEyebrow:"TRUSS / WORKBENCH", loading:"加载中…", refresh:"刷新",
      connected:"已连接", activeBadge:"{n} 运行中", activeBadgeLower:"{n} 个运行中", viewAll:"查看全部 →", signOut:"退出登录", themeToggle:"浅色 / 深色", langToggle:"English / 中文",
      title_overview:"概览", title_logs:"日志查看", title_projects:"项目", title_choreographer:"工作流编排", title_runs:"工作流运行", title_rounds:"Round 与项目日志", title_plugins:"插件管理", title_build:"构建插件", title_goals:"目标与审批",
      projects:"项目", plugins:"插件", workflowRuns:"工作流运行", rounds:"Round", registeredHint:"已注册 / runtime 上下文", installedHint:"已安装", active:"{n} 个运行中", roundsHint:"带 rounds.json 的项目状态",
      activeRecentRuns:"活动 / 最近运行", noActiveRun:"没有活动 run。", inspectRunHistory:"查看运行历史", recentRounds:"最近 Round", noRoundState:"dataDir 下没有找到 round 状态。",
      workspace:"工作区", version:"版本", dataDirectory:"数据目录", goals:"目标", pendingApprovals:"待审批",
      localProjects:"本机项目", projectRegistry:"项目注册表", project:"项目", id:"ID", root:"根目录", source:"来源", noProjects:"这个 dataDir 下还没有已注册项目。请先运行 truss run --project <dir>。",
      runNotice:"这是 runstore 的只读运行历史。结果详情可能包含敏感输出，分享前请确认。", runHistory:"运行历史", runCount:"{n} 个 run", runId:"Run ID", status:"状态", projectColumn:"项目", started:"开始", finished:"结束", detail:"详情", json:"JSON", noRuns:"没有 workflow 运行记录。",
      roundNotice:"按项目显示当前写入 round 的状态版本、fencing token、节点和 lease 到期时间。Journal 操作与检查均为只读。", activeCurrent:"活动 / 当前", lastFinished:"上次结束", round:"Round", workflowNode:"Workflow / 节点", ownerSession:"Owner session", fencing:"Fencing", leaseExpires:"Lease 到期", outcome:"结果", journal:"Journal", noRoundObject:"当前没有 round 对象。", noLastRound:"没有已结束的 round。", rawRounds:"原始 round 状态", noRounds:"dataDir/projects 下没有 rounds.json。",
      installedPlugins:"已安装插件", installedCount:"已安装 {n} 个", publisher:"发布者", installed:"安装时间", ui:"UI", hash:"哈希", openUI:"打开 UI ↗", noPlugins:"还没有安装插件。", pluginNotice:"插件操作通过工作台 cookie + CSRF 复用宿主插件 API；直接调用记录在 runs/plugins。配置值在渲染前已打码。",
      noGoalFiles:"dataDir/projects/<id>/goals 下没有目标文件。", goal:"目标", stages:"阶段", roundsColumn:"Round 数", noPending:"已加载的项目 runtime 中没有待审批项。", approvalId:"ID", plugin:"插件", capability:"能力", run:"Run", reason:"原因", approvalHistory:"审批历史", requested:"申请时间", noApprovalRecords:"内存中没有审批记录。",
      filterPlaceholder:"过滤事件…", eventsCount:"{n} / {total} 条事件", time:"时间", level:"级别", event:"事件", fields:"字段", fieldsTitle:"字段", rawJson:"原始 JSON", noFields:"无字段", noLogs:"没有最近事件。",
      workflowNotice:"Workflow 定义从每个已注册项目的 truss.project/workflows/ 目录只读读取。本切片仍通过文件 / CLI 编辑。", nodes:"{n} 个节点", workflowJson:"Workflow JSON", noWorkflows:"已注册项目中没有找到 workflow 定义。", node:"节点",
      buildNotice:"只读构建视图。实际构建仍从 CLI 运行 truss build；工作台内的构建流程本切片尚未启用。", sourceFolders:"源码目录", sourceFoldersHint:"<dataDir>/src 条目", files:"{n} 个文件", updated:"更新时间", noSources:"<dataDir>/src 下还没有源码目录。", buildPlan:"构建方式 / CLI", buildPlanText:"运行 truss build <源码目录>，再运行 truss plugin install <zip>。由宿主流程创建源码目录后会显示在这里。", buildHistory:"构建历史 / 事件", noBuildEvents:"当前快照中没有与 build 相关的日志事件。",
      loadSnapshotFail:"加载快照失败：{message}", openUiFail:"无法打开插件 UI：{message}", unknownView:"未知页面。", goalNoGoal:"没有活动目标。",
      snapshotStamp:"快照 {time}", noData:"—",
      langButtonTitle:"切换语言"
    }
  };
  Object.assign(dict.en, {
    actions:"Actions", stopRun:"Stop run", cancelRunConfirm:"Stop run {id}? The current node will be interrupted and the run will be marked failed.",
    runCancelRequested:"Cancellation requested for {id}", approveOnce:"Approve once", approveRun:"Approve for run", reject:"Reject",
    approvalApproved:"Approval approved", approvalDenied:"Approval denied", confirmDenyApproval:"Reject approval {id}?",
    autoRefreshOn:"Auto-refresh: 2s", autoRefreshOff:"Auto-refresh: paused", actionWorking:"Working…",
    actionFailed:"Action failed: {message}", runCancelFail:"Could not stop run: {message}", approvalDecisionFail:"Approval action failed: {message}",
    approvalNoProject:"Approval is missing its project root."
  });
  Object.assign(dict.zh, {
    actions:"操作", stopRun:"停止运行", cancelRunConfirm:"停止运行 {id}？当前节点会被中断，运行记录将标记为失败。",
    runCancelRequested:"已请求取消 {id}", approveOnce:"批准一次", approveRun:"本轮批准", reject:"拒绝",
    approvalApproved:"审批已批准", approvalDenied:"审批已拒绝", confirmDenyApproval:"拒绝审批 {id}？",
    autoRefreshOn:"自动刷新：2 秒", autoRefreshOff:"自动刷新：已暂停", actionWorking:"处理中…",
    actionFailed:"操作失败：{message}", runCancelFail:"取消运行失败：{message}", approvalDecisionFail:"审批操作失败：{message}",
    approvalNoProject:"审批缺少项目路径。"
  });
  Object.assign(dict.en, {
    activeReadRounds:"Active read rounds", noReadRounds:"No active read rounds.", loadJournal:"Load journal", finishRound:"Finish round", abortRound:"Abort round", copyCli:"Copy CLI",
    roundFinishPrompt:"Finish summary for {id}:", roundFinishDefault:"Completed from Workbench", roundAbortPrompt:"Abort reason for {id}:", roundAbortDefault:"Aborted from Workbench",
    confirmRoundFinish:"Finish round {id}? This releases the project write lock.", confirmRoundAbort:"Abort round {id}? It will finish as failed and release the write lock.",
    roundFinishSuccess:"Round {id} finished.", roundAbortSuccess:"Round {id} aborted.", roundActionFail:"Round action failed: {message}",
    journalSummary:"Summary", journalNext:"Next", journalActions:"Actions", journalChecks:"Checks", journalDecisions:"Decisions", journalOutcome:"Outcome", journalRaw:"Raw journal",
    journalLoadFail:"Cannot load journal: {message}", copyCliSuccess:"CLI command copied.", copyCliFail:"Cannot copy command: {message}", copyCliPrompt:"Run in terminal: {command}",
    runDetailToggle:"Details", runSteps:"Steps", noSteps:"No step details recorded yet.", runInputs:"Inputs", runOutput:"Output", runResult:"Result", runPendingDecision:"Pending decision",
    runDuration:"Duration (ms)", runDir:"Run directory", runError:"Error"
  });
  Object.assign(dict.zh, {
    activeReadRounds:"活动 read round", noReadRounds:"没有活动 read round。", loadJournal:"加载 journal", finishRound:"完成 round", abortRound:"中止 round", copyCli:"复制 CLI",
    roundFinishPrompt:"填写 {id} 的完成摘要：", roundFinishDefault:"已从工作台完成", roundAbortPrompt:"填写 {id} 的中止原因：", roundAbortDefault:"已从工作台中止",
    confirmRoundFinish:"完成 round {id}？这会释放项目写锁。", confirmRoundAbort:"中止 round {id}？它会以 failed 结束并释放写锁。",
    roundFinishSuccess:"Round {id} 已完成。", roundAbortSuccess:"Round {id} 已中止。", roundActionFail:"Round 操作失败：{message}",
    journalSummary:"摘要", journalNext:"下一步", journalActions:"操作", journalChecks:"检查", journalDecisions:"决策", journalOutcome:"结果", journalRaw:"原始 journal",
    journalLoadFail:"加载 journal 失败：{message}", copyCliSuccess:"已复制 CLI 命令。", copyCliFail:"无法复制命令：{message}", copyCliPrompt:"请在终端运行：{command}",
    runDetailToggle:"详情", runSteps:"步骤", noSteps:"尚未记录步骤详情。", runInputs:"输入", runOutput:"输出", runResult:"结果", runPendingDecision:"待回答决策",
    runDuration:"耗时（毫秒）", runDir:"运行目录", runError:"错误"
  });
  Object.assign(dict.en, {
    pluginRuntime:"Runtime", pluginProvides:"Provides", pluginRequires:"Requires", pluginConfigSchema:"Config schema", pluginConfigSummary:"Project plugin config (masked)", noPluginConfigs:"No effective project plugin config loaded.", recentPluginCalls:"Recent plugin calls", noPluginCalls:"No direct plugin call records.", caller:"Caller", instance:"Instance", pluginTool:"Tool", duration:"Duration", startPlugin:"Start", closePlugin:"Close", uninstallPlugin:"Uninstall", installZip:"Install local zip", installBuiltin:"Install builtin", builtinReady:"Built-in bundles", pluginInstalled:"Plugin installation requested.", pluginUninstalled:"Plugin uninstalled: {name}", pluginActionFailed:"Plugin action failed: {message}", confirmUninstall:"Uninstall plugin {name}? Its runtime and files will be removed.", pluginActivationFailed:"Plugin installed but activation failed: {message}", chooseZip:"Choose a plugin .zip file", pluginConfigNone:"No config declarations.", pluginDetails:"Details"
  });
  Object.assign(dict.zh, {
    pluginRuntime:"运行时", pluginProvides:"提供能力", pluginRequires:"依赖能力", pluginConfigSchema:"配置声明", pluginConfigSummary:"项目插件配置（已打码）", noPluginConfigs:"没有加载到项目级有效插件配置。", recentPluginCalls:"最近插件调用", noPluginCalls:"没有直接插件调用记录。", caller:"调用方", instance:"实例", pluginTool:"工具", duration:"耗时", startPlugin:"启动", closePlugin:"关闭", uninstallPlugin:"卸载", installZip:"安装本地 zip", installBuiltin:"安装内嵌包", builtinReady:"内嵌插件包", pluginInstalled:"插件安装已完成。", pluginUninstalled:"插件已卸载：{name}", pluginActionFailed:"插件操作失败：{message}", confirmUninstall:"卸载插件 {name}？其运行时和文件会被移除。", pluginActivationFailed:"插件已安装但激活失败：{message}", chooseZip:"选择插件 .zip 文件", pluginConfigNone:"没有配置声明。", pluginDetails:"详情"
  });
  Object.assign(dict.en, {
    title_hooks:"Hooks", hookIntro:"Prompt templates only change what hooks tell the agent; allow/block decisions remain code-owned.", hookProject:"Project", hookScopeGlobal:"Global", hookScopeProject:"Project",
    hookSave:"Save templates", hookReset:"Reset override", hookSaved:"Hook templates saved; next hook call uses them.", hookResetDone:"Hook override removed; inherited/default templates restored.", hookLoadFail:"Cannot load hook config: {message}",
    hookParams:"Parameters", hookParamHint:"Focus a template textarea first.", hookPreview:"Preview with sample values (current scope, draft included)", hookWarnings:"Warnings", hookOverride:"Override", hookInherit:"Inherit",
    hookClearHint:"Checked with an empty value explicitly clears this section; unchecked restores inheritance.", hookResetConfirm:"Delete the {scope} hook config file? Inherited/default templates will apply.",
    hookNoProjects:"No registered project; only global scope is available.", hookInstalled:"Hook installation", hookClaudeInstalled:"Claude Code settings detected", hookClaudeMissing:"Claude Code settings not detected",
    hookDshPrompt:"DSH setup prompt", hookDshBundle:"DSH native hook bundle", hookPresent:"present", hookAbsent:"missing", hookGlobalPath:"Global config path", hookProjectPath:"Project config path",
    hookLoading:"Loading hook config…", hookNoData:"No hook config data.", hookLoadBtn:"Reload hook config", hookUnsaved:"Unsaved hook edits; save or reload before refresh.",
    hookGlobalSaveConfirm:"Save global hook overrides to {path}? Global overrides affect ALL projects using this dataDir (including future projects). Continue?",
    hookProjectSaveConfirm:"Save project hook overrides to {path} (truss.project/hooks.json)? Remember to commit it with the project."
  });
  Object.assign(dict.zh, {
    title_hooks:"Hooks", hookIntro:"提示词模板只改变 hook 告诉 agent 的文本；allow/block 判定仍由代码决定。", hookProject:"项目", hookScopeGlobal:"全局", hookScopeProject:"项目",
    hookSave:"保存模板", hookReset:"重置覆盖", hookSaved:"Hook 模板已保存，下一次 hook 调用立即生效。", hookResetDone:"已移除覆盖，恢复继承/默认模板。", hookLoadFail:"加载 hook 配置失败：{message}",
    hookParams:"参数", hookParamHint:"请先聚焦一个模板文本框。", hookPreview:"预览（示例参数值，含当前作用域草稿）", hookWarnings:"警告", hookOverride:"覆盖", hookInherit:"继承",
    hookClearHint:"勾选后留空表示显式清空该段；取消勾选会恢复继承。", hookResetConfirm:"删除 {scope} 的 hook 配置文件？继承/默认模板将生效。",
    hookNoProjects:"没有已注册项目，只可编辑全局作用域。", hookInstalled:"Hook 安装状态", hookClaudeInstalled:"检测到 Claude Code settings", hookClaudeMissing:"未检测到 Claude Code settings",
    hookDshPrompt:"DSH 安装提示", hookDshBundle:"DSH 原生 hook 插件 bundle", hookPresent:"存在", hookAbsent:"缺失", hookGlobalPath:"全局配置路径", hookProjectPath:"项目配置路径",
    hookLoading:"正在加载 hook 配置…", hookNoData:"没有 hook 配置数据。", hookLoadBtn:"重新加载 hook 配置", hookUnsaved:"有未保存的 hook 编辑；请先保存或重新加载再刷新。",
    hookGlobalSaveConfirm:"保存全局 Hook 覆盖到 {path}？全局覆盖会影响当前 dataDir 下所有项目（含未来项目）的 Hook 提示词。确定继续？",
    hookProjectSaveConfirm:"保存项目 Hook 覆盖到 {path}（truss.project/hooks.json）？请记得随项目一起提交。"
  });
  Object.assign(dict.en, {
    goalStartTitle:"Start a goal", goalDescription:"Goal", goalTemplate:"Template", goalWorkflow:"Workflow override (optional)", goalMaxRounds:"Max rounds", goalOwner:"Owner session (optional)",
    goalStartBtn:"Start goal", goalStarted:"Goal started.", goalAdvance:"Advance / Check", goalFinish:"Finish", goalAbort:"Abort goal", goalFinishPrompt:"Reason for finishing the goal done:", goalFinishDefault:"Completed from Workbench",
    goalAbortPrompt:"Reason for aborting the goal:", goalAbortDefault:"Aborted from Workbench", goalDoneToast:"Goal marked done.", goalAbortedToast:"Goal aborted.", goalCheckRequested:"Goal check requested.", goalActionFail:"Goal action failed: {message}", goalConfirmFinish:"Mark this goal done? The active stage round will be closed.", goalConfirmAbort:"Abort this goal? The active stage round will be closed."
  });
  Object.assign(dict.zh, {
    goalStartTitle:"启动 Goal", goalDescription:"目标", goalTemplate:"模板", goalWorkflow:"Workflow 覆盖（可选）", goalMaxRounds:"最大轮数", goalOwner:"Owner session（可选）",
    goalStartBtn:"启动 Goal", goalStarted:"Goal 已启动。", goalAdvance:"推进 / 验收", goalFinish:"完成", goalAbort:"中止 Goal", goalFinishPrompt:"完成 goal 的原因：", goalFinishDefault:"已从工作台完成",
    goalAbortPrompt:"中止 goal 的原因：", goalAbortDefault:"已从工作台中止", goalDoneToast:"Goal 已标记完成。", goalAbortedToast:"Goal 已中止。", goalCheckRequested:"已请求 goal 验收。", goalActionFail:"Goal 操作失败：{message}", goalConfirmFinish:"把这个 goal 标记完成？当前 stage round 会被收口。", goalConfirmAbort:"中止这个 goal？当前 stage round 会被收口。"
  });
  Object.assign(dict.en, {allLevels:"All levels", allProjects:"All projects", shortcutsHint:"Shortcuts: R refresh · P pause/resume live · / filter logs · ? help"});
  Object.assign(dict.zh, {allLevels:"全部级别", allProjects:"全部项目", shortcutsHint:"快捷键：R 刷新 · P 暂停/恢复实时 · / 过滤日志 · ? 帮助"});
  // 0117 性能修复：Workflow runs 摘要分页、按需加载详情、自动刷新跳重绘。
  Object.assign(dict.en, {
    runDetailLoading:"Loading run details…", runDetailLoadFail:"Failed to load run details: {message}", runDetailRetry:"Retry",
    loadMoreRuns:"Load more runs", runShowing:"Showing {n} / {total} runs"
  });
  Object.assign(dict.zh, {
    runDetailLoading:"正在加载运行详情…", runDetailLoadFail:"加载运行详情失败：{message}", runDetailRetry:"重试",
    loadMoreRuns:"加载更多运行", runShowing:"显示 {n} / {total} 个运行"
  });
  // 0117：Workflow 用途说明、Logs 双栏解释、Hooks 分组编辑区、本机免登录标识。
  Object.assign(dict.en, {
    localNoAuthBadge:"Local no-login",
    logDetail:"Event detail", logList:"Event list", hideHttp:"Hide HTTP requests", noVisibleLogs:"No events match the current filters.",
    logUnknown:"No built-in explanation for this event. Fields: {fields}", logUnknownEvent:"Unknown event", logFieldsDetail:"Fields: {fields}",
    workflowPurpose:"Purpose", workflowPurposeMissing:"Purpose not provided",
    workflowNotice:"Workflow definitions and their purposes are read from each registered project's truss.project/workflows/ directory. Editing remains file/CLI based in this slice.",
    hookNav:"Templates", hookGroupSessionStart:"Session start", hookGroupPreEdit:"Before edit", hookGroupPostEdit:"After edit", hookGroupStopGoal:"Stop & Goal", hookGroupOther:"Other",
    hookCharCount:"{n} / 16384 bytes", hookSourceOverride:"Overridden in this scope", hookSourceGlobal:"Inherited from Global", hookSourceDefault:"Inherited from built-in default",
    hookUnknownName:"Custom template", hookUnknownDesc:"Custom or unknown template key; no built-in explanation is available.",
    hookUnsavedShort:"Unsaved", hookParamHint:"Click a parameter to insert it at the cursor in the active template.",
    hookNavHint:"Pick a template group on the left, then edit it on the right.",
    hookDiscardConfirm:"Unsaved hook edits will be discarded. Continue?", sessionRecovered:"Session refreshed; please retry the action.",
    csrfRefreshed:"Security token refreshed; please retry the action."
  });
  Object.assign(dict.zh, {
    localNoAuthBadge:"本机免登录",
    logDetail:"事件详情", logList:"事件列表", hideHttp:"隐藏 HTTP 请求", noVisibleLogs:"当前筛选条件下没有事件。",
    logUnknown:"暂无这条事件的内置解释。字段：{fields}", logUnknownEvent:"未知事件", logFieldsDetail:"字段：{fields}",
    workflowPurpose:"用途", workflowPurposeMissing:"未填写用途说明",
    workflowNotice:"Workflow 定义与用途说明从每个已注册项目的 truss.project/workflows/ 目录只读读取。本切片仍通过文件 / CLI 编辑。",
    hookNav:"模板", hookGroupSessionStart:"会话开始", hookGroupPreEdit:"编辑前", hookGroupPostEdit:"编辑后", hookGroupStopGoal:"停止与 Goal", hookGroupOther:"其他",
    hookCharCount:"{n} / 16384 字节", hookSourceOverride:"当前作用域覆盖", hookSourceGlobal:"继承自全局", hookSourceDefault:"继承内置默认",
    hookUnknownName:"自定义模板", hookUnknownDesc:"自定义或未知模板 key，暂无内置说明。",
    hookUnsavedShort:"未保存", hookParamHint:"点击参数，将其插入当前模板的光标位置。",
    hookNavHint:"从左侧选择使用时机分组，再在右侧编辑。",
    hookDiscardConfirm:"有未保存的 Hook 编辑，继续将丢失这些更改。确定继续？", sessionRecovered:"会话已刷新，请重试刚才的操作。",
    csrfRefreshed:"安全令牌已刷新，请重试刚才的操作。"
  });
  const views = ["overview","logs","projects","choreographer","runs","rounds","plugins","build","goals","hooks"];
  function L(key, vars = {}) { let s = (dict[state.lang] && dict[state.lang][key]) || dict.en[key] || key; for (const [k,v] of Object.entries(vars)) s = s.split("{" + k + "}").join(String(v)); return s; }
  function pick(en, zh, vars = {}) { let s = state.lang === "zh" ? zh : en; for (const [k,v] of Object.entries(vars)) s = s.split("{" + k + "}").join(String(v)); return s; }
  function pageTitle(v) { return L("title_" + v); }

  const applyTheme = (theme) => { document.documentElement.dataset.theme = theme; try { localStorage.setItem("truss-workbench-theme", theme); } catch {} };
  try { applyTheme(localStorage.getItem("truss-workbench-theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light")); } catch { applyTheme("light"); }
  try { state.lang = localStorage.getItem("truss-workbench-lang") || ((navigator.language || "en").startsWith("zh") ? "zh" : "en"); } catch {}
  if (!dict[state.lang]) state.lang = "en";
  for (const b of $$("[data-theme-toggle]")) b.onclick = () => applyTheme(b.dataset.themeToggle);
  $("#theme-toggle").onclick = () => applyTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");

  function applyLanguage() {
    document.documentElement.lang = state.lang === "zh" ? "zh-CN" : "en";
    for (const el of $$("[data-i18n]")) el.textContent = L(el.dataset.i18n);
    for (const el of $$("[data-view-label]")) el.textContent = pageTitle(el.dataset.viewLabel);
    for (const el of $$("[data-lang-toggle]")) el.title = L("langButtonTitle");
    $("#token-input").placeholder = L("signinPlaceholder");
    $("#logout").textContent = L("signOut");
    $("#theme-toggle").textContent = L("themeToggle");
    $("#refresh").textContent = L("refresh");
    updateAutoToggle();
    applyLocalMode();
    applySigninText();
    if (state.me && state.snap) render();
  }
  function setLang(lang) {
    state.lang = lang; try { localStorage.setItem("truss-workbench-lang", lang); } catch {}
    applyLanguage();
  }
  for (const el of $$("[data-lang-toggle]")) el.onclick = () => setLang(state.lang === "zh" ? "en" : "zh");

  async function api(path, options = {}) {
    const headers = Object.assign({}, options.headers || {});
    if (options.body && !headers["Content-Type"]) headers["Content-Type"] = "application/json";
    if (state.me && state.me.csrf && options.method && options.method !== "GET") headers["X-Truss-CSRF"] = state.me.csrf;
    const r = await fetch(path, Object.assign({}, options, {headers}));
    let data = {}; try { data = await r.json(); } catch {}
    if (!r.ok) { const e = new Error(data.error || `HTTP ${r.status}`); e.status = r.status; throw e; }
    return data;
  }
  function toast(kind, text) {
    const el = $("#toast"); if (!el) return;
    el.textContent = text; el.className = "toast show " + kind;
    clearTimeout(toast._timer);
    toast._timer = setTimeout(() => { el.className = "toast"; }, 4200);
  }
  let meRefreshPromise = null;
  function refreshMe() {
    // single-flight：并发 401 恢复 / 403 CSRF 刷新共用同一个进行中的 /me 请求，避免重复打 /me。
    if (meRefreshPromise) return meRefreshPromise;
    meRefreshPromise = api("/v1/workbench/me").then(me => {
      if (!me || typeof me !== "object" || !me.csrf) throw new Error("invalid /me response");
      state.me = me;
      applyLocalMode();
      return me;
    }).finally(() => { meRefreshPromise = null; });
    return meRefreshPromise;
  }
  async function recoverSessionAfter401() {
    // 0117：会话失效（过期/撤销等）时先尝试 GET /v1/workbench/me。
    // 本机免登录生效时服务端会复用既有会话签发逻辑自动补发受保护会话并返回 localNoAuth:true；
    // 严格模式/非本机仍返回 401。GET 不依赖当前 CSRF，state.me 为空时也能调用。
    try { await refreshMe(); return true; } catch { return false; }
  }
  function isCsrfFailure(e) {
    if (!e || e.status !== 403) return false;
    return /csrf|origin|跨源|同源/i.test(String(e.message || ""));
  }
  function needsAuthRecovery(e) { return !!(e && (e.status === 401 || e.status === 403)); }
  function sessionExpired() {
    state.me = null; state.snap = null; showSignIn("signinExpired", true);
  }
  function actionFailure(e) {
    if (e && e.status === 401) { recoverActionSession(); return; }
    if (e && e.status === 403) { recoverActionCsrf(e); return; }
    toast("bad", L("actionFailed", {message:(e && e.message) || String(e)}));
  }
  async function recoverActionCsrf(e) {
    // 写操作遇到 403（多为 CSRF/Origin 校验失败）：刷新 /me 拿到当前 CSRF，然后提示重试；
    // 不自动重放写操作，避免重复副作用。
    const before = state.me && state.me.csrf;
    try {
      await refreshMe();
      const after = state.me && state.me.csrf;
      if (after !== before || isCsrfFailure(e)) toast("ok", L("csrfRefreshed"));
      else toast("bad", L("actionFailed", {message:(e && e.message) || String(e)}));
    } catch (err) {
      if (err && err.status === 401) sessionExpired();
      else toast("bad", L("actionFailed", {message:(e && e.message) || String(e)}));
    }
  }
  async function recoverActionSession() {
    // 写操作收到 401：先补会话；成功后刷新快照并提示重试（写操作不自动重放，避免重复副作用）。
    if (await recoverSessionAfter401()) {
      try {
        await loadSnap();
        if (!autoRenderBlocked()) render();
        toast("ok", L("sessionRecovered"));
      } catch (e2) {
        if (e2 && e2.status === 401) sessionExpired();
        else toast("bad", L("actionFailed", {message:(e2 && e2.message) || String(e2)}));
      }
      return;
    }
    sessionExpired();
  }
  function updateAutoToggle() {
    const b = $("#auto-toggle"); if (!b) return;
    b.textContent = L(state.autoRefresh ? "autoRefreshOn" : "autoRefreshOff");
    b.classList.toggle("active", state.autoRefresh);
    b.setAttribute("aria-pressed", String(state.autoRefresh));
  }
  function applySigninText() {
    const el = $("#signin-message"); if (!el) return;
    el.textContent = L(state.signin.key, state.signin.vars || {});
    $("#signin-error").textContent = state.signin.error && state.signin.error !== true ? state.signin.error : "";
  }
  // 0117：本机免登录生效时隐藏登录页与 Sign out，并显示“本机免登录”标识；严格模式保持登录/退出。
  function localNoAuth() { return !!(state.me && state.me.localNoAuth); }
  function applyLocalMode() {
    const on = localNoAuth();
    const badge = $("#local-noauth");
    if (badge) { badge.hidden = !on; badge.textContent = on ? L("localNoAuthBadge") : ""; }
    const logout = $("#logout");
    if (logout) { logout.hidden = on; logout.disabled = on; }
  }
  function hideBooting() { const el = $("#booting"); if (el) el.hidden = true; }
  function showSignIn(key = "signinDefault", error = false) {
    stopLive();
    // 回登录页即视为未认证：清空会话/快照，避免本机 badge 或旧 localNoAuth 状态与登录页并存。
    state.me = null;
    state.snap = null;
    state.signin = {key, vars:{}, error};
    applySigninText();
    $("#app").hidden = true; $("#signin").hidden = false;
    hideBooting();
    applyLocalMode();
  }
  function showApp() { $("#signin").hidden = true; $("#app").hidden = false; hideBooting(); applyLocalMode(); }

  function renderSignals() {
    const s = state.snap || {};
    const runs = Array.isArray(s.runs) ? s.runs : [];
    const active = runs.filter(r => r.status === "running" || r.status === "waiting" || r.status === "starting").length;
    $("#host-badge").textContent = active ? L("activeBadge", {n:active}) : L("connected");
    $("#host-badge").className = "badge " + (active ? "warn" : "ok");
    $("#version").textContent = "Truss " + (s.version || "");
    $("#stamp").textContent = L("snapshotStamp", {time:new Date().toLocaleTimeString()});
  }
  // CR-387：succeeded_with_skips（onFailure:skip 失败）是终态 partial：显示 warn 徽标而非 ok，也不算 active。
  function runStatusClass(status) {
    const s = String(status || "");
    if (["failed", "error"].includes(s)) return "bad";
    if (["starting", "running", "waiting", "succeeded_with_skips"].includes(s)) return "warn";
    return "ok";
  }
  function runItem(r) {
    const status = String(r.status || "");
    const cls = runStatusClass(status);
    return `<div class="item"><div class="item-head"><a href="#" class="item-title mono" data-action="go-run" data-run="${esc(r.runId)}">${esc(r.runId)}</a><span class="badge ${cls}">${esc(status)}</span></div>
      <div class="muted small">${esc(r.projectRoot || pick("standalone", "standalone"))} · ${esc(r.startedAt || "")}${r.finishedAt ? " → " + esc(r.finishedAt) : ""}${r.error ? " · " + esc(r.error) : ""}</div></div>`;
  }
  function renderOverview(s) {
    const runs = s.runs || [], projects = s.projects || [], plugins = s.plugins || [], rounds = s.rounds || [];
    const active = runs.filter(r => r.status === "running" || r.status === "waiting" || r.status === "starting");
    const activeIds = new Set(active.map(r => r.runId));
    const recent = runs.filter(r => !activeIds.has(r.runId)).slice(0, 5);
    const shownRuns = [...active, ...recent].slice(0, 8);
    const latestRounds = rounds.flatMap(r => [r.state?.round, r.state?.last].filter(Boolean)).slice(0, 8);
    return `<div class="cards">
      <div class="card"><div class="label">${esc(L("projects"))}</div><div class="value">${projects.length}</div><div class="hint">${esc(L("registeredHint"))}</div></div>
      <div class="card"><div class="label">${esc(L("plugins"))}</div><div class="value">${plugins.length}</div><div class="hint">${esc(L("installedHint"))}</div></div>
      <div class="card"><div class="label">${esc(L("workflowRuns"))}</div><div class="value">${runs.length}</div><div class="hint">${esc(L("active",{n:active.length}))}</div></div>
      <div class="card"><div class="label">${esc(L("rounds"))}</div><div class="value">${rounds.length}</div><div class="hint">${esc(L("roundsHint"))}</div></div>
    </div>
    <section class="panel"><div class="panel-head"><h2>${esc(L("activeRecentRuns"))}</h2><button class="ghost" data-action="go" data-view="runs">${esc(L("viewAll"))}</button></div>
      ${shownRuns.length ? `<div class="list panel-body">${shownRuns.map(runItem).join("")}</div>` : `<div class="empty">${esc(L("noActiveRun"))} <a href="#" data-action="go" data-view="runs">${esc(L("inspectRunHistory"))}</a></div>`}
    </section>
    <section class="panel"><div class="panel-head"><h2>${esc(L("recentRounds"))}</h2><button class="ghost" data-action="go" data-view="rounds">${esc(L("viewAll"))}</button></div>
      ${latestRounds.length ? `<div class="list panel-body">${latestRounds.map(r => `<div class="item"><div class="item-head"><span class="item-title">${esc(r.id || "round")}</span><span class="badge">${esc(r.status || "unknown")}</span></div><div class="muted small">${esc(r.workflow || "default")} · ${esc(r.node || "")} · ${esc(r.startedAt || "")}</div></div>`).join("")}</div>` : `<div class="empty">${esc(L("noRoundState"))}</div>`}
    </section>
    <section class="panel"><div class="panel-head"><h2>${esc(L("workspace"))}</h2></div><div class="panel-body"><dl class="kv">
      <dt>${esc(L("version"))}</dt><dd>${esc(s.version)}</dd><dt>${esc(L("dataDirectory"))}</dt><dd class="mono">${esc(s.dataDir)}</dd>
      <dt>${esc(L("goals"))}</dt><dd>${(s.goals || []).length}</dd><dt>${esc(L("pendingApprovals"))}</dt><dd>${(s.approvals || []).filter(a => a.status === "pending").length}</dd>
    </dl></div></section>`;
  }
  function renderProjects(s) {
    const ps = s.projects || [];
    if (!ps.length) return `<div class="panel"><div class="empty">${esc(L("noProjects"))}</div></div>`;
    return `<div class="cards"><div class="card"><div class="label">${esc(L("localProjects"))}</div><div class="value">${ps.length}</div></div></div>
      <section class="panel"><div class="panel-head"><h2>${esc(L("projectRegistry"))}</h2></div><div class="table-wrap"><table><thead><tr><th>${esc(L("project"))}</th><th>${esc(L("id"))}</th><th>${esc(L("root"))}</th><th>${esc(L("source"))}</th></tr></thead><tbody>
      ${ps.map(p => `<tr><td><strong>${esc(p.name)}</strong></td><td class="mono">${esc(p.id)}</td><td class="mono">${esc(p.root)}</td><td>${esc(p.source)}</td></tr>`).join("")}
      </tbody></table></div></section>`;
  }
  // 详情展开状态：每 2 秒快照重绘时按稳定 key 恢复，避免阅读中的详情节点被收回。
  function detailKeyAttr(key) { return ` data-detail-key="${esc(key)}"`; }
  function logDetailKey(l) {
    const raw = [l.TS || l.ts || "", l.Level || l.level || "", l.Name || l.name || "", JSON.stringify(l.Fields || l.fields || {})].join("|");
    let h = 2166136261;
    for (let i = 0; i < raw.length; i++) { h ^= raw.charCodeAt(i); h = Math.imul(h, 16777619); }
    return "log:" + (h >>> 0).toString(36);
  }
  function captureDetailState(root) {
    const open = new Set();
    if (!root || typeof root.querySelectorAll !== "function") return open;
    root.querySelectorAll("details[data-detail-key]").forEach(d => {
      if (d.open || (typeof d.hasAttribute === "function" && d.hasAttribute("open"))) {
        if (d.dataset && d.dataset.detailKey) open.add(d.dataset.detailKey);
      }
    });
    return open;
  }
  function restoreDetailState(root, open) {
    if (!root || !open || !open.size || typeof root.querySelectorAll !== "function") return;
    root.querySelectorAll("details[data-detail-key]").forEach(d => {
      if (d.dataset && open.has(d.dataset.detailKey)) d.open = true;
    });
  }
  // JSON/输出详情里的 <pre> 自带 overflow:auto 与 max-height；快照重绘会替换 DOM，
  // 因此同时保存/恢复这些内部滚动容器（和表格横向滚动）的位置。
  function scrollStateKey(el, index) {
    if (el.dataset && el.dataset.scrollKey) return "k:" + el.dataset.scrollKey;
    if (typeof el.closest === "function") {
      const details = el.closest("details[data-detail-key]");
      if (details && details.dataset && details.dataset.detailKey) {
        const peers = typeof details.querySelectorAll === "function" ? details.querySelectorAll(".pre, .table-wrap") : [];
        const at = Array.prototype.indexOf.call(peers, el);
        return "d:" + details.dataset.detailKey + ":" + (at >= 0 ? at : 0) + ":" + String(el.className || "");
      }
    }
    if (el.id) return "id:" + el.id;
    return "i:" + index + ":" + String(el.className || "");
  }
  function captureScrollState(root) {
    const positions = new Map();
    if (!root || typeof root.querySelectorAll !== "function") return positions;
    const nodes = [];
    // 分两次查询以兼容既有测试替身（只响应 ".pre, .table-wrap"）；.log-list 是 0117 新增的滚动列表。
    for (const sel of [".pre, .table-wrap", ".log-list"]) {
      let list = [];
      try { list = root.querySelectorAll(sel) || []; } catch {}
      for (let j = 0; j < list.length; j++) nodes.push(list[j]);
    }
    for (let i = 0; i < nodes.length; i++) {
      const el = nodes[i];
      if (!el || typeof el.scrollTop !== "number" || el.scrollTop <= 0) continue;
      positions.set(scrollStateKey(el, i), el.scrollTop);
    }
    return positions;
  }
  function restoreScrollState(root, positions) {
    if (!root || !positions || !positions.size || typeof root.querySelectorAll !== "function") return;
    const nodes = [];
    for (const sel of [".pre, .table-wrap", ".log-list"]) {
      let list = [];
      try { list = root.querySelectorAll(sel) || []; } catch {}
      for (let j = 0; j < list.length; j++) nodes.push(list[j]);
    }
    for (let i = 0; i < nodes.length; i++) {
      const el = nodes[i];
      if (!el || typeof el.scrollTop !== "number") continue;
      const key = scrollStateKey(el, i);
      if (positions.has(key)) el.scrollTop = positions.get(key);
    }
  }
  // 自动刷新不要抢走用户正在输入/选择的内容；展开详情本身由上面的 key 恢复，不冻结实时数据。
  function autoRenderBlocked() {
    const root = $("#content");
    if (!root) return false;
    const active = document.activeElement;
    if (active && (typeof root.contains !== "function" || root.contains(active))) {
      const tag = String(active.tagName || "").toUpperCase();
      if (tag === "TEXTAREA" || tag === "SELECT") return true;
      if (tag === "INPUT") {
        const type = String(active.type || "text").toLowerCase();
        if (!["button","submit","reset","checkbox","radio","image"].includes(type)) return true;
      }
      if (active.isContentEditable) return true;
    }
    if (typeof window.getSelection === "function") {
      const sel = window.getSelection();
      if (sel && !sel.isCollapsed && sel.anchorNode && typeof root.contains === "function" && root.contains(sel.anchorNode)) return true;
    }
    return false;
  }
  function renderRunDetail(r) {
    const result = r.result || {};
    const steps = Array.isArray(result.steps) ? result.steps : [];
    const inputs = r.inputs && Object.keys(r.inputs).length ? `<details${detailKeyAttr("run:" + r.runId + ":inputs")}><summary>${esc(L("runInputs"))}</summary><pre class="pre">${esc(JSON.stringify(r.inputs, null, 2))}</pre></details>` : "";
    const pending = r.pendingDecision ? `<div class="notice"><strong>${esc(L("runPendingDecision"))}:</strong> ${esc(r.pendingDecision.prompt || "")} <span class="muted small">${esc(r.pendingDecision.nodeId || "")}</span></div>` : "";
    const err = r.error ? `<div class="notice">${esc(L("runError"))}: ${esc(r.error)}</div>` : "";
    const stepHtml = steps.length ? `<ol>${steps.map(st => `<li><strong>${esc(st.id)}</strong> <span class="badge">${esc(st.status)}</span> <span class="muted small">${esc(st.durationMs ?? 0)} ms</span>${st.error ? ` <span class="error">${esc(st.error)}</span>` : ""}${st.output !== undefined ? `<details${detailKeyAttr("run:" + r.runId + ":step:" + st.id + ":output")}><summary>${esc(L("runOutput"))}</summary><pre class="pre">${esc(JSON.stringify(st.output, null, 2))}</pre></details>` : ""}</li>`).join("")}</ol>` : `<p class="muted">${esc(L("noSteps"))}</p>`;
    return `<div class="panel-body run-detail-body">${err}${pending}<dl class="kv"><dt>${esc(L("runDir"))}</dt><dd class="mono">${esc(result.runDir || L("noData"))}</dd><dt>${esc(L("runDuration"))}</dt><dd>${esc(r.startedAt && r.finishedAt ? Math.max(0, new Date(r.finishedAt) - new Date(r.startedAt)) : L("noData"))}</dd></dl>${inputs}<h4>${esc(L("runSteps"))}</h4>${stepHtml}</div>`;
  }
  function runSummarySignature(r) {
    const pending = r && r.pendingDecision ? JSON.stringify(r.pendingDecision) : "";
    return JSON.stringify([
      (r && r.runId) || "", (r && r.status) || "", (r && r.startedAt) || "", (r && r.finishedAt) || "",
      (r && r.error) || "", (r && r.projectRoot) || "", (r && r.roundId) || "", pending
    ]);
  }
  function runListSignature(runs) {
    return (Array.isArray(runs) ? runs : []).map(runSummarySignature).join("\n");
  }
  function runSummaryById(id) {
    const runs = (state.snap && state.snap.runs) || [];
    return runs.find(r => r.runId === id) || null;
  }
  // 摘要签名变化（如 active → terminal）时让详情缓存失效；不改写 snapshot 对象。
  function syncRunDetailCache(runs) {
    const details = state.runDetails || (state.runDetails = {});
    const byId = new Map((Array.isArray(runs) ? runs : []).map(r => [r.runId, r]));
    for (const id of Object.keys(details)) {
      const run = byId.get(id);
      if (!run) { delete details[id]; continue; }
      const entry = details[id];
      if (entry && entry.signature && entry.signature !== runSummarySignature(run)) delete details[id];
    }
  }
  function runDetailHtml(r) {
    const entry = (state.runDetails || {})[r.runId];
    if (entry && entry.status === "ready" && entry.record) {
      return `${renderRunDetail(entry.record)}<details${detailKeyAttr("run:" + r.runId + ":json")}><summary>${esc(L("json"))}</summary><pre class="pre">${esc(JSON.stringify(entry.record, null, 2))}</pre></details>`;
    }
    if (entry && entry.status === "error") {
      return `<div class="run-detail-state"><div class="error">${esc(L("runDetailLoadFail", {message: entry.error || ""}))}</div><div class="row-actions"><button class="ghost" type="button" data-action="retry-run-detail" data-run="${esc(r.runId)}">${esc(L("runDetailRetry"))}</button></div></div>`;
    }
    return `<div class="run-detail-state run-detail-loading muted small">${esc(L("runDetailLoading"))}</div>`;
  }
  function ensureRunDetail(id, force) {
    if (!id) return;
    const run = runSummaryById(id);
    if (!run) return;
    const sig = runSummarySignature(run);
    state.runDetails = state.runDetails || {};
    const entry = state.runDetails[id];
    if (!force && entry) {
      if (entry.loading) return;
      if (entry.signature === sig && (entry.status === "ready" || entry.status === "error")) return;
    }
    const marker = { loading: true, status: "loading", signature: sig };
    state.runDetails[id] = marker;
    api(`/v1/runs/${encodeURIComponent(id)}`).then(d => {
      if (state.runDetails[id] !== marker) return; // superseded by a newer load / invalidation
      const current = runSummaryById(id);
      const currentSig = current ? runSummarySignature(current) : "";
      if (currentSig !== sig) {
        delete state.runDetails[id];
        if (state.view === "runs") { render(); ensureRunDetail(id); }
        return;
      }
      state.runDetails[id] = { loading: false, status: "ready", signature: sig, record: (d && (d.run || d)) || {} };
      if (state.view === "runs") render();
    }).catch(e => {
      if (state.runDetails[id] !== marker) return;
      state.runDetails[id] = { loading: false, status: "error", signature: sig, error: (e && e.message) || String(e) };
      if (state.view === "runs") render();
      if (needsAuthRecovery(e)) actionFailure(e);
    });
  }
  function retryRunDetail(id) {
    if (!id) return;
    delete state.runDetails[id];
    ensureRunDetail(id, true);
    if (state.view === "runs") render();
  }
  function loadMoreRuns() {
    state.runLimit = Math.max(50, Number(state.runLimit) || 50) + 50;
    if (state.view === "runs") render();
  }
  function renderRuns(s) {
    const runs = Array.isArray(s.runs) ? s.runs : [];
    syncRunDetailCache(runs);
    const limit = Math.max(50, Number(state.runLimit) || 50);
    const pinned = new Set(Object.keys(state.runOpenIds || {}));
    if (state.openRun) pinned.add(state.openRun);
    const visible = runs.filter((r, idx) => idx < limit || pinned.has(r.runId));
    const shown = visible.length;
    return `<div class="notice">${esc(L("runNotice"))}</div>
      <section class="panel"><div class="panel-head"><h2>${esc(L("runHistory"))}</h2><span class="muted small">${esc(L("runCount",{n:runs.length}))}</span></div>
      ${runs.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("runId"))}</th><th>${esc(L("status"))}</th><th>${esc(L("projectColumn"))}</th><th>${esc(L("started"))}</th><th>${esc(L("finished"))}</th><th>${esc(L("actions"))}</th><th>${esc(L("detail"))}</th></tr></thead><tbody>
      ${visible.map(r => {
        const active = ["starting","running","waiting"].includes(r.status);
        const isOpen = pinned.has(r.runId);
        return `<tr><td class="mono">${esc(r.runId)}</td><td><span class="badge ${runStatusClass(r.status)}">${esc(r.status)}</span></td><td class="mono">${esc(r.projectRoot || L("noData"))}</td><td>${esc(r.startedAt || "")}</td><td>${esc(r.finishedAt || L("noData"))}</td><td><div class="row-actions">${active ? `<button class="ghost danger" data-action="cancel-run" data-run="${esc(r.runId)}">${esc(L("stopRun"))}</button>` : L("noData")}</div></td><td><details data-run-detail="${esc(r.runId)}"${detailKeyAttr("run:" + r.runId)}${isOpen ? " open" : ""}><summary>${esc(L("runDetailToggle"))}</summary>${runDetailHtml(r)}</details></td></tr>`;
      }).join("")}
      </tbody></table></div>
      <div class="run-table-foot"><span class="muted small">${esc(L("runShowing",{n:shown,total:runs.length}))}</span>${runs.length > limit ? `<button class="ghost" type="button" data-action="load-more-runs">${esc(L("loadMoreRuns"))}</button>` : ""}</div>` : `<div class="empty">${esc(L("noRuns"))}</div>`}</section>`;
  }
  function journalKey(projectId, roundId) { return projectId + "::" + roundId; }
  function renderJournal(j, detailPrefix) {
    const handoff = j.handoff || {};
    const checks = Array.isArray(j.checks) ? j.checks : [];
    const actions = Array.isArray(j.actions) ? j.actions : [];
    const decisions = Array.isArray(j.decisions) ? j.decisions : [];
    return `<div class="panel-body"><dl class="kv"><dt>${esc(L("journalSummary"))}</dt><dd>${esc(handoff.summary || j.outcome || L("noData"))}</dd><dt>${esc(L("journalOutcome"))}</dt><dd>${esc(j.outcome || L("noData"))}</dd></dl>
      <p><strong>${esc(L("journalNext"))}:</strong> ${esc((handoff.next || []).join(" · ") || L("noData"))}</p>
      <p><strong>${esc(L("journalActions"))}:</strong> ${esc(actions.length)} · <strong>${esc(L("journalDecisions"))}:</strong> ${esc(decisions.length)} · <strong>${esc(L("journalChecks"))}:</strong> ${esc(checks.length)}</p>
      ${checks.length ? `<ul>${checks.map(c => `<li><span class="badge ${c.passed ? "ok" : "bad"}">${c.passed ? "pass" : "fail"}</span> ${esc(c.id)} <span class="muted small">${esc(c.kind || "")} · ${esc(c.evidence || "")}</span></li>`).join("")}</ul>` : ""}
      <details${detailKeyAttr((detailPrefix || "journal:") + ":raw")}><summary>${esc(L("journalRaw"))}</summary><pre class="pre">${esc(JSON.stringify(j, null, 2))}</pre></details></div>`;
  }
  function renderRounds(s) {
    const rs = s.rounds || [];
    if (!rs.length) return `<section class="panel"><div class="empty">${esc(L("noRounds"))}</div></section>`;
    return `<div class="notice">${esc(L("roundNotice"))}</div>` + rs.map(rp => {
        const a = rp.state?.round, last = rp.state?.last, root = rp.projectRoot || "";
        const active = a && (a.access || "write") === "write";
        const actions = active ? `<div class="row-actions">
          <button class="ghost" data-action="load-journal" data-project="${esc(rp.projectId)}" data-round="${esc(a.id)}" data-root="${esc(root)}">${esc(L("loadJournal"))}</button>
          <button class="ghost" data-action="round-finish" data-project="${esc(rp.projectId)}" data-round="${esc(a.id)}" data-fencing="${esc(a.fencingToken)}" data-root="${esc(root)}">${esc(L("finishRound"))}</button>
          <button class="ghost danger" data-action="round-abort" data-project="${esc(rp.projectId)}" data-round="${esc(a.id)}" data-fencing="${esc(a.fencingToken)}" data-root="${esc(root)}">${esc(L("abortRound"))}</button>
          <button class="ghost" data-action="copy-cli" data-round="${esc(a.id)}" data-fencing="${esc(a.fencingToken)}" data-root="${esc(root)}">${esc(L("copyCli"))}</button></div>` : "";
        const read = Array.isArray(rp.readRounds) ? rp.readRounds : [];
        const journalRoundId = active ? a.id : ((last && last.id) || "");
        const journal = state.journals[journalKey(rp.projectId, journalRoundId)];
        return `<section class="panel"><div class="panel-head"><h2>${esc(rp.projectId)}</h2><span class="muted small">stateVersion ${esc(rp.state?.stateVersion ?? L("noData"))}</span></div><div class="panel-body">
          <h3>${esc(L("activeCurrent"))}</h3>${a ? `<dl class="kv"><dt>${esc(L("round"))}</dt><dd class="mono">${esc(a.id)}</dd><dt>${esc(L("status"))}</dt><dd>${esc(a.status)} ${esc(a.outcome||"")}</dd><dt>${esc(L("workflowNode"))}</dt><dd>${esc(a.workflow||"default")} / ${esc(a.node||"")}</dd><dt>${esc(L("ownerSession"))}</dt><dd class="mono">${esc(a.ownerSessionId||L("noData"))}</dd><dt>${esc(L("fencing"))}</dt><dd>${esc(a.fencingToken)}</dd><dt>${esc(L("leaseExpires"))}</dt><dd>${esc(a.leaseExpiresAt||"")}</dd></dl>` : `<p class="muted">${esc(L("noRoundObject"))}</p>`}
          ${actions}
          <h3>${esc(L("activeReadRounds"))}</h3>${read.length ? `<ul>${read.map(rr => `<li class="mono">${esc(rr.id)} <span class="muted small">${esc(rr.workflow||"default")} / ${esc(rr.node||"")} · ${esc(rr.ownerSessionId||L("noData"))} · ${esc(rr.leaseExpiresAt||"")}</span></li>`).join("")}</ul>` : `<p class="muted">${esc(L("noReadRounds"))}</p>`}
          <h3>${esc(L("lastFinished"))}</h3>${last ? `<dl class="kv"><dt>${esc(L("round"))}</dt><dd class="mono">${esc(last.id)}</dd><dt>${esc(L("outcome"))}</dt><dd>${esc(last.outcome||"")}</dd><dt>${esc(L("finished"))}</dt><dd>${esc(last.finishedAt||"")}</dd><dt>${esc(L("journal"))}</dt><dd class="mono">${esc(last.journalPath||"")}</dd></dl>` : `<p class="muted">${esc(L("noLastRound"))}</p>`}
          ${journal ? renderJournal(journal, "journal:" + rp.projectId + ":" + journalRoundId) : ""}
          <details${detailKeyAttr("round:" + rp.projectId + ":raw")}><summary>${esc(L("rawRounds"))}</summary><pre class="pre">${esc(JSON.stringify(rp.state, null, 2))}</pre></details>
        </div></section>`;
      }).join("");
  }
  function renderPlugins(s) {
    const ps = s.plugins || [], configs = s.pluginConfigs || [], calls = s.pluginCalls || [], bundles = s.builtinBundles || [];
    return `<section class="panel"><div class="panel-head"><h2>${esc(L("installedPlugins"))}</h2><span class="muted small">${esc(L("installedCount",{n:ps.length}))}</span></div>
      ${ps.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("plugin"))}</th><th>${esc(L("version"))}</th><th>${esc(L("pluginRuntime"))}</th><th>${esc(L("actions"))}</th><th>${esc(L("pluginDetails"))}</th></tr></thead><tbody>
      ${ps.map(p => { const st=p.runtimeState || "stopped"; const cls=st === "failed" ? "bad" : (st === "running" ? "ok" : ""); return `<tr><td><strong>${esc(p.name)}</strong><div class="muted small mono">${esc(p.id)}</div></td><td>${esc(p.version)}</td><td><span class="badge ${cls}">${esc(st)}</span>${p.runtimeError ? `<div class="error small">${esc(p.runtimeError)}</div>` : ""}</td><td><div class="row-actions">${p.hasUi ? `<button class="ghost" data-action="open-ui" data-plugin="${esc(p.configId || p.name)}">${esc(L("openUI"))}</button>` : ""}<button class="ghost" data-action="start-plugin" data-id="${esc(p.id)}">${esc(L("startPlugin"))}</button><button class="ghost" data-action="close-plugin" data-id="${esc(p.id)}">${esc(L("closePlugin"))}</button><button class="ghost danger" data-action="uninstall-plugin" data-id="${esc(p.id)}" data-name="${esc(p.name)}">${esc(L("uninstallPlugin"))}</button></div></td><td><details${detailKeyAttr("plugin:" + p.id)}><summary>${esc(L("pluginDetails"))}</summary><dl class="kv"><dt>${esc(L("publisher"))}</dt><dd>${esc(p.publisher || L("noData"))}</dd><dt>${esc(L("installed"))}</dt><dd>${esc(p.installedAt || "")}</dd><dt>${esc(L("hash"))}</dt><dd class="mono">${esc(p.hash || "")}</dd><dt>${esc(L("pluginProvides"))}</dt><dd>${esc((p.provides || []).join(", ") || L("noData"))}</dd><dt>${esc(L("pluginRequires"))}</dt><dd>${esc((p.requires || []).join(", ") || L("noData"))}</dd></dl>${(p.configSchema || []).length ? `<h4>${esc(L("pluginConfigSchema"))}</h4><pre class="pre">${esc(JSON.stringify(p.configSchema, null, 2))}</pre>` : `<p class="muted">${esc(L("pluginConfigNone"))}</p>`}</details></td></tr>`; }).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noPlugins"))}</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("installZip"))}</h2></div><div class="panel-body"><div class="row"><input id="plugin-file" type="file" accept=".zip,application/zip" aria-label="${esc(L("chooseZip"))}"><button id="plugin-upload" class="primary" type="button">${esc(L("installZip"))}</button></div>
      ${bundles.length ? `<h3>${esc(L("builtinReady"))}</h3><div class="row-actions">${bundles.map(id => `<button class="ghost" data-action="install-builtin" data-id="${esc(id)}">${esc(L("installBuiltin"))} · ${esc(id)}</button>`).join("")}</div>` : ""}</div></section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("pluginConfigSummary"))}</h2></div>${configs.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("project"))}</th><th>${esc(L("plugin"))}</th><th>${esc(L("json"))}</th></tr></thead><tbody>${configs.map(c => `<tr><td class="mono">${esc(c.projectId)}</td><td>${esc(c.plugin)}</td><td><details${detailKeyAttr("plugin-config:" + c.projectId + ":" + c.plugin)}><summary>${esc(L("json"))}</summary><pre class="pre">${esc(JSON.stringify(c.config || {}, null, 2))}</pre></details></td></tr>`).join("")}</tbody></table></div>` : `<div class="empty">${esc(L("noPluginConfigs"))}</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("recentPluginCalls"))}</h2></div>${calls.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("time"))}</th><th>${esc(L("plugin"))}</th><th>${esc(L("pluginTool"))}</th><th>${esc(L("instance"))}</th><th>${esc(L("caller"))}</th><th>${esc(L("status"))}</th><th>${esc(L("duration"))}</th></tr></thead><tbody>${calls.map(c => `<tr><td>${esc(c.startedAt || "")}</td><td>${esc(c.plugin)}</td><td>${esc(c.tool)}</td><td class="mono">${esc(c.instance)}</td><td>${esc(c.caller)}</td><td><span class="badge ${c.status === "failed" ? "bad" : "ok"}">${esc(c.status)}</span>${c.error ? `<div class="error small">${esc(c.error)}</div>` : ""}</td><td>${esc(c.durationMs ?? "")}</td></tr>`).join("")}</tbody></table></div>` : `<div class="empty">${esc(L("noPluginCalls"))}</div>`}</section>
      <div class="notice">${esc(L("pluginNotice"))}</div>`;
  }
  function renderGoals(s) {
    const projects = s.projects || [], goals = s.goals || [], approvals = s.approvals || [];
    const pending = approvals.filter(a => a.status === "pending");
    const projectOptions = projects.map(p => `<option value="${esc(p.id)}">${esc(p.name)} (${esc(p.id)})</option>`).join("");
    const startPanel = `<section class="panel"><div class="panel-head"><h2>${esc(L("goalStartTitle"))}</h2></div><div class="panel-body"><div class="row"><label>${esc(L("project"))}<select id="goal-project">${projectOptions}</select></label><label>${esc(L("goalTemplate"))}<select id="goal-template"><option value="dev">dev</option><option value="test">test</option><option value="cr">cr</option></select></label><label>${esc(L("goalWorkflow"))}<input id="goal-workflow" placeholder="default"></label><label>${esc(L("goalMaxRounds"))}<input id="goal-max" type="number" min="1" value="15"></label><label>${esc(L("goalOwner"))}<input id="goal-session" placeholder="optional"></label></div><div class="row"><input id="goal-text" placeholder="${esc(L("goalDescription"))}"><button class="primary" id="goal-start" type="button" ${projects.length ? "" : "disabled"}>${esc(L("goalStartBtn"))}</button></div></div></section>`;
    return `<div class="cards"><div class="card"><div class="label">${esc(L("goals"))}</div><div class="value">${goals.length}</div></div><div class="card"><div class="label">${esc(L("pendingApprovals"))}</div><div class="value">${pending.length}</div></div><div class="card"><div class="label">${esc(L("approvalHistory"))}</div><div class="value">${approvals.length}</div></div></div>
      ${projects.length ? startPanel : ""}
      <section class="panel"><div class="panel-head"><h2>${esc(L("goals"))}</h2></div>${goals.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("goal"))}</th><th>${esc(L("project"))}</th><th>${esc(L("status"))}</th><th>${esc(L("stages"))}</th><th>${esc(L("roundsColumn"))}</th><th>${esc(L("actions"))}</th><th>${esc(L("detail"))}</th></tr></thead><tbody>
      ${goals.map((g, i) => { const x=g.goal||{}; const root=g.projectRoot || ((projects.find(p => p.id === g.projectId) || {}).root) || ""; const terminal=["done","failed","aborted"].includes(x.status || ""); const actions = root ? `<div class="row-actions">${x.status === "running" ? `<button class="ghost" data-action="goal-check" data-root="${esc(root)}">${esc(L("goalAdvance"))}</button>` : ""}${!terminal ? `<button class="ghost" data-action="goal-finish" data-root="${esc(root)}">${esc(L("goalFinish"))}</button><button class="ghost danger" data-action="goal-abort" data-root="${esc(root)}">${esc(L("goalAbort"))}</button>` : ""}</div>` : L("noData"); return `<tr><td><strong>${esc(x.goal || x.id)}</strong></td><td class="mono">${esc(g.projectId)}</td><td><span class="badge">${esc(x.status || "")}</span></td><td>${esc(x.currentStage ?? 0)} / ${(x.stages||[]).length}</td><td>${esc(x.totalRounds ?? 0)}</td><td>${actions}</td><td><details${detailKeyAttr("goal:" + g.projectId + ":" + (x.id || x.goal || i))}><summary>${esc(L("json"))}</summary><pre class="pre">${esc(JSON.stringify(x,null,2))}</pre></details></td></tr>`; }).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noGoalFiles"))}</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("pendingApprovals"))}</h2></div>${pending.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("approvalId"))}</th><th>${esc(L("plugin"))}</th><th>${esc(L("capability"))}</th><th>${esc(L("run"))}</th><th>${esc(L("reason"))}</th><th>${esc(L("actions"))}</th></tr></thead><tbody>
      ${pending.map(a => { const root = a.projectRoot || ((s.projects || []).find(p => p.id === a.projectId) || {}).root || ""; return `<tr><td class="mono">${esc(a.id)}</td><td>${esc(a.plugin)}</td><td>${esc(a.capability)}</td><td class="mono">${esc(a.runId || L("noData"))}</td><td>${esc(a.reason || L("noData"))}</td><td><div class="row-actions">${root ? `<button class="ghost" data-action="approval" data-id="${esc(a.id)}" data-root="${esc(root)}" data-decision="approve" data-scope="once">${esc(L("approveOnce"))}</button><button class="ghost" data-action="approval" data-id="${esc(a.id)}" data-root="${esc(root)}" data-decision="approve" data-scope="run">${esc(L("approveRun"))}</button><button class="ghost danger" data-action="approval" data-id="${esc(a.id)}" data-root="${esc(root)}" data-decision="deny">${esc(L("reject"))}</button>` : esc(L("approvalNoProject"))}</div></td></tr>`; }).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noPending"))}</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("approvalHistory"))}</h2></div>${approvals.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("approvalId"))}</th><th>${esc(L("status"))}</th><th>${esc(L("plugin"))}</th><th>${esc(L("capability"))}</th><th>${esc(L("requested"))}</th></tr></thead><tbody>
      ${approvals.map(a => `<tr><td class="mono">${esc(a.id)}</td><td>${esc(a.status)}</td><td>${esc(a.plugin)}</td><td>${esc(a.capability)}</td><td>${esc(a.requestedAt || "")}</td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noApprovalRecords"))}</div>`}</section>`;
  }
  function renderChoreographer(s) {
    const ws = s.workflows || [];
    return `<div class="notice">${esc(L("workflowNotice"))}</div>
      ${ws.length ? ws.map(w => {
        const x = w.workflow || {};
        const nodes = x.nodes || x.steps || [];
        // 0117：用途说明优先取 snapshot 的 description（后端已做文件优先 + 内置回退），兼容旧快照从 workflow 定义读取。
        const desc = String(w.description ?? x.description ?? "").trim();
        const purpose = desc
          ? `<p class="workflow-purpose-text">${esc(desc)}</p>`
          : `<p class="workflow-purpose-text muted">${esc(L("workflowPurposeMissing"))}</p>`;
        return `<section class="panel"><div class="panel-head"><h2>${esc(w.id)} <span class="muted small">· ${esc(w.project)}</span></h2><span class="badge">${esc(L("nodes",{n:nodes.length}))}</span></div><div class="panel-body">
          <div class="workflow-purpose${desc ? "" : " missing"}"><span class="workflow-purpose-label">${esc(L("workflowPurpose"))}</span>${purpose}</div>
          <div class="muted small mono">${esc(w.projectId)}</div>
          <ol class="workflow-nodes">${nodes.map(n => `<li><strong>${esc(n.id || L("node"))}</strong> <span class="muted">${esc(n.builtin || (n.plugin ? n.plugin + " · " + (n.tool||"") : ""))}</span></li>`).join("")}</ol>
          <details${detailKeyAttr("workflow:" + (w.projectId || "") + ":" + (w.id || ""))}><summary>${esc(L("workflowJson"))}</summary><pre class="pre">${esc(JSON.stringify(x,null,2))}</pre></details>
        </div></section>`;
      }).join("") : `<section class="panel"><div class="empty">${esc(L("noWorkflows"))}</div></section>`}`;
  }
  function clipText(value, limit = 220) {
    const s = String(value ?? "");
    return s.length > limit ? s.slice(0, Math.max(1, limit - 1)) + "…" : s;
  }
  function logValueText(value) {
    if (typeof value === "string") return value;
    try { return JSON.stringify(value); } catch { return String(value); }
  }
  function logLevelClass(level) {
    const v = String(level || "").toLowerCase();
    if (v.includes("error") || v.includes("fatal") || v === "err") return "bad";
    if (v.includes("warn")) return "warn";
    if (v.includes("info")) return "ok";
    return "";
  }
  function logTimeLabel(ts) {
    const d = new Date(ts);
    return Number.isNaN(d.getTime()) ? String(ts || "") : d.toLocaleString();
  }
  function logFieldSummary(fields) {
    const entries = fields && typeof fields === "object" && !Array.isArray(fields) ? Object.entries(fields) : [];
    if (!entries.length) return `<span class="muted small">${esc(L("noFields"))}</span>`;
    return entries.map(([key, value]) => {
      const raw = logValueText(value);
      const short = clipText(raw);
      return `<span class="log-field" title="${esc(clipText(raw, 2000))}"><span class="log-field-key">${esc(key)}</span><span class="log-field-val">${esc(short)}</span></span>`;
    }).join("");
  }
  // 0117 Logs：解释只是前端展示层——原始事件名、字段与 JSON 始终保留。
  function logEventName(l) { return String((l && (l.Name || l.name)) || ""); }
  function logEventLevel(l) { return String((l && (l.Level || l.level)) || ""); }
  function logEventTS(l) { return String((l && (l.TS || l.ts)) || ""); }
  function logEventFields(l) {
    const f = l && (l.Fields || l.fields);
    return f && typeof f === "object" && !Array.isArray(f) ? f : {};
  }
  function logFieldText(value) {
    if (value === undefined || value === null) return "";
    if (Array.isArray(value)) return value.map(logFieldText).filter(Boolean).join(", ");
    if (typeof value === "object") return logValueText(value);
    return String(value);
  }
  function logWhy(fields) {
    const parts = [];
    if (fields && fields.error !== undefined && fields.error !== null && fields.error !== "") parts.push(logFieldText(fields.error));
    if (fields && fields.reason !== undefined && fields.reason !== null && fields.reason !== "") parts.push(logFieldText(fields.reason));
    return parts.join(" · ") || L("noData");
  }
  function logCallTarget(fields) {
    const target = logFieldText(fields.target), tool = logFieldText(fields.tool);
    if (target && tool) return target + "." + tool;
    return target || tool || L("noData");
  }
  function logCapabilityTarget(fields) {
    const cap = logFieldText(fields.cap);
    const path = logFieldText(fields.path);
    return (cap || L("noData")) + (path ? " (" + path + ")" : "");
  }
  function logFill(tpl, fields) {
    const f = Object.assign({}, fields || {});
    if (f.ms === undefined) {
      if (f.durationMs !== undefined) f.ms = f.durationMs;
      else if (f.duration !== undefined) f.ms = f.duration;
    }
    return String(tpl).replace(/\{([A-Za-z0-9_]+)\}/g, (_m, key) => {
      if (!Object.prototype.hasOwnProperty.call(f, key)) return L("noData");
      return logFieldText(f[key]) || L("noData");
    });
  }
  // 展示层脱敏：任意事件字段都可能在 path/error/detail 中包含 /ui/<name>/assets/<asset-token>/...，
  // 工作台 Logs 展示层（解释、字段、原始 JSON）统一脱敏；内部 key/搜索仍用原值，快照对象不改写。
  function logRedactAssetPath(value) {
    return String(value == null ? "" : value).replace(/\/ui\/(.+?)\/assets\/[^/?#]+/g, "/ui/$1/assets/<redacted>");
  }
  function logRedactValue(value, seen) {
    if (typeof value === "string") return logRedactAssetPath(value);
    if (Array.isArray(value)) {
      const mark = seen || new WeakSet();
      if (mark.has(value)) return value;
      mark.add(value);
      let changed = false;
      const out = value.map(item => {
        const next = logRedactValue(item, mark);
        if (next !== item) changed = true;
        return next;
      });
      return changed ? out : value;
    }
    if (value && typeof value === "object") {
      const mark = seen || new WeakSet();
      if (mark.has(value)) return value;
      mark.add(value);
      let changed = false;
      const out = {};
      for (const k of Object.keys(value)) {
        const next = logRedactValue(value[k], mark);
        if (next !== value[k]) changed = true;
        out[k] = next;
      }
      return changed ? out : value;
    }
    return value;
  }
  function logDisplayFields(l) {
    return logRedactValue(logEventFields(l));
  }
  function logRawDisplay(l) {
    return logRedactValue(l);
  }
  function logHTTPRequestLine(fields) {
    // 真实 http.request 字段：method / path / ms（见 internal/host/logging.go）。
    const method = logFieldText(fields.method) || L("noData");
    const path = logRedactAssetPath(logFieldText(fields.path)) || L("noData");
    const ms = logFieldText(fields.ms);
    return method + " " + path + (ms ? " · " + ms + " ms" : "");
  }
  function logGoalsRecovered(lang, fields) {
    const count = Number(fields.count) || 0, blocked = Number(fields.blocked) || 0, rounds = Number(fields.roundsClosed) || 0;
    if (lang === "zh") {
      if (!count && !blocked && !rounds) return "启动检查：没有需要恢复的目标。";
      return "启动检查：" + (count ? "恢复 " + count + " 个目标" : "没有恢复目标")
        + (blocked ? "，阻塞 " + blocked + " 个" : "") + (rounds ? "，自动关闭 " + rounds + " 个 round" : "") + "。";
    }
    if (!count && !blocked && !rounds) return "Startup check: no goals needed recovery.";
    return "Startup check: " + (count ? count + " goal(s) recovered" : "no goals recovered")
      + (blocked ? ", " + blocked + " blocked" : "") + (rounds ? ", " + rounds + " round(s) auto-closed" : "") + ".";
  }
  // [en title, en detail, zh title, zh detail]；detail 可以是模板字符串或函数（用于条件措辞）。
  const LOG_EXPLANATIONS = {
    "app.started": ["Host started", "Truss {version} is listening on {addr}.", "宿主已启动", "Truss {version} 正在监听 {addr}。"],
    "admin.token": ["Admin token file", "Admin token path: {path}. The token value itself is never written to the log.", "管理员 token 文件", "管理员 token 路径：{path}。日志不会记录 token 内容。"],
    "goals.recovered": ["Goal recovery check", f => logGoalsRecovered("en", f), "目标恢复检查", f => logGoalsRecovered("zh", f)],
    "goals.recovery.issue": ["Goal recovery issue", "A goal could not be fully reconciled during startup recovery: {detail}. Check the goal files under dataDir/projects/<id>/goals.", "目标恢复异常", "启动恢复时某个 goal 未能完全对账：{detail}。请检查 dataDir/projects/<id>/goals 下的目标文件。"],
    "runs.recovered": ["Recovered unfinished runs", "Recovered {count} unfinished run(s) left by the previous host process.", "恢复未结束的运行", "恢复了上一个宿主进程遗留的 {count} 个未结束 run。"],
    "registry opened": ["Plugin registry opened", "Loaded {installed} installed plugin(s) from {root}.", "插件注册表已打开", "从 {root} 加载了 {installed} 个已安装插件。"],
    "registry.recovered": ["Plugin registry rebuilt", "Rebuilt the plugin registry index under {root}: {recovered} plugin(s) recovered, {skipped} skipped.", "插件注册表已重建", "重建了 {root} 下的插件注册表索引：恢复 {recovered} 个插件，跳过 {skipped} 个。"],
    "registry.recovery.skipped": ["Registry recovery skipped an entry", "Skipped {path}: {reason}.", "注册表恢复跳过条目", "跳过 {path}：{reason}。"],
    "datadir.permissions.repaired": ["Data directory permissions repaired", "Repaired permissions under {root}.", "数据目录权限已修复", "已修复 {root} 下的权限。"],
    "host.ready.failed": ["Host readiness failed", "The host started, but its ready callback failed: {error}. Instance registration or discovery may be unavailable until this is fixed.", "宿主就绪失败", "宿主已启动，但就绪回调失败：{error}。修复前实例注册/发现可能不可用。"],
    "http.panic": ["HTTP handler panic", "Request {method} {path} panicked and returned 500. The stack trace is saved in the host crash log.", "HTTP 处理 panic", "请求 {method} {path} 触发 panic 并返回 500。堆栈保存在宿主崩溃现场日志中。"],
    "http.request": ["HTTP request", f => logHTTPRequestLine(f) + ".", "HTTP 请求", f => logHTTPRequestLine(f) + "。"],
    "plugin.installed": ["Plugin installed", "Installed {name} {version} (record {id}).", "插件已安装", "已安装 {name} {version}（记录 {id}）。"],
    "plugin.install.failed": ["Plugin installation failed", "The plugin package could not be installed: {error}.", "插件安装失败", "插件包无法安装：{error}。"],
    "plugin.uninstalled": ["Plugin uninstalled", "Removed plugin record {id}.", "插件已卸载", "已移除插件记录 {id}。"],
    "plugin.uninstall.failed": ["Plugin uninstall failed", "Could not uninstall plugin {id}: {error}.", "插件卸载失败", "无法卸载插件 {id}：{error}。"],
    "plugin.activate.failed": ["Plugin activation failed", "The plugin change was applied, but rebuilding plugin runtimes failed: {error}. Restart the host or fix the plugin runtime.", "插件激活失败", "插件变更已执行，但重建插件运行时失败：{error}。请重启宿主或修复插件运行时。"],
    "plugin.deactivate.failed": ["Plugin deactivation failed", "Reloading plugin runtimes after a change failed: {error}.", "插件停用失败", "插件变更后重新加载插件运行时失败：{error}。"],
    "plugin.purged": ["Plugin purged", "Uninstalled plugin {id} and removed its data directory.", "插件数据已清除", "已卸载插件 {id} 并删除其数据目录。"],
    "plugin.purge.failed": ["Plugin purge failed", "Could not remove plugin {id} together with its data: {error}.", "插件数据清除失败", "无法连同数据一起移除插件 {id}：{error}。"],
    "plugin.reopen.failed": ["Plugin reopen failed", "Could not reopen plugin {plugin} after a change: {error}. Workflows that depend on it may fail.", "插件重新打开失败", "变更后无法重新打开插件 {plugin}：{error}。依赖它的 workflow 可能失败。"],
    "plugin.call": ["Plugin call", f => (logFieldText(f.caller) || L("noData")) + " called " + logCallTarget(f) + (f.depth !== undefined ? " (depth " + logFieldText(f.depth) + ")" : "") + ".", "插件调用", f => (logFieldText(f.caller) || L("noData")) + " 调用了 " + logCallTarget(f) + (f.depth !== undefined ? "（深度 " + logFieldText(f.depth) + "）" : "") + "。"],
    "plugin.call.denied": ["Plugin call denied", f => (logFieldText(f.caller) || L("noData")) + " → " + logCallTarget(f) + " was denied: " + logWhy(f) + ".", "插件调用被拒绝", f => (logFieldText(f.caller) || L("noData")) + " → " + logCallTarget(f) + " 被拒绝：" + logWhy(f) + "。"],
    "plugin.call.error": ["Plugin call failed", f => (logFieldText(f.caller) || L("noData")) + " → " + logCallTarget(f) + " failed: " + (logFieldText(f.error) || L("noData")) + ".", "插件调用失败", f => (logFieldText(f.caller) || L("noData")) + " → " + logCallTarget(f) + " 调用失败：" + (logFieldText(f.error) || L("noData")) + "。"],
    "plugin.call_record.failed": ["Plugin call record failed", "Could not write call record {callId}: {error}. The call itself may have succeeded, but the audit trail is incomplete.", "插件调用记录写入失败", "写入调用记录 {callId} 失败：{error}。调用本身可能已成功，但调用记录不完整。"],
    "plugin.standalone_call": ["Standalone plugin call", "Called {plugin}.{tool} (status {status}, {durationMs} ms).", "独立插件调用", "调用了 {plugin}.{tool}（状态 {status}，耗时 {durationMs} ms）。"],
    "plugin.idle.reclaimed": ["Idle plugin reclaimed", "Stopped idle plugin runtime(s): {plugins}.", "空闲插件已回收", "已停止空闲插件运行时：{plugins}。"],
    "plugin.ui.project_runtime.start_failed": ["Plugin UI project runtime failed to start", "Could not start the runtime for project {projectId} while serving a plugin UI call: {error}.", "插件 UI 项目 runtime 启动失败", "处理插件 UI 调用时无法启动项目 {projectId} 的 runtime：{error}。"],
    "bus.publish": ["Bus publish", "{caller} published an event to topic {topic}.", "事件总线发布", "{caller} 向主题 {topic} 发布了一条事件。"],
    "bus.publish.denied": ["Bus publish denied", f => (logFieldText(f.caller) || L("noData")) + " → topic " + (logFieldText(f.topic) || L("noData")) + " publish denied: " + logWhy(f) + ".", "事件总线发布被拒绝", f => (logFieldText(f.caller) || L("noData")) + " 向主题 " + (logFieldText(f.topic) || L("noData")) + " 发布事件被拒绝：" + logWhy(f) + "。"],
    "bus.publish.error": ["Bus publish failed", "Publishing to topic {topic} failed: {error}.", "事件总线发布失败", "向主题 {topic} 发布事件失败：{error}。"],
    "bus.publish.delivery.failed": ["Bus delivery failed", "Could not deliver topic {topic} to subscriber {subscriber}: {error}.", "事件总线投递失败", "无法把主题 {topic} 投递给订阅者 {subscriber}：{error}。"],
    "bus.subscribe": ["Bus subscribe", "{caller} subscribed to topic {topic}.", "事件总线订阅", "{caller} 订阅了主题 {topic}。"],
    "bus.subscribe.denied": ["Bus subscribe denied", f => (logFieldText(f.caller) || L("noData")) + " → topic " + (logFieldText(f.topic) || L("noData")) + " subscribe denied: " + logWhy(f) + ".", "事件总线订阅被拒绝", f => (logFieldText(f.caller) || L("noData")) + " 订阅主题 " + (logFieldText(f.topic) || L("noData")) + " 被拒绝：" + logWhy(f) + "。"],
    "runs.cache.cleanup.failed": ["Run cache cleanup failed", "Could not clean up old run cache entries: {error}. Disk usage may keep growing until the next successful cleanup.", "运行缓存清理失败", "清理旧运行缓存失败：{error}。在下一次成功清理前，磁盘占用可能继续增长。"],
    "round.journal.append_failed": ["Round journal append failed", "Could not write to the round journal for run {runId}: {error}. Journal records for this run may be incomplete.", "Round journal 追加失败", "无法为 run {runId} 写入 round journal：{error}。该运行的 journal 记录可能不完整。"],
    "round.journal.error_record_failed": ["Round journal error record failed", "Could not record the run error in the round journal for run {runId}: {error}.", "Round journal 错误记录写入失败", "无法在 run {runId} 的 round journal 中记录错误：{error}。"],
    "capability.denied": ["Capability denied", f => "Plugin " + (logFieldText(f.plugin) || L("noData")) + " capability " + logCapabilityTarget(f) + " was denied: " + logWhy(f) + ".", "能力调用被拒绝", f => "插件 " + (logFieldText(f.plugin) || L("noData")) + " 的能力 " + logCapabilityTarget(f) + " 被拒绝：" + logWhy(f) + "。"],
    "capability.error": ["Capability call failed", f => "Plugin " + (logFieldText(f.plugin) || L("noData")) + " capability " + logCapabilityTarget(f) + " failed: " + (logFieldText(f.error) || L("noData")) + ".", "能力调用失败", f => "插件 " + (logFieldText(f.plugin) || L("noData")) + " 调用能力 " + logCapabilityTarget(f) + " 失败：" + (logFieldText(f.error) || L("noData")) + "。"],
    "capability.call": ["Capability call", f => "Plugin " + (logFieldText(f.plugin) || L("noData")) + " called capability " + logCapabilityTarget(f) + ".", "能力调用", f => "插件 " + (logFieldText(f.plugin) || L("noData")) + " 调用了能力 " + logCapabilityTarget(f) + "。"]
  };
  const LOG_FAMILY_FALLBACKS = [
    { re: /^bus\./, en: ["Bus event", "Event bus activity."], zh: ["事件总线事件", "事件总线活动。"] },
    { re: /^plugin\./, en: ["Plugin event", "Plugin lifecycle or call activity."], zh: ["插件事件", "插件生命周期或调用活动。"] },
    { re: /^round\.journal\./, en: ["Round journal event", "Round journal activity."], zh: ["Round journal 事件", "Round journal 相关活动。"] },
    { re: /^capability\./, en: ["Capability event", "Plugin capability activity."], zh: ["能力调用事件", "插件能力调用活动。"] }
  ];
  function logUnknownSummary(fields) {
    const entries = fields && typeof fields === "object" && !Array.isArray(fields) ? Object.entries(fields) : [];
    if (!entries.length) return L("noFields");
    return entries.map(([key, value]) => key + "=" + clipText(logFieldText(value), 120)).join(" · ");
  }
  function logExplanation(l) {
    const name = logEventName(l), fields = logEventFields(l);
    let result;
    if (Object.prototype.hasOwnProperty.call(LOG_EXPLANATIONS, name)) {
      const entry = LOG_EXPLANATIONS[name];
      const loc = state.lang === "zh" ? 2 : 0;
      const detail = entry[loc + 1];
      result = { title: entry[loc], detail: typeof detail === "function" ? detail(fields) : logFill(detail, fields), known: true };
    } else {
      const family = LOG_FAMILY_FALLBACKS.find(x => x.re.test(name));
      if (family) {
        const pair = state.lang === "zh" ? family.zh : family.en;
        result = { title: pair[0], detail: pair[1] + " " + L("logFieldsDetail", {fields: logUnknownSummary(fields)}), known: true };
      } else {
        result = { title: name || L("logUnknownEvent"), detail: L("logUnknown", {fields: logUnknownSummary(fields)}), known: false };
      }
    }
    // 解释文本可能拼接 path/error/detail 等任意字段，展示前统一脱敏 asset token。
    result.title = logRedactAssetPath(result.title);
    result.detail = logRedactAssetPath(result.detail);
    return result;
  }
  function logSortNewestFirst(logs) {
    // /v1/workbench/snapshot 的 logs 来自 logging.Recent，已按时间正序返回；
    // 直接逆序即最新在上。不能按 ts 的日内时间比较：跨午夜时 23:59 会排在 00:00 之前。
    return Array.isArray(logs) ? logs.slice().reverse() : [];
  }
  function logVisibleEntries(logs, projects) {
    const q = String(state.logQuery || "").toLowerCase();
    const chosenProject = (projects || []).find(p => p.id === state.logProject);
    return logSortNewestFirst(Array.isArray(logs) ? logs : []).filter(l => {
      if (state.logHideHttp && logEventName(l) === "http.request") return false;
      if (state.logLevel && logEventLevel(l) !== state.logLevel) return false;
      if (chosenProject) {
        const text = JSON.stringify(l).toLowerCase();
        if (!text.includes(String(chosenProject.name || "").toLowerCase()) && !text.includes(String(chosenProject.id || "").toLowerCase())) return false;
      }
      if (q) {
        const ex = logExplanation(l);
        const hay = (JSON.stringify(l) + " " + ex.title + " " + ex.detail).toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }
  function logFieldDetail(fields) {
    const entries = fields && typeof fields === "object" && !Array.isArray(fields) ? Object.entries(fields) : [];
    if (!entries.length) return `<p class="muted small">${esc(L("noFields"))}</p>`;
    return `<dl class="log-detail-fields">${entries.map(([key, value]) => {
      const raw = logFieldText(value);
      const long = raw.length > 220 || raw.includes("\n");
      return `<dt>${esc(key)}</dt><dd>${long ? `<pre class="pre log-long-value">${esc(raw)}</pre>` : `<span class="mono">${esc(raw)}</span>`}</dd>`;
    }).join("")}</dl>`;
  }
  function renderLogDetail(l) {
    const key = logDetailKey(l), name = logEventName(l), ts = logEventTS(l), level = logEventLevel(l);
    const ex = logExplanation(l);
    return `<section class="panel log-detail-panel" id="log-detail"><div class="panel-head"><h2>${esc(L("logDetail"))}</h2><span class="muted small mono">${esc(name || L("noData"))}</span></div><div class="panel-body log-detail">
      <div class="log-detail-lead"><span class="badge log-level ${logLevelClass(level)}">${esc(level || "info")}</span><strong class="log-detail-title">${esc(ex.title)}</strong></div>
      <time class="log-time mono log-detail-time" title="${esc(ts)}">${esc(logTimeLabel(ts))}</time>
      <p class="log-detail-explain">${esc(ex.detail)}</p>
      <dl class="kv log-detail-meta"><dt>${esc(L("event"))}</dt><dd class="mono">${esc(name || L("noData"))}</dd><dt>${esc(L("time"))}</dt><dd class="mono">${esc(ts || L("noData"))}</dd><dt>${esc(L("level"))}</dt><dd>${esc(level || "info")}</dd></dl>
      <h4>${esc(L("fields"))}</h4>
      ${logFieldDetail(logDisplayFields(l))}
      <details${detailKeyAttr(key)}><summary>${esc(L("rawJson"))}</summary><pre class="pre">${esc(JSON.stringify(logRawDisplay(l), null, 2))}</pre></details>
    </div></section>`;
  }
  function renderLogs(s) {
    const logs = Array.isArray(s.logs) ? s.logs : [];
    const projects = s.projects || [];
    const levels = [...new Set(logs.map(logEventLevel).filter(Boolean))].sort();
    const visible = logVisibleEntries(logs, projects);
    let selectedKey = "";
    let selected = null;
    if (state.logSelected && visible.some(l => logDetailKey(l) === state.logSelected)) {
      selectedKey = state.logSelected;
      selected = visible.find(l => logDetailKey(l) === selectedKey) || null;
    } else if (visible.length) {
      selected = visible[0];
      selectedKey = logDetailKey(selected);
    }
    state.logSelected = selectedKey;
    const rows = visible.map(l => {
      const key = logDetailKey(l), level = logEventLevel(l), ex = logExplanation(l);
      const sel = key === selectedKey;
      return `<button type="button" class="log-entry" data-log-key="${esc(key)}" role="option" aria-selected="${sel}">
        <span class="log-row-line"><span class="badge log-level ${logLevelClass(level)}">${esc(level || "info")}</span><strong class="log-row-title">${esc(ex.title)}</strong><time class="log-time mono" title="${esc(logEventTS(l))}">${esc(logTimeLabel(logEventTS(l)))}</time></span>
        <span class="log-row-sub"><span class="log-row-explain">${esc(clipText(ex.detail, 180))}</span><span class="log-row-event mono">${esc(logEventName(l))}</span></span>
        <span class="log-fields log-row-fields">${logFieldSummary(logDisplayFields(l))}</span>
      </button>`;
    }).join("");
    const hideToggle = `<label class="log-http-toggle" title="${esc(L("hideHttp"))}"><input type="checkbox" id="log-hide-http"${state.logHideHttp ? " checked" : ""}> ${esc(L("hideHttp"))}</label>`;
    const countText = esc(L("eventsCount",{n:visible.length,total:logs.length}));
    const count = `<span class="muted small" id="log-count">${countText}</span>`;
    const filters = `<div class="filters log-filters"><input id="log-search" type="search" placeholder="${esc(L("filterPlaceholder"))}" value="${esc(state.logQuery)}"><select id="log-level"><option value="">${esc(L("allLevels"))}</option>${levels.map(lv => `<option value="${esc(lv)}"${lv === state.logLevel ? " selected" : ""}>${esc(lv)}</option>`).join("")}</select><select id="log-project-filter"><option value="">${esc(L("allProjects"))}</option>${projects.map(p => `<option value="${esc(p.id)}"${p.id === state.logProject ? " selected" : ""}>${esc(p.name)}</option>`).join("")}</select>${hideToggle}${count}</div>`;
    const emptyText = logs.length ? L("noVisibleLogs") : L("noLogs");
    const listPanel = `<section class="panel log-list-panel"><div class="panel-head"><h2>${esc(L("logList"))}</h2><span class="muted small">${countText}</span></div>${visible.length ? `<div class="log-list" id="log-list" role="listbox" aria-label="${esc(L("logList"))}">${rows}</div>` : `<div class="empty">${esc(emptyText)}</div>`}</section>`;
    const detailPanel = selected ? renderLogDetail(selected) : `<section class="panel log-detail-panel" id="log-detail"><div class="empty">${esc(emptyText)}</div></section>`;
    return `${filters}<div class="logs-split">${listPanel}${detailPanel}</div>`;
  }
  function selectLog(key) { state.logSelected = String(key || ""); render(); }
  function setHideHttp(value) { state.logHideHttp = !!value; render(); }
  function renderBuild(s) {
    const src = s.buildSources || [];
    const logs = (s.logs || []).filter(l => String(l.Name || l.name || "").toLowerCase().includes("build"));
    return `<div class="notice">${esc(L("buildNotice"))}</div>
      <div class="cards"><div class="card"><div class="label">${esc(L("sourceFolders"))}</div><div class="value">${src.length}</div><div class="hint">${esc(L("sourceFoldersHint"))}</div></div></div>
      <section class="panel"><div class="panel-head"><h2>${esc(L("sourceFolders"))}</h2></div>${src.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("source"))}</th><th>${esc(L("files",{n:""}).trim())}</th><th>${esc(L("updated"))}</th></tr></thead><tbody>
      ${src.map(x => `<tr><td><strong>${esc(x.name)}</strong></td><td>${esc(L("files",{n:x.files}))}</td><td>${esc(x.updatedAt || "")}</td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noSources"))}</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("buildPlan"))}</h2></div><div class="panel-body"><p>${esc(L("buildPlanText"))}</p><pre class="pre">truss build &lt;source-dir&gt;
truss plugin install &lt;generated.zip&gt;</pre></div></section>
      <section class="panel"><div class="panel-head"><h2>${esc(L("buildHistory"))}</h2><span class="muted small">${esc(L("eventsCount",{n:logs.length,total:logs.length}))}</span></div>${logs.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("time"))}</th><th>${esc(L("event"))}</th><th>${esc(L("fields"))}</th></tr></thead><tbody>${logs.map(l=>`<tr><td>${esc(l.TS||l.ts||"")}</td><td>${esc(logRedactAssetPath(l.Name||l.name||""))}</td><td><details${detailKeyAttr(logDetailKey(l))}><summary>${esc(L("fieldsTitle"))}</summary><pre class="pre">${esc(JSON.stringify(logDisplayFields(l),null,2))}</pre></details></td></tr>`).join("")}</tbody></table></div>` : `<div class="empty">${esc(L("noBuildEvents"))}</div>`}</section>`;
  }
  function hookCurrentScope() {
    return state.hookScope === "project" && state.hookProjectId ? "project" : "global";
  }
  // CR-379：继承值按当前编辑 scope 计算，Global 不继承项目覆盖（effective 含项目值，不能给 Global 用）。
  function hookInheritedValue(h, scopeName, key) {
    const defaults = (h && h.defaults) || {};
    if (scopeName === "project") {
      const g = (h.global && h.global.prompts) || {};
      return Object.prototype.hasOwnProperty.call(g, key) ? (g[key] ?? "") : (defaults[key] ?? "");
    }
    return defaults[key] ?? "";
  }
  function hookRowView(h, key) {
    const scopeName = hookCurrentScope();
    const scope = (scopeName === "project" ? h.project : h.global) || {};
    const raw = scope.prompts || {};
    const inherited = hookInheritedValue(h, scopeName, key);
    let enabled = Object.prototype.hasOwnProperty.call(raw, key);
    let value = enabled ? (raw[key] ?? "") : inherited;
    const draft = state.hookDraft || {};
    if (Object.prototype.hasOwnProperty.call(draft, key)) {
      enabled = !!draft[key].enabled;
      value = enabled ? (draft[key].value ?? "") : inherited;
    }
    return { enabled, value, inherited };
  }
  function hookPreviewText(h) {
    const p = {hook_event:"session-start",host:"claude-code",tool:"Edit",project_name:"demo",project_root:h.projectRoot || "/project",workflow_ids:"default",active_round_id:"round-example",active_round_workflow:"default",active_round_node:"check",owner_session:"session-example",lease_expires_at:"2026-01-01T01:00:00Z",read_rounds:"round-read(owner)",goal_id:"goal-example",goal_text:"Finish the task",goal_stage:"dev",goal_rounds:"1",goal_max_rounds:"15",goal_no_progress:"0",goal_instructions:"；下一步：实现并验证",goal_last_error:"",goal_reason:"预算耗尽",stop_hook_active:"true",goal_status:"blocked"};
    return hookServerKeys(h).map(k => {
      const row = hookRowView(h, k);
      const text = row.enabled ? row.value : row.inherited;
      return `[${k}]\n` + String(text).replace(/\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g, (m, name) => Object.prototype.hasOwnProperty.call(p, name) ? p[name] : m);
    }).join("\n\n");
  }
  // CR-378：只替换预览节点的文本，不重渲染 textarea，避免输入时丢失焦点/光标。
  function updateHookPreview() {
    const el = $("#hook-preview-text");
    if (el && state.hookData) el.textContent = hookPreviewText(state.hookData);
  }
  // 0117 Hooks：按使用时机分组导航；17 个 key 与 hookconfig.Keys 一致，未知 key 归入“其他”。
  const HOOK_GROUPS = [
    { id:"sessionStart", titleKey:"hookGroupSessionStart", keys:["sessionStartIntro","sessionStartWorkflows","sessionStartOwnedRound","sessionStartInheritedRound","sessionStartOtherWriteRound","sessionStartReadRounds","sessionStartGoal"] },
    { id:"preEdit", titleKey:"hookGroupPreEdit", keys:["preToolNoRound","preToolOtherOwner","preToolGoalStageMismatch"] },
    { id:"postEdit", titleKey:"hookGroupPostEdit", keys:["postToolVerify"] },
    { id:"stopGoal", titleKey:"hookGroupStopGoal", keys:["stopRoundOpen","stopGoalBlocked","stopGoalExhausted","stopGoalDone","stopGoalHalted","stopGoalHostError"] },
    { id:"other", titleKey:"hookGroupOther", keys:[] }
  ];
  const HOOK_META = {
    sessionStartIntro: { en:["Session start intro","Shown when a session starts; explains this project's Truss workflow rules."], zh:["会话开始说明","会话开始时显示，说明本项目的 Truss workflow 治理规则。"] },
    sessionStartWorkflows: { en:["Available workflows","Lists the available workflows and when a write round is needed."], zh:["可用 workflow","列出可用 workflow，以及何时需要开启 write round。"] },
    sessionStartOwnedRound: { en:["Owned write round","Shown when this session owns the active write round."], zh:["当前会话的 write round","当前会话持有 active write round 时显示。"] },
    sessionStartInheritedRound: { en:["Inherited write round","Shown to a child session that inherits its parent's active write round."], zh:["继承的 write round","子会话继承父会话 active write round 时显示。"] },
    sessionStartOtherWriteRound: { en:["Other session's write round","Warns that another session is editing the project."], zh:["其他会话的 write round","提醒另一个会话正在修改这个项目。"] },
    sessionStartReadRounds: { en:["Active read rounds","Lists active read-only rounds (they do not hold the write lock)."], zh:["活动 read round","列出活动的只读 round（不占写锁）。"] },
    sessionStartGoal: { en:["Active goal context","Shows the active goal, stage and budget when the session is attached to a goal."], zh:["活动 Goal 上下文","会话关联活动 goal 时显示目标、阶段与预算。"] },
    preToolNoRound: { en:["No write round before edit","Reminder shown before an edit when no active write round exists."], zh:["编辑前未开 write round","没有 active write round 时，在编辑前提醒先开 round。"] },
    preToolOtherOwner: { en:["Write round owned by another session","Shown before an edit when the active write round belongs to another session."], zh:["write round 属于其他会话","active write round 属于其他会话时，在编辑前阻止并提示等待。"] },
    preToolGoalStageMismatch: { en:["Goal stage mismatch","Shown when the current round does not belong to the active goal's stage."], zh:["Goal 阶段不匹配","当前 round 不属于活动 goal 的阶段时显示。"] },
    postToolVerify: { en:["Verify after edit","Reminder after an edit to verify with the orchestrated workflow."], zh:["编辑后验证","编辑后提醒用编排好的 workflow 验证。"] },
    stopRoundOpen: { en:["Write round still open","Shown when a session tries to stop while its write round is still open."], zh:["write round 尚未收口","会话尝试停止但 write round 尚未 finish 时显示。"] },
    stopGoalBlocked: { en:["Goal stage blocked","Shown when a goal stage has not passed acceptance, with the next step."], zh:["Goal 阶段阻塞","goal 阶段尚未通过验收时显示，并给出下一步。"] },
    stopGoalExhausted: { en:["Goal budget exhausted","Shown when the goal stops advancing because the round budget is used up."], zh:["Goal 预算耗尽","goal 因轮次预算耗尽而停止自动推进时显示。"] },
    stopGoalDone: { en:["Goal complete","Shown when all goal stages have passed."], zh:["Goal 已完成","goal 全部阶段通过时显示。"] },
    stopGoalHalted: { en:["Goal halted","Shown when the goal has stopped and needs human attention."], zh:["Goal 已停止","goal 已停止、需要人工查看时显示。"] },
    stopGoalHostError: { en:["Goal host error","Shown when deterministic acceptance cannot run (host unreachable or check failed)."], zh:["Goal 宿主错误","宿主不可达或确定性验收出错时显示。"] }
  };
  const HOOK_FALLBACK = { en:["Custom template","Custom or unknown template key; no built-in explanation is available."], zh:["自定义模板","自定义或未知模板 key，暂无内置说明。"] };
  function hookKeyMeta(key) {
    const m = HOOK_META[key];
    const pair = m ? (state.lang === "zh" ? m.zh : m.en) : (state.lang === "zh" ? HOOK_FALLBACK.zh : HOOK_FALLBACK.en);
    return { name: pair[0], desc: pair[1] };
  }
  function hookKeyName(key) { return hookKeyMeta(key).name; }
  function hookKeyDesc(key) { return hookKeyMeta(key).desc; }
  function hookServerKeys(h) {
    const keys = Array.isArray(h && h.keys) ? h.keys.filter(k => typeof k === "string" && k) : [];
    return keys.length ? keys : Object.keys(HOOK_META);
  }
  function hookGroupList(keys) {
    const known = new Set();
    const out = HOOK_GROUPS.map(g => {
      const gk = g.keys.filter(k => keys.includes(k));
      gk.forEach(k => known.add(k));
      return { id:g.id, title:L(g.titleKey), keys:gk };
    });
    const extra = keys.filter(k => !known.has(k));
    if (extra.length) {
      const other = out.find(g => g.id === "other");
      if (other) other.keys = extra;
    }
    return out.filter(g => g.keys.length);
  }
  function hookSourceHint(h, key) {
    const row = hookRowView(h, key);
    if (row.enabled) return L("hookSourceOverride");
    if (hookCurrentScope() === "project") {
      const g = (h && h.global && h.global.prompts) || {};
      return Object.prototype.hasOwnProperty.call(g, key) ? L("hookSourceGlobal") : L("hookSourceDefault");
    }
    return L("hookSourceDefault");
  }
  function hookByteLength(value) {
    const s = String(value == null ? "" : value);
    try { if (typeof TextEncoder !== "undefined") return new TextEncoder().encode(s).length; } catch {}
    // 回退：按 UTF-8 编码规则逐码点计数（后端 MaxTemplateSize 以字节计，不能用 JS UTF-16 length）。
    let n = 0;
    for (let i = 0; i < s.length; i++) {
      const c = s.charCodeAt(i);
      if (c < 0x80) n += 1;
      else if (c < 0x800) n += 2;
      else if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length) {
        const d = s.charCodeAt(i + 1);
        if (d >= 0xdc00 && d <= 0xdfff) { n += 4; i++; } else n += 3;
      } else n += 3;
    }
    return n;
  }
  function hookCharText(value) { return L("hookCharCount", {n:hookByteLength(value)}); }
  function renderHookRow(h, key, active) {
    const row = hookRowView(h, key);
    const badge = row.enabled ? L("hookOverride") : L("hookInherit");
    const meta = hookKeyMeta(key);
    return `<div class="hook-row" data-hook-row="${esc(key)}"${active ? "" : " hidden"}>
      <div class="hook-row-head"><div><h3 class="hook-row-title">${esc(meta.name)}</h3><div class="mono muted small">${esc(key)}</div></div><span class="badge">${esc(badge)}</span></div>
      <p class="hook-desc muted">${esc(meta.desc)}</p>
      <div class="hook-controls"><label class="hook-override small"><input type="checkbox" data-hook-enabled="${esc(key)}" ${row.enabled ? "checked" : ""}> ${esc(L("hookOverride"))}</label><span class="muted small" data-hook-source="${esc(key)}">${esc(hookSourceHint(h, key))}</span><span class="muted small hook-char-count"${active ? ' id="hook-char-count"' : ""}>${esc(hookCharText(row.value))}</span></div>
      <textarea class="hook-template" data-hook-key="${esc(key)}" rows="10" spellcheck="false" aria-label="${esc(meta.name)}" ${row.enabled ? "" : "disabled"}>${esc(row.value)}</textarea>
    </div>`;
  }
  function renderHooks(s) {
    const h = state.hookData, projects = s.projects || [];
    if (!h) {
      if (state.hookLoading) return `<section class="panel"><div class="empty">${esc(L("hookLoading"))}</div></section>`;
      if (state.hookError) return `<section class="panel"><div class="notice">${esc(L("hookLoadFail", {message:state.hookError}))}</div></section>`;
      return `<section class="panel"><div class="empty">${esc(L("hookNoData"))}</div></section>`;
    }
    const scopeName = hookCurrentScope();
    const scope = (scopeName === "project" ? h.project : h.global) || { prompts: {} };
    const keys = hookServerKeys(h), params = h.params || [], pid = state.hookProjectId || "";
    if (!state.hookActiveKey || !keys.includes(state.hookActiveKey)) state.hookActiveKey = keys[0] || "";
    const activeKey = state.hookActiveKey;
    const projectOptions = projects.map(p => `<option value="${esc(p.id)}"${p.id === pid ? " selected" : ""}>${esc(p.name)} (${esc(p.id)})</option>`).join("");
    const claude = (h.install || {}).claudeCode || {}, dsh = (h.install || {}).dsh || {};
    const rows = keys.map(key => renderHookRow(h, key, key === activeKey)).join("");
    const groups = hookGroupList(keys);
    const nav = groups.map(g => `<div class="hook-group" data-hook-group="${esc(g.id)}"><div class="hook-group-title">${esc(g.title)}</div>${g.keys.map(key => {
      const row = hookRowView(h, key);
      const badge = row.enabled ? L("hookOverride") : L("hookInherit");
      return `<button type="button" class="hook-nav-item${key === activeKey ? " active" : ""}" data-hook-select="${esc(key)}" aria-current="${key === activeKey ? "true" : "false"}"><span class="hook-nav-main"><span class="hook-nav-name">${esc(hookKeyName(key))}</span><span class="hook-nav-key mono">${esc(key)}</span></span><span class="badge">${esc(badge)}</span></button>`;
    }).join("")}</div>`).join("");
    const warnings = (h.warnings || []).map(w => `<li>${esc(w)}</li>`).join("");
    return `<div class="notice">${esc(L("hookIntro"))}</div>
      ${state.hookDirty ? `<div class="notice">${esc(L("hookUnsaved"))}</div>` : ""}
      <section class="panel"><div class="panel-body"><div class="row"><label>${esc(L("hookProject"))}: ${projects.length ? `<select id="hook-project">${projectOptions}</select>` : esc(L("hookNoProjects"))}</label><div class="row-actions"><button class="ghost${scopeName === "global" ? " active" : ""}" data-hook-scope="global" type="button">${esc(L("hookScopeGlobal"))}</button><button class="ghost${scopeName === "project" ? " active" : ""}" data-hook-scope="project" type="button" ${pid ? "" : "disabled"}>${esc(L("hookScopeProject"))}</button><button class="ghost" id="hook-reload" type="button">${esc(L("hookLoadBtn"))}</button></div></div>
        <dl class="kv"><dt>${esc(L("hookGlobalPath"))}</dt><dd class="mono">${esc(h.globalPath || "")}</dd><dt>${esc(L("hookProjectPath"))}</dt><dd class="mono">${esc(h.projectPath || "")}</dd></dl>
        ${warnings ? `<h3>${esc(L("hookWarnings"))}</h3><ul>${warnings}</ul>` : ""}
        ${scope.error ? `<div class="notice">${esc(scope.error)}</div>` : ""}
        <h3>${esc(L("hookInstalled"))}</h3><ul><li>${esc(L("hookClaudeInstalled"))}: ${claude.installed ? esc(L("hookPresent")) : esc(L("hookAbsent"))} <span class="mono muted small">${esc(claude.path || "")}</span></li><li>${esc(L("hookDshBundle"))}: ${dsh.bundlePresent ? esc(L("hookPresent")) : esc(L("hookAbsent"))} <span class="mono muted small">${esc(dsh.bundlePath || "")}</span></li><li>${esc(L("hookDshPrompt"))}: ${dsh.promptPresent ? esc(L("hookPresent")) : esc(L("hookAbsent"))} <span class="mono muted small">${esc(dsh.promptPath || "")}</span></li></ul>
      </div></section>
      <div class="hooks-split">
        <aside class="panel hook-nav-panel"><div class="panel-head"><h2>${esc(L("hookNav"))}</h2><span class="muted small">${esc(keys.length)}</span></div><div class="panel-body"><p class="muted small hook-nav-hint">${esc(L("hookNavHint"))}</p><nav class="hook-groups" aria-label="${esc(L("hookNav"))}">${nav}</nav></div></aside>
        <div class="hook-main">
          <section class="panel hook-editor-panel">
            <div class="panel-head hook-editor-bar"><div><h2>${esc(hookKeyName(activeKey))}</h2><div class="mono muted small">${esc(activeKey)} · ${esc(scopeName === "project" ? L("hookScopeProject") : L("hookScopeGlobal"))}</div></div><div class="row-actions"><span id="hook-dirty-flag" class="badge warn"${state.hookDirty ? "" : " hidden"}>${esc(L("hookUnsavedShort"))}</span><button class="primary" id="hook-save" type="button">${esc(L("hookSave"))}</button><button class="ghost danger" id="hook-reset" type="button">${esc(L("hookReset"))}</button></div></div>
            <div class="panel-body">
              ${rows}
              <div class="hook-params"><h3>${esc(L("hookParams"))}</h3><p class="muted small">${esc(L("hookParamHint"))}</p><div class="row-actions">${params.map(p => `<button class="ghost" type="button" data-hook-param="${esc(p)}">{{${esc(p)}}}</button>`).join("")}</div><p class="muted small">${esc(L("hookClearHint"))}</p></div>
            </div>
          </section>
          <section class="panel hook-preview-panel"><div class="panel-head"><h2>${esc(L("hookPreview"))} · ${esc(scopeName === "project" ? L("hookScopeProject") : L("hookScopeGlobal"))}</h2></div><div class="panel-body"><pre class="pre" id="hook-preview-text">${esc(hookPreviewText(h))}</pre></div></section>
        </div>
      </div>`;
  }
  function autoGrowHookTextarea(ta) {
    if (!ta || !ta.style) return;
    ta.style.height = "auto";
    const h = Number(ta.scrollHeight);
    if (Number.isFinite(h) && h > 0) ta.style.height = Math.max(240, h + 2) + "px";
  }
  function syncHookEditorUI() {
    const key = state.hookActiveKey;
    if (!key) return;
    const ta = document.querySelector(`textarea[data-hook-key="${key}"]`);
    const counter = $("#hook-char-count");
    if (counter && ta) counter.textContent = hookCharText(ta.value);
    autoGrowHookTextarea(ta);
  }
  function markHookDirty() {
    state.hookDirty = true;
    const flag = $("#hook-dirty-flag");
    if (flag) flag.hidden = false;
  }
  function setHookBadge(key, text) {
    const navBadge = document.querySelector(`[data-hook-select="${key}"] .badge`);
    if (navBadge) navBadge.textContent = text;
  }
  function selectHookTemplate(key) {
    if (!state.hookData || !key) return;
    const keys = hookServerKeys(state.hookData);
    if (!keys.includes(key) || state.hookActiveKey === key) return;
    state.hookActiveKey = key;
    render();
  }

  function render() {
    const s = state.snap || {};
    const v = state.view;
    const content = $("#content");
    const openRun = v === "runs" ? state.openRun : "";
    const openDetails = captureDetailState(content);
    if (v === "runs") {
      // 记住当前已展开的行（含 state.openRun）：分页外的行保持可见，重绘后缺缓存会再次触发加载。
      const openIds = {};
      if (openRun) openIds[openRun] = true;
      if (openDetails && typeof openDetails.forEach === "function") {
        openDetails.forEach(key => {
          if (typeof key === "string" && key.indexOf("run:") === 0) {
            const rest = key.slice(4);
            if (rest && rest.indexOf(":") < 0) openIds[rest] = true;
          }
        });
      }
      state.runOpenIds = openIds;
    }
    const scrollState = captureScrollState(content);
    const scrollY = typeof window.scrollY === "number" ? window.scrollY : 0;
    document.title = "Truss Workbench — " + pageTitle(v);
    $("#page-title").textContent = pageTitle(v);
    $$(".nav button").forEach(b => b.classList.toggle("active", b.dataset.view === v));
    if (v === "overview") content.innerHTML = renderOverview(s);
    else if (v === "projects") content.innerHTML = renderProjects(s);
    else if (v === "runs") content.innerHTML = renderRuns(s);
    else if (v === "rounds") content.innerHTML = renderRounds(s);
    else if (v === "plugins") content.innerHTML = renderPlugins(s);
    else if (v === "goals") content.innerHTML = renderGoals(s);
    else if (v === "logs") content.innerHTML = renderLogs(s);
    else if (v === "choreographer") content.innerHTML = renderChoreographer(s);
    else if (v === "build") content.innerHTML = renderBuild(s);
    else if (v === "hooks") content.innerHTML = renderHooks(s);
    else $("#content").textContent = L("unknownView");
    if (v === "runs") state.runsRenderedSig = runListSignature(s.runs || []);
    restoreDetailState(content, openDetails);
    restoreScrollState(content, scrollState);
    if (v === "runs" && state.openRun) state.openRun = "";
    if (scrollY && typeof window.scrollTo === "function") window.scrollTo(0, scrollY);
    $$("[data-action=go]").forEach(el => el.onclick = (e) => { e.preventDefault(); setView(el.dataset.view); });
    $$("[data-action=go-run]").forEach(el => el.onclick = (e) => { e.preventDefault(); state.openRun = el.dataset.run || ""; setView("runs"); });
    $$("[data-action=open-ui]").forEach(el => el.onclick = () => openPluginUI(el.dataset.plugin));
    $$("[data-action=cancel-run]").forEach(el => el.onclick = () => cancelRun(el));
    $$("[data-action=retry-run-detail]").forEach(el => el.onclick = () => retryRunDetail(el.dataset.run));
    $$("[data-action=load-more-runs]").forEach(el => el.onclick = () => loadMoreRuns());
    $$("details[data-run-detail]").forEach(d => {
      const onToggle = () => {
        const id = d.dataset.runDetail;
        if (!id) return;
        if (d.open) { state.runOpenIds[id] = true; ensureRunDetail(id); }
        else delete state.runOpenIds[id];
      };
      d.ontoggle = onToggle;
      // 同时监听 toggle 事件，兼容只派发事件的测试替身/浏览器实现（重复触发由 loading 状态去重）。
      if (typeof d.addEventListener === "function") d.addEventListener("toggle", onToggle);
    });
    $$("[data-action=approval]").forEach(el => el.onclick = () => decideApproval(el));
    $$("[data-action=load-journal]").forEach(el => el.onclick = () => loadRoundJournal(el));
    $$("[data-action=round-finish]").forEach(el => el.onclick = () => roundAction(el, "finish"));
    $$("[data-action=round-abort]").forEach(el => el.onclick = () => roundAction(el, "abort"));
    $$("[data-action=copy-cli]").forEach(el => el.onclick = () => copyRoundCLI(el));
    $$("[data-action=install-builtin]").forEach(el => el.onclick = () => installBuiltinPlugin(el));
    $$("[data-action=uninstall-plugin]").forEach(el => el.onclick = () => uninstallPlugin(el));
    $$("[data-action=start-plugin]").forEach(el => el.onclick = () => pluginLifecycle(el, "open"));
    $$("[data-action=close-plugin]").forEach(el => el.onclick = () => pluginLifecycle(el, "close"));
    const pluginUpload = $("#plugin-upload"); if (pluginUpload) pluginUpload.onclick = installPluginZip;
    $$("[data-hook-scope]").forEach(el => el.onclick = () => {
      if (el.disabled) return;
      if (el.dataset.hookScope === state.hookScope) return;
      if (state.hookDirty && !confirm(L("hookDiscardConfirm"))) return;
      state.hookScope = el.dataset.hookScope; state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = ""; render();
    });
    const hp = $("#hook-project"); if (hp) hp.onchange = () => {
      if (state.hookDirty && !confirm(L("hookDiscardConfirm"))) { hp.value = state.hookProjectId || ""; return; }
      state.hookProjectId = hp.value; state.hookLoadedKey = ""; state.hookData = null; state.hookDraft = null; state.hookDirty = false; ensureHooks(true); render();
    };
    const hr = $("#hook-reload"); if (hr) hr.onclick = () => { if (state.hookDirty && !confirm(L("hookDiscardConfirm"))) return; ensureHooks(true); };
    $$("[data-hook-select]").forEach(el => el.onclick = () => selectHookTemplate(el.dataset.hookSelect));
    $$("[data-hook-enabled]").forEach(cb => cb.onchange = () => {
      const key = cb.dataset.hookEnabled, ta = document.querySelector(`textarea[data-hook-key="${key}"]`); if (!ta || !state.hookData) return;
      const rowBefore = hookRowView(state.hookData, key);
      ta.disabled = !cb.checked; markHookDirty(); state.hookDraft = state.hookDraft || {};
      const nextValue = cb.checked ? ta.value : rowBefore.inherited;
      if (!cb.checked) ta.value = nextValue;
      state.hookDraft[key] = {enabled:cb.checked, value:nextValue};
      const rowEl = cb.closest ? cb.closest(".hook-row") : null;
      const badge = rowEl && rowEl.querySelector ? rowEl.querySelector(".badge") : null;
      if (badge) badge.textContent = cb.checked ? L("hookOverride") : L("hookInherit");
      setHookBadge(key, cb.checked ? L("hookOverride") : L("hookInherit"));
      const sourceEl = document.querySelector(`[data-hook-source="${key}"]`);
      if (sourceEl) sourceEl.textContent = hookSourceHint(state.hookData, key);
      updateHookPreview();
      if (key === state.hookActiveKey) syncHookEditorUI();
      if (cb.checked) ta.focus();
    });
    $$(".hook-template").forEach(ta => {
      ta.onfocus = () => { state.hookActiveKey = ta.dataset.hookKey; };
      ta.oninput = () => {
        markHookDirty(); state.hookDraft = state.hookDraft || {};
        state.hookDraft[ta.dataset.hookKey] = {enabled:!ta.disabled, value:ta.value};
        updateHookPreview();
        if (ta.dataset.hookKey === state.hookActiveKey) syncHookEditorUI();
      };
    });
    $$("[data-hook-param]").forEach(b => b.onclick = () => insertHookParam(b.dataset.hookParam));
    const hs = $("#hook-save"); if (hs) hs.onclick = saveHooks;
    const hreset = $("#hook-reset"); if (hreset) hreset.onclick = resetHooks;
    const goalStartBtn = $("#goal-start"); if (goalStartBtn) goalStartBtn.onclick = startGoal;
    $$("[data-action=goal-check]").forEach(el => el.onclick = () => goalAction(el, "check"));
    $$("[data-action=goal-finish]").forEach(el => el.onclick = () => goalAction(el, "finish"));
    $$("[data-action=goal-abort]").forEach(el => el.onclick = () => goalAction(el, "abort"));
    const search = $("#log-search"); if (search) search.oninput = () => { state.logQuery = search.value; render(); const n = $("#log-search"); if(n){ n.focus(); n.setSelectionRange(n.value.length,n.value.length); } };
    const logLevel = $("#log-level"); if (logLevel) logLevel.onchange = () => { state.logLevel = logLevel.value; render(); };
    const logProject = $("#log-project-filter"); if (logProject) logProject.onchange = () => { state.logProject = logProject.value; render(); };
    $$("[data-log-key]").forEach(el => el.onclick = () => selectLog(el.dataset.logKey));
    const hideHttp = $("#log-hide-http"); if (hideHttp) hideHttp.onchange = () => setHideHttp(hideHttp.checked);
    if (v === "hooks") syncHookEditorUI();
    if (v === "runs") Object.keys(state.runOpenIds || {}).forEach(id => ensureRunDetail(id));
    renderSignals();
  }
  async function loadSnap() { state.snap = await api("/v1/workbench/snapshot"); startLive(); }
  let liveES = null, liveReady = false;
  function stopLive() { if (liveES) { liveES.close(); liveES = null; } liveReady = false; }
  function startLive() {
    if (liveES || !state.autoRefresh || !state.me || !state.snap || typeof EventSource === "undefined" || document.hidden) return;
    const es = new EventSource("/v1/workbench/events");
    liveES = es;
    es.onopen = () => { if (liveES === es) liveReady = true; };
    es.addEventListener("snapshot", ev => {
      if (liveES !== es) return;
      try {
        const next = JSON.parse(ev.data);
        // runs 页：仅 run 摘要签名变化才整页重绘；否则只更新时间/信号，避免 2 秒级重绘打断阅读。
        if (state.view === "runs" && runListSignature(next.runs || []) === state.runsRenderedSig) {
          state.snap = next;
          renderSignals();
          return;
        }
        state.snap = next;
        if (!(state.view === "hooks" && state.hookDirty) && !autoRenderBlocked()) render();
      } catch {}
    });
    es.onerror = () => { if (liveES === es) { es.close(); liveES = null; liveReady = false; } };
  }
  async function refresh(force) {
    if (state.view === "hooks" && state.hookDirty && force !== true) { toast("bad", L("hookUnsaved")); return; }
    try { await loadSnap(); render(); }
    catch(e) {
      if (e && e.status === 401) {
        if (await recoverSessionAfter401()) {
          try { await loadSnap(); render(); return; }
          catch(e2) {
            if (e2 && e2.status === 401) { sessionExpired(); return; }
            $("#content").innerHTML = `<div class="notice">${esc(L("loadSnapshotFail",{message:(e2 && e2.message) || String(e2)}))}</div>`;
            return;
          }
        }
        sessionExpired();
        return;
      }
      $("#content").innerHTML = `<div class="notice">${esc(L("loadSnapshotFail",{message:e.message}))}</div>`;
    }
  }
  function setView(v) {
    if (state.view === "hooks" && v !== "hooks") {
      if (state.hookDirty && !confirm(L("hookDiscardConfirm"))) return;
      state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = "";
    }
    if (v !== "runs") { state.openRun = ""; state.runOpenIds = {}; }
    state.view = v;
    if (v === "hooks") ensureHooks();
    render();
  }
  function ensureHooks(force = false) {
    const projects = (state.snap || {}).projects || [];
    let pid = state.hookProjectId || "";
    if (pid && !projects.some(p => p.id === pid)) { pid = ""; state.hookProjectId = ""; state.hookLoadedKey = ""; state.hookData = null; state.hookDraft = null; state.hookDirty = false; }
    if (!pid && projects.length && !state.hookLoadedKey) { pid = projects[0].id; state.hookProjectId = pid; }
    if (!pid) state.hookScope = "global";
    const key = pid || "__global__";
    if (!force && state.hookLoadedKey === key && state.hookData) return;
    state.hookLoading = key; state.hookError = "";
    api("/v1/workbench/hooks?project=" + encodeURIComponent(pid)).then(d => {
      if ((state.hookProjectId || "") !== pid) return;
      state.hookData = d.hooks || d; state.hookLoadedKey = key; state.hookLoading = ""; state.hookDirty = false; state.hookDraft = null; render();
    }).catch(e => {
      if ((state.hookProjectId || "") !== pid) return;
      state.hookLoading = ""; state.hookError = (e && e.message) || String(e); render();
      if (needsAuthRecovery(e)) actionFailure(e);
    });
  }
  function hookProjectLabel(scope) { return scope === "project" ? L("hookScopeProject") : L("hookScopeGlobal"); }
  function hookMutationURL(scope, pid) {
    // The response is a full workbench hooks view. Global writes must still
    // carry the selected project so the returned project layer isn't empty
    // and can't poison the cached view when switching back to Project scope.
    const path = scope === "project" ? "/v1/workbench/hooks/project" : "/v1/workbench/hooks/global";
    return path + (pid ? "?project=" + encodeURIComponent(pid) : "");
  }
  async function saveHooks() {
    const h = state.hookData, scope = state.hookScope === "project" && state.hookProjectId ? "project" : "global", pid = state.hookProjectId || "";
    if (!h) return;
    const prompts = {};
    $$("[data-hook-enabled]").forEach(cb => {
      if (!cb.checked) return;
      const key = cb.dataset.hookEnabled, ta = document.querySelector(`textarea[data-hook-key="${key}"]`);
      if (ta) prompts[key] = ta.value;
    });
    if (scope === "project" && !pid) { toast("bad", L("hookNoProjects")); return; }
    // CR-379：保存前确认影响范围（全局覆盖影响所有项目；项目覆盖写入随仓库提交的配置）。
    if (scope === "global") {
      if (!confirm(L("hookGlobalSaveConfirm", {path: h.globalPath || L("hookScopeGlobal")}))) return;
    } else if (!confirm(L("hookProjectSaveConfirm", {path: h.projectPath || ""}))) return;
    const url = hookMutationURL(scope, pid);
    try {
      const d = await api(url, {method:"PUT", body:JSON.stringify({prompts})});
      state.hookData = d.hooks || d; state.hookLoadedKey = pid || "__global__"; state.hookDraft = null; state.hookDirty = false; toast("ok", L("hookSaved")); render();
    } catch(e) { if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("hookLoadFail", {message:(e && e.message) || String(e)})); }
  }
  async function resetHooks() {
    const scope = state.hookScope === "project" && state.hookProjectId ? "project" : "global", pid = state.hookProjectId || "";
    if (!confirm(L("hookResetConfirm", {scope:hookProjectLabel(scope)}))) return;
    const url = hookMutationURL(scope, pid);
    try {
      const d = await api(url, {method:"DELETE"});
      state.hookData = d.hooks || d; state.hookLoadedKey = pid || "__global__"; state.hookDraft = null; state.hookDirty = false; toast("ok", L("hookResetDone")); render();
    } catch(e) { if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("hookLoadFail", {message:(e && e.message) || String(e)})); }
  }
  function insertHookParam(param) {
    const key = state.hookActiveKey;
    if (!key) { toast("bad", L("hookParamHint")); return; }
    const ta = document.querySelector(`textarea[data-hook-key="${key}"]`);
    if (!ta || ta.disabled) { toast("bad", L("hookParamHint")); return; }
    const token = "{{" + param + "}}", start = ta.selectionStart ?? ta.value.length, end = ta.selectionEnd ?? start;
    ta.value = ta.value.slice(0, start) + token + ta.value.slice(end);
    ta.focus(); ta.selectionStart = ta.selectionEnd = start + token.length;
    ta.dispatchEvent(new Event("input", {bubbles:true}));
  }
  let pollBusy = false;
  async function pollRefresh() {
    if (document.hidden || !state.autoRefresh || !state.me || !state.snap || pollBusy || liveReady) return;
    if (state.view === "hooks" && state.hookDirty) return;
    pollBusy = true;
    try {
      await loadSnap();
      // runs 页：摘要签名未变化时跳过整页 render，只更新顶栏信号；签名变化（或上次被交互暂缓）才重绘。
      if (state.view === "runs" && runListSignature((state.snap && state.snap.runs) || []) === state.runsRenderedSig) {
        renderSignals();
        return;
      }
      if (!autoRenderBlocked()) render();
    } catch(e) {
      if (e && e.status === 401) {
        if (await recoverSessionAfter401()) {
          try { await loadSnap(); if (!autoRenderBlocked()) render(); }
          catch(e2) { if (e2 && e2.status === 401) sessionExpired(); }
        } else sessionExpired();
      }
    }
    finally { pollBusy = false; }
  }
  async function cancelRun(el) {
    const id = el.dataset.run || "";
    if (!id || !confirm(L("cancelRunConfirm", {id}))) return;
    const old = el.textContent; el.disabled = true; el.textContent = L("actionWorking");
    try {
      await api(`/v1/runs/${encodeURIComponent(id)}/cancel`, {method:"POST", body:"{}"});
      toast("ok", L("runCancelRequested", {id}));
      await refresh();
    } catch(e) {
      el.disabled = false; el.textContent = old;
      if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("runCancelFail", {message:(e && e.message) || String(e)}));
    }
  }
  async function decideApproval(el) {
    const {id, root, decision, scope} = el.dataset;
    if (!id || !root) { toast("bad", L("approvalNoProject")); return; }
    if (decision === "deny" && !confirm(L("confirmDenyApproval", {id}))) return;
    el.disabled = true;
    try {
      await api(`/v1/approvals/${encodeURIComponent(id)}/decision`, {method:"POST", headers:{"X-Truss-Project":root}, body:JSON.stringify({decision, scope: decision === "deny" ? "" : scope})});
      toast("ok", decision === "deny" ? L("approvalDenied") : L("approvalApproved"));
      await refresh();
    } catch(e) {
      el.disabled = false;
      if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("approvalDecisionFail", {message:(e && e.message) || String(e)}));
    }
  }
  async function loadRoundJournal(el) {
    const {project, round, root} = el.dataset;
    if (!round || !root) { toast("bad", L("roundActionFail", {message:L("approvalNoProject")})); return; }
    el.disabled = true;
    try {
      const d = await api("/v1/project/round/journal", {method:"POST", headers:{"X-Truss-Project":root}, body:JSON.stringify({dir:root, round})});
      state.journals[journalKey(project, round)] = d.result || d;
      render();
    } catch(e) {
      el.disabled = false;
      if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("journalLoadFail", {message:(e && e.message) || String(e)}));
    }
  }
  async function roundAction(el, kind) {
    const {round, fencing, root} = el.dataset;
    if (!round || !root) { toast("bad", L("roundActionFail", {message:L("approvalNoProject")})); return; }
    const summary = prompt(L(kind === "finish" ? "roundFinishPrompt" : "roundAbortPrompt", {id:round}), L(kind === "finish" ? "roundFinishDefault" : "roundAbortDefault"));
    if (summary === null) return;
    if (!summary.trim()) { toast("bad", L("roundActionFail", {message:"summary required"})); return; }
    if (!confirm(L(kind === "finish" ? "confirmRoundFinish" : "confirmRoundAbort", {id:round}))) return;
    el.disabled = true;
    try {
      await api("/v1/project/round/finish", {method:"POST", headers:{"X-Truss-Project":root}, body:JSON.stringify({dir:root, round, fencing:Number(fencing), outcome:kind === "finish" ? "ok" : "failed", summary, actor:"human"})});
      toast("ok", L(kind === "finish" ? "roundFinishSuccess" : "roundAbortSuccess", {id:round}));
      await refresh();
    } catch(e) {
      el.disabled = false;
      if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("roundActionFail", {message:(e && e.message) || String(e)}));
    }
  }
  function copyRoundCLI(el) {
    const {round, fencing, root} = el.dataset;
    const command = `truss twc round finish -round ${round} -fencing ${fencing} -outcome ok -summary "Completed" -dir "${root || "."}"`;
    const fallback = () => { toast("ok", L("copyCliPrompt", {command})); };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(command).then(() => toast("ok", L("copyCliSuccess"))).catch(fallback);
    } else fallback();
  }
  function pluginActionFailure(e) {
    if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("pluginActionFailed", {message:(e && e.message) || String(e)}));
  }
  function pluginInstalledToast(d) {
    toast("ok", L("pluginInstalled"));
    if (d && d.activated === false) toast("bad", L("pluginActivationFailed", {message:d.activationError || ""}));
  }
  async function installPluginZip() {
    const input = $("#plugin-file"), btn = $("#plugin-upload");
    const file = input && input.files && input.files[0];
    if (!file) { toast("bad", L("chooseZip")); return; }
    if (btn) btn.disabled = true;
    try {
      const d = await api("/v1/plugins/install", {method:"POST", headers:{"Content-Type":"application/zip"}, body:await file.arrayBuffer()});
      input.value = "";
      pluginInstalledToast(d);
      await refresh();
    } catch(e) { pluginActionFailure(e); }
    finally { if (btn) btn.disabled = false; }
  }
  async function installBuiltinPlugin(el) {
    const id = el.dataset.id || "";
    if (!id) return;
    el.disabled = true; el.textContent = L("actionWorking");
    try {
      const d = await api("/v1/workbench/plugins/install-builtin", {method:"POST", body:JSON.stringify({id})});
      pluginInstalledToast(d);
      await refresh();
    } catch(e) { el.disabled = false; pluginActionFailure(e); }
  }
  async function uninstallPlugin(el) {
    const id = el.dataset.id || "", name = el.dataset.name || id;
    if (!id || !confirm(L("confirmUninstall", {name}))) return;
    el.disabled = true;
    try {
      await api(`/v1/plugins/${encodeURIComponent(id)}`, {method:"DELETE"});
      toast("ok", L("pluginUninstalled", {name}));
      await refresh();
    } catch(e) { el.disabled = false; pluginActionFailure(e); }
  }
  async function pluginLifecycle(el, action) {
    const id = el.dataset.id || "";
    if (!id) return;
    el.disabled = true; el.textContent = L("actionWorking");
    try {
      await api(`/v1/plugins/${encodeURIComponent(id)}/${action}`, {method:"POST", body:"{}"});
      await refresh();
    } catch(e) { el.disabled = false; pluginActionFailure(e); }
  }
  async function startGoal() {
    const btn = $("#goal-start"), text = ($("#goal-text") && $("#goal-text").value || "").trim(), projectId = $("#goal-project") && $("#goal-project").value || "";
    const project = (state.snap && state.snap.projects || []).find(p => p.id === projectId);
    if (!text || !project || !project.root) { toast("bad", L("goalActionFail", {message:"goal text and project are required"})); return; }
    const payload = {goal:text, template:$("#goal-template") && $("#goal-template").value || "dev", workflow:($("#goal-workflow") && $("#goal-workflow").value || "").trim(), budget:{maxRounds:Number($("#goal-max") && $("#goal-max").value) || 15}};
    const sid = ($("#goal-session") && $("#goal-session").value || "").trim(); if (sid) payload.sessionId = sid;
    if (btn) { btn.disabled = true; btn.textContent = L("actionWorking"); }
    try {
      await api("/v1/project/goal/start", {method:"POST", headers:{"X-Truss-Project":project.root}, body:JSON.stringify(payload)});
      toast("ok", L("goalStarted")); await refresh();
    } catch(e) {
      if (btn) { btn.disabled = false; btn.textContent = L("goalStartBtn"); }
      if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("goalActionFail", {message:(e && e.message) || String(e)}));
    }
  }
  async function goalAction(el, action) {
    const root = el.dataset.root || "";
    if (!root) { toast("bad", L("goalActionFail", {message:"missing project root"})); return; }
    const payload = {dir:root};
    if (action === "finish" || action === "abort") {
      const finish = action === "finish";
      const reason = prompt(L(finish ? "goalFinishPrompt" : "goalAbortPrompt"), L(finish ? "goalFinishDefault" : "goalAbortDefault"));
      if (reason === null) return;
      if (!confirm(L(finish ? "goalConfirmFinish" : "goalConfirmAbort"))) return;
      payload.reason = reason; if (finish) payload.outcome = "done";
    }
    const old = el.textContent; el.disabled = true; el.textContent = L("actionWorking");
    try {
      await api(`/v1/project/goal/${action}`, {method:"POST", headers:{"X-Truss-Project":root}, body:JSON.stringify(payload)});
      toast("ok", action === "finish" ? L("goalDoneToast") : action === "abort" ? L("goalAbortedToast") : L("goalCheckRequested"));
      await refresh();
    } catch(e) {
      el.disabled = false; el.textContent = old;
      if (needsAuthRecovery(e)) actionFailure(e); else toast("bad", L("goalActionFail", {message:(e && e.message) || String(e)}));
    }
  }
  async function openPluginUI(plugin) {
    try { const d = await api(`/v1/plugins/${encodeURIComponent(plugin)}/ui-ticket`, {method:"POST", body:"{}"}); window.open(d.url, "_blank", "noopener"); }
    catch(e) { if (needsAuthRecovery(e)) { actionFailure(e); return; } alert(L("openUiFail", {message:e.message})); }
  }
  $("#token-form").onsubmit = async (e) => {
    e.preventDefault();
    const input = $("#token-input"), token = input.value.trim(); input.value = "";
    $("#signin-error").textContent = "";
    try { const d = await api("/v1/workbench/session/token", {method:"POST", body:JSON.stringify({token})}); state.me = d; await loadSnap(); showApp(); render(); }
    catch(err) { $("#signin-error").textContent = err.message; }
  };
  $("#logout").onclick = async () => {
    // 本机免登录下登出后下一次 /me 又会自动补发会话，按钮已隐藏；这里再兜底避免误导。
    if (localNoAuth()) return;
    try { await api("/v1/workbench/logout", {method:"POST"}); } catch {}
    state.me = null; state.snap = null; showSignIn("signinLoggedOut", false);
  };
  $("#refresh").onclick = refresh;
  $("#auto-toggle").onclick = () => { state.autoRefresh = !state.autoRefresh; updateAutoToggle(); if (state.autoRefresh) { startLive(); pollRefresh(); } else stopLive(); };
  document.addEventListener("visibilitychange", () => { if (!document.hidden) { startLive(); pollRefresh(); } else stopLive(); });
  window.addEventListener("beforeunload", (e) => { if (state.view === "hooks" && state.hookDirty) { e.preventDefault(); e.returnValue = ""; return ""; } });
  document.addEventListener("keydown", (e) => {
    const tag = String((e.target && e.target.tagName) || "").toUpperCase();
    if (["INPUT", "TEXTAREA", "SELECT"].includes(tag) || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "r") { e.preventDefault(); refresh(); }
    else if (e.key === "p") { e.preventDefault(); $("#auto-toggle").click(); }
    else if (e.key === "/" && state.view === "logs") { const el = $("#log-search"); if (el) { e.preventDefault(); el.focus(); } }
    else if (e.key === "?") { toast("ok", L("shortcutsHint")); }
  });
  setInterval(pollRefresh, 2000);
  $$(".nav button").forEach(b => b.onclick = () => setView(b.dataset.view));

  applyLanguage();
  (async () => {
    const hash = new URLSearchParams(location.hash.slice(1));
    let ticketFailed = false;
    if (hash.has("ticket")) {
      try { const d = await api("/v1/workbench/session", {method:"POST", body:JSON.stringify({ticket:hash.get("ticket")})}); history.replaceState(null, "", location.pathname); state.me = d; }
      catch(e) { ticketFailed = true; history.replaceState(null, "", location.pathname); }
    }
    try {
      if (!state.me) state.me = await api("/v1/workbench/me");
      await loadSnap(); showApp(); render();
    } catch(e) {
      // 本机免登录下失效 ticket 不应把用户留在错误页：/me 成功时直接进入；严格模式保留 ticket 错误文案。
      if (e.status === 401) showSignIn(ticketFailed ? "signinTicketError" : "signinDefault", ticketFailed);
      else showSignIn("signinRefreshErr", true);
    }
  })();
})();

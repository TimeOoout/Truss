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
  const state = { view: "overview", me: null, snap: null, logQuery: "", lang: "en", autoRefresh: true, signin: {key:"signinDefault", vars:{}, error:false} };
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
      installedPlugins:"Installed plugins", installedCount:"{n} installed", publisher:"Publisher", installed:"Installed", ui:"UI", hash:"Hash", openUI:"Open UI ↗", noPlugins:"No plugins installed.", pluginNotice:"Direct plugin calls are stored under runs/plugins; this read-only workbench slice shows the installed inventory and opens UI via a fresh ticket.",
      noGoalFiles:"No goal files under dataDir/projects/<id>/goals.", goal:"Goal", stages:"Stages", roundsColumn:"Rounds", noPending:"No pending approvals in loaded project runtimes.", approvalId:"ID", plugin:"Plugin", capability:"Capability", run:"Run", reason:"Reason", approvalHistory:"Approval history", requested:"Requested", noApprovalRecords:"No approval records in memory.",
      filterPlaceholder:"Filter events…", eventsCount:"{n} / {total} events", time:"Time", level:"Level", event:"Event", fields:"Fields", fieldsTitle:"fields", noLogs:"No recent events.",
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
      installedPlugins:"已安装插件", installedCount:"已安装 {n} 个", publisher:"发布者", installed:"安装时间", ui:"UI", hash:"哈希", openUI:"打开 UI ↗", noPlugins:"还没有安装插件。", pluginNotice:"直接插件调用记录存放在 runs/plugins；本版只读工作台显示已安装清单，并可用新 ticket 打开插件 UI。",
      noGoalFiles:"dataDir/projects/<id>/goals 下没有目标文件。", goal:"目标", stages:"阶段", roundsColumn:"Round 数", noPending:"已加载的项目 runtime 中没有待审批项。", approvalId:"ID", plugin:"插件", capability:"能力", run:"Run", reason:"原因", approvalHistory:"审批历史", requested:"申请时间", noApprovalRecords:"内存中没有审批记录。",
      filterPlaceholder:"过滤事件…", eventsCount:"{n} / {total} 条事件", time:"时间", level:"级别", event:"事件", fields:"字段", fieldsTitle:"字段", noLogs:"没有最近事件。",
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
  const views = ["overview","logs","projects","choreographer","runs","rounds","plugins","build","goals"];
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
  function actionFailure(e) {
    if (e && e.status === 401) { state.me = null; state.snap = null; showSignIn("signinExpired", true); return; }
    toast("bad", L("actionFailed", {message:(e && e.message) || String(e)}));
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
  function showSignIn(key = "signinDefault", error = false) {
    state.signin = {key, vars:{}, error};
    applySigninText();
    $("#app").hidden = true; $("#signin").hidden = false;
  }
  function showApp() { $("#signin").hidden = true; $("#app").hidden = false; }

  function renderSignals() {
    const s = state.snap || {};
    const runs = Array.isArray(s.runs) ? s.runs : [];
    const active = runs.filter(r => r.status === "running" || r.status === "waiting" || r.status === "starting").length;
    $("#host-badge").textContent = active ? L("activeBadge", {n:active}) : L("connected");
    $("#host-badge").className = "badge " + (active ? "warn" : "ok");
    $("#version").textContent = "Truss " + (s.version || "");
    $("#stamp").textContent = L("snapshotStamp", {time:new Date().toLocaleTimeString()});
  }
  function runItem(r) {
    return `<div class="item"><div class="item-head"><span class="item-title mono">${esc(r.runId)}</span><span class="badge">${esc(r.status)}</span></div>
      <div class="muted small">${esc(r.projectRoot || pick("standalone", "standalone"))} · ${esc(r.startedAt || "")}${r.error ? " · " + esc(r.error) : ""}</div></div>`;
  }
  function renderOverview(s) {
    const runs = s.runs || [], projects = s.projects || [], plugins = s.plugins || [], rounds = s.rounds || [];
    const active = runs.filter(r => r.status === "running" || r.status === "waiting" || r.status === "starting");
    const latestRounds = rounds.flatMap(r => [r.state?.round, r.state?.last].filter(Boolean)).slice(0, 8);
    return `<div class="cards">
      <div class="card"><div class="label">${esc(L("projects"))}</div><div class="value">${projects.length}</div><div class="hint">${esc(L("registeredHint"))}</div></div>
      <div class="card"><div class="label">${esc(L("plugins"))}</div><div class="value">${plugins.length}</div><div class="hint">${esc(L("installedHint"))}</div></div>
      <div class="card"><div class="label">${esc(L("workflowRuns"))}</div><div class="value">${runs.length}</div><div class="hint">${esc(L("active",{n:active.length}))}</div></div>
      <div class="card"><div class="label">${esc(L("rounds"))}</div><div class="value">${rounds.length}</div><div class="hint">${esc(L("roundsHint"))}</div></div>
    </div>
    <section class="panel"><div class="panel-head"><h2>${esc(L("activeRecentRuns"))}</h2><button class="ghost" data-action="go" data-view="runs">${esc(L("viewAll"))}</button></div>
      ${active.length ? `<div class="list panel-body">${active.map(runItem).join("")}</div>` : `<div class="empty">${esc(L("noActiveRun"))} <a href="#" data-action="go" data-view="runs">${esc(L("inspectRunHistory"))}</a></div>`}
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
  function renderRuns(s) {
    const runs = s.runs || [];
    return `<div class="notice">${esc(L("runNotice"))}</div>
      <section class="panel"><div class="panel-head"><h2>${esc(L("runHistory"))}</h2><span class="muted small">${esc(L("runCount",{n:runs.length}))}</span></div>
      ${runs.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("runId"))}</th><th>${esc(L("status"))}</th><th>${esc(L("projectColumn"))}</th><th>${esc(L("started"))}</th><th>${esc(L("finished"))}</th><th>${esc(L("actions"))}</th><th>${esc(L("detail"))}</th></tr></thead><tbody>
      ${runs.map(r => { const active = ["starting","running","waiting"].includes(r.status); return `<tr><td class="mono">${esc(r.runId)}</td><td><span class="badge ${["failed","error"].includes(r.status) ? "bad" : "ok"}">${esc(r.status)}</span></td><td class="mono">${esc(r.projectRoot || L("noData"))}</td><td>${esc(r.startedAt || "")}</td><td>${esc(r.finishedAt || L("noData"))}</td><td><div class="row-actions">${active ? `<button class="ghost danger" data-action="cancel-run" data-run="${esc(r.runId)}">${esc(L("stopRun"))}</button>` : L("noData")}</div></td><td><details><summary>${esc(L("json"))}</summary><pre class="pre">${esc(JSON.stringify(r, null, 2))}</pre></details></td></tr>`; }).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noRuns"))}</div>`}</section>`;
  }
  function renderRounds(s) {
    const rs = s.rounds || [];
    if (!rs.length) return `<section class="panel"><div class="empty">${esc(L("noRounds"))}</div></section>`;
    return `<div class="notice">${esc(L("roundNotice"))}</div>` + rs.map(rp => {
        const a = rp.state?.round, last = rp.state?.last;
        return `<section class="panel"><div class="panel-head"><h2>${esc(rp.projectId)}</h2><span class="muted small">stateVersion ${esc(rp.state?.stateVersion ?? L("noData"))}</span></div><div class="panel-body">
          <h3>${esc(L("activeCurrent"))}</h3>${a ? `<dl class="kv"><dt>${esc(L("round"))}</dt><dd class="mono">${esc(a.id)}</dd><dt>${esc(L("status"))}</dt><dd>${esc(a.status)} ${esc(a.outcome||"")}</dd><dt>${esc(L("workflowNode"))}</dt><dd>${esc(a.workflow||"default")} / ${esc(a.node||"")}</dd><dt>${esc(L("ownerSession"))}</dt><dd class="mono">${esc(a.ownerSessionId||L("noData"))}</dd><dt>${esc(L("fencing"))}</dt><dd>${esc(a.fencingToken)}</dd><dt>${esc(L("leaseExpires"))}</dt><dd>${esc(a.leaseExpiresAt||"")}</dd></dl>` : `<p class="muted">${esc(L("noRoundObject"))}</p>`}
          <h3>${esc(L("lastFinished"))}</h3>${last ? `<dl class="kv"><dt>${esc(L("round"))}</dt><dd class="mono">${esc(last.id)}</dd><dt>${esc(L("outcome"))}</dt><dd>${esc(last.outcome||"")}</dd><dt>${esc(L("finished"))}</dt><dd>${esc(last.finishedAt||"")}</dd><dt>${esc(L("journal"))}</dt><dd class="mono">${esc(last.journalPath||"")}</dd></dl>` : `<p class="muted">${esc(L("noLastRound"))}</p>`}
          <details><summary>${esc(L("rawRounds"))}</summary><pre class="pre">${esc(JSON.stringify(rp.state, null, 2))}</pre></details>
        </div></section>`;
      }).join("");
  }
  function renderPlugins(s) {
    const ps = s.plugins || [];
    return `<section class="panel"><div class="panel-head"><h2>${esc(L("installedPlugins"))}</h2><span class="muted small">${esc(L("installedCount",{n:ps.length}))}</span></div>
      ${ps.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("plugin"))}</th><th>${esc(L("version"))}</th><th>${esc(L("publisher"))}</th><th>${esc(L("installed"))}</th><th>${esc(L("ui"))}</th><th>${esc(L("hash"))}</th></tr></thead><tbody>
      ${ps.map(p => `<tr><td><strong>${esc(p.name)}</strong><div class="muted small mono">${esc(p.id)}</div></td><td>${esc(p.version)}</td><td>${esc(p.publisher || L("noData"))}</td><td>${esc(p.installedAt || "")}</td><td>${p.hasUi ? `<button class="ghost" data-action="open-ui" data-plugin="${esc(p.name)}">${esc(L("openUI"))}</button>` : L("noData")}</td><td class="mono">${esc((p.hash||"").slice(0,12))}…</td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noPlugins"))}</div>`}</section>
      <div class="notice">${esc(L("pluginNotice"))}</div>`;
  }
  function renderGoals(s) {
    const goals = s.goals || [], approvals = s.approvals || [];
    const pending = approvals.filter(a => a.status === "pending");
    return `<div class="cards"><div class="card"><div class="label">${esc(L("goals"))}</div><div class="value">${goals.length}</div></div><div class="card"><div class="label">${esc(L("pendingApprovals"))}</div><div class="value">${pending.length}</div></div><div class="card"><div class="label">${esc(L("approvalHistory"))}</div><div class="value">${approvals.length}</div></div></div>
      <section class="panel"><div class="panel-head"><h2>${esc(L("goals"))}</h2></div>${goals.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("goal"))}</th><th>${esc(L("project"))}</th><th>${esc(L("status"))}</th><th>${esc(L("stages"))}</th><th>${esc(L("roundsColumn"))}</th><th>${esc(L("detail"))}</th></tr></thead><tbody>
      ${goals.map(g => { const x=g.goal||{}; return `<tr><td><strong>${esc(x.goal || x.id)}</strong></td><td class="mono">${esc(g.projectId)}</td><td><span class="badge">${esc(x.status || "")}</span></td><td>${esc(x.currentStage ?? 0)} / ${(x.stages||[]).length}</td><td>${esc(x.totalRounds ?? 0)}</td><td><details><summary>${esc(L("json"))}</summary><pre class="pre">${esc(JSON.stringify(x,null,2))}</pre></details></td></tr>`; }).join("")}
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
      ${ws.length ? ws.map(w => { const x=w.workflow||{}; const nodes=x.nodes||x.steps||[]; return `<section class="panel"><div class="panel-head"><h2>${esc(w.id)} <span class="muted small">· ${esc(w.project)}</span></h2><span class="badge">${esc(L("nodes",{n:nodes.length}))}</span></div><div class="panel-body"><div class="muted small mono">${esc(w.projectId)}</div><ol>${nodes.map(n => `<li><strong>${esc(n.id || L("node"))}</strong> <span class="muted">${esc(n.builtin || (n.plugin ? n.plugin + " · " + (n.tool||"") : ""))}</span></li>`).join("")}</ol><details><summary>${esc(L("workflowJson"))}</summary><pre class="pre">${esc(JSON.stringify(x,null,2))}</pre></details></div></section>`; }).join("") : `<section class="panel"><div class="empty">${esc(L("noWorkflows"))}</div></section>`}`;
  }
  function renderLogs(s) {
    const logs = s.logs || [];
    const q = state.logQuery.toLowerCase();
    const list = logs.map((l,i)=>({l,i})).filter(({l}) => !q || JSON.stringify(l).toLowerCase().includes(q));
    return `<div class="filters"><input id="log-search" placeholder="${esc(L("filterPlaceholder"))}" value="${esc(state.logQuery)}"><span class="muted small">${esc(L("eventsCount",{n:list.length,total:logs.length}))}</span></div>
      <section class="panel"><div class="panel-head"><h2>${esc(L("title_logs"))}</h2></div>${list.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("time"))}</th><th>${esc(L("level"))}</th><th>${esc(L("event"))}</th><th>${esc(L("fields"))}</th></tr></thead><tbody>
      ${list.map(({l})=>`<tr><td>${esc(l.TS || l.ts || "")}</td><td>${esc(l.Level || l.level || "")}</td><td><strong>${esc(l.Name || l.name || "")}</strong></td><td><details><summary>${esc(L("fieldsTitle"))}</summary><pre class="pre">${esc(JSON.stringify(l.Fields || l.fields || {}, null, 2))}</pre></details></td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">${esc(L("noLogs"))}</div>`}</section>`;
  }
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
      <section class="panel"><div class="panel-head"><h2>${esc(L("buildHistory"))}</h2><span class="muted small">${esc(L("eventsCount",{n:logs.length,total:logs.length}))}</span></div>${logs.length ? `<div class="table-wrap"><table><thead><tr><th>${esc(L("time"))}</th><th>${esc(L("event"))}</th><th>${esc(L("fields"))}</th></tr></thead><tbody>${logs.map(l=>`<tr><td>${esc(l.TS||l.ts||"")}</td><td>${esc(l.Name||l.name||"")}</td><td><details><summary>${esc(L("fieldsTitle"))}</summary><pre class="pre">${esc(JSON.stringify(l.Fields||l.fields||{},null,2))}</pre></details></td></tr>`).join("")}</tbody></table></div>` : `<div class="empty">${esc(L("noBuildEvents"))}</div>`}</section>`;
  }
  function render() {
    const s = state.snap || {};
    const v = state.view;
    document.title = "Truss Workbench — " + pageTitle(v);
    $("#page-title").textContent = pageTitle(v);
    $$(".nav button").forEach(b => b.classList.toggle("active", b.dataset.view === v));
    if (v === "overview") $("#content").innerHTML = renderOverview(s);
    else if (v === "projects") $("#content").innerHTML = renderProjects(s);
    else if (v === "runs") $("#content").innerHTML = renderRuns(s);
    else if (v === "rounds") $("#content").innerHTML = renderRounds(s);
    else if (v === "plugins") $("#content").innerHTML = renderPlugins(s);
    else if (v === "goals") $("#content").innerHTML = renderGoals(s);
    else if (v === "logs") $("#content").innerHTML = renderLogs(s);
    else if (v === "choreographer") $("#content").innerHTML = renderChoreographer(s);
    else if (v === "build") $("#content").innerHTML = renderBuild(s);
    else $("#content").textContent = L("unknownView");
    $$("[data-action=go]").forEach(el => el.onclick = (e) => { e.preventDefault(); state.view = el.dataset.view; render(); });
    $$("[data-action=open-ui]").forEach(el => el.onclick = () => openPluginUI(el.dataset.plugin));
    $$("[data-action=cancel-run]").forEach(el => el.onclick = () => cancelRun(el));
    $$("[data-action=approval]").forEach(el => el.onclick = () => decideApproval(el));
    const search = $("#log-search"); if (search) search.oninput = () => { state.logQuery = search.value; render(); const n = $("#log-search"); if(n){ n.focus(); n.setSelectionRange(n.value.length,n.value.length); } };
    renderSignals();
  }
  async function loadSnap() { state.snap = await api("/v1/workbench/snapshot"); }
  async function refresh() { try { await loadSnap(); render(); } catch(e) { if(e.status === 401) { state.me = null; state.snap = null; showSignIn("signinExpired", true); } else $("#content").innerHTML = `<div class="notice">${esc(L("loadSnapshotFail",{message:e.message}))}</div>`; } }
  let pollBusy = false;
  async function pollRefresh() {
    if (document.hidden || !state.autoRefresh || !state.me || !state.snap || pollBusy) return;
    pollBusy = true;
    try { await loadSnap(); render(); }
    catch(e) { if (e && e.status === 401) { state.me = null; state.snap = null; showSignIn("signinExpired", true); } }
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
      if (e && e.status === 401) actionFailure(e); else toast("bad", L("runCancelFail", {message:(e && e.message) || String(e)}));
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
      if (e && e.status === 401) actionFailure(e); else toast("bad", L("approvalDecisionFail", {message:(e && e.message) || String(e)}));
    }
  }
  async function openPluginUI(plugin) {
    try { const d = await api(`/v1/plugins/${encodeURIComponent(plugin)}/ui-ticket`, {method:"POST", body:"{}"}); window.open(d.url, "_blank", "noopener"); }
    catch(e) { alert(L("openUiFail", {message:e.message})); }
  }
  $("#token-form").onsubmit = async (e) => {
    e.preventDefault();
    const input = $("#token-input"), token = input.value.trim(); input.value = "";
    $("#signin-error").textContent = "";
    try { const d = await api("/v1/workbench/session/token", {method:"POST", body:JSON.stringify({token})}); state.me = d; await loadSnap(); showApp(); render(); }
    catch(err) { $("#signin-error").textContent = err.message; }
  };
  $("#logout").onclick = async () => {
    try { await api("/v1/workbench/logout", {method:"POST"}); } catch {}
    state.me = null; state.snap = null; showSignIn("signinLoggedOut", false);
  };
  $("#refresh").onclick = refresh;
  $("#auto-toggle").onclick = () => { state.autoRefresh = !state.autoRefresh; updateAutoToggle(); if (state.autoRefresh) pollRefresh(); };
  document.addEventListener("visibilitychange", () => { if (!document.hidden) pollRefresh(); });
  setInterval(pollRefresh, 2000);
  $$(".nav button").forEach(b => b.onclick = () => { state.view = b.dataset.view; render(); });

  applyLanguage();
  (async () => {
    const hash = new URLSearchParams(location.hash.slice(1));
    if (hash.has("ticket")) {
      try { const d = await api("/v1/workbench/session", {method:"POST", body:JSON.stringify({ticket:hash.get("ticket")})}); history.replaceState(null, "", location.pathname); state.me = d; }
      catch(e) { showSignIn("signinTicketError", true); history.replaceState(null, "", location.pathname); return; }
    }
    try {
      if (!state.me) state.me = await api("/v1/workbench/me");
      await loadSnap(); showApp(); render();
    } catch(e) { if (e.status === 401) showSignIn("signinDefault", false); else showSignIn("signinRefreshErr", true); }
  })();
})();

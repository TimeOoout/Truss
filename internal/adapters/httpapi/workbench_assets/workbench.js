(() => {
  "use strict";
  const $ = (s, root = document) => root.querySelector(s);
  const $$ = (s, root = document) => [...root.querySelectorAll(s)];
  const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
  const state = { view: "overview", me: null, snap: null, logQuery: "", selectedLog: -1 };
  const titles = {overview:"Overview", logs:"Log viewer", projects:"Projects", choreographer:"Workflow choreographer", runs:"Workflow runs", rounds:"Rounds & journal", plugins:"Plugin manager", build:"Build plugins", goals:"Goals & approvals"};

  const applyTheme = (theme) => {
    document.documentElement.dataset.theme = theme;
    try { localStorage.setItem("truss-workbench-theme", theme); } catch {}
  };
  try { applyTheme(localStorage.getItem("truss-workbench-theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light")); } catch { applyTheme("light"); }
  for (const b of $$("[data-theme-toggle]")) b.onclick = () => applyTheme(b.dataset.themeToggle);
  $("#theme-toggle").onclick = () => applyTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");

  async function api(path, options = {}) {
    const headers = Object.assign({}, options.headers || {});
    if (options.body && !headers["Content-Type"]) headers["Content-Type"] = "application/json";
    if (state.me && state.me.csrf && options.method && options.method !== "GET") headers["X-Truss-CSRF"] = state.me.csrf;
    const r = await fetch(path, Object.assign({}, options, {headers}));
    let data = {};
    try { data = await r.json(); } catch {}
    if (!r.ok) { const e = new Error(data.error || `HTTP ${r.status}`); e.status = r.status; throw e; }
    return data;
  }
  function showSignIn(msg, showError = false) {
    $("#app").hidden = true;
    $("#signin").hidden = false;
    if (msg) {
      if (showError) $("#signin-error").textContent = msg;
      else $("#signin-message").textContent = msg;
    }
  }
  function showApp() { $("#signin").hidden = true; $("#app").hidden = false; }

  function renderSignals() {
    const s = state.snap || {};
    const runs = Array.isArray(s.runs) ? s.runs : [];
    const active = runs.filter(r => r.status === "running" || r.status === "waiting" || r.status === "starting").length;
    $("#host-badge").textContent = active ? `${active} ACTIVE` : "CONNECTED";
    $("#host-badge").className = "badge " + (active ? "warn" : "ok");
    $("#version").textContent = "Truss " + (s.version || "");
    $("#stamp").textContent = "Snapshot " + new Date().toLocaleTimeString();
  }

  function renderOverview(s) {
    const runs = s.runs || [], projects = s.projects || [], plugins = s.plugins || [], rounds = s.rounds || [];
    const active = runs.filter(r => r.status === "running" || r.status === "waiting" || r.status === "starting");
    const latestRounds = rounds.flatMap(r => [r.state?.round, r.state?.last].filter(Boolean)).slice(0, 8);
    return `<div class="cards">
      <div class="card"><div class="label">Projects</div><div class="value">${projects.length}</div><div class="hint">registered / runtime contexts</div></div>
      <div class="card"><div class="label">Plugins</div><div class="value">${plugins.length}</div><div class="hint">installed</div></div>
      <div class="card"><div class="label">Workflow runs</div><div class="value">${runs.length}</div><div class="hint">${active.length} active</div></div>
      <div class="card"><div class="label">Rounds</div><div class="value">${rounds.length}</div><div class="hint">project states with rounds.json</div></div>
    </div>
    <section class="panel"><div class="panel-head"><h2>Active / recent runs</h2><button class="ghost" data-action="go" data-view="runs">View all →</button></div>
      ${active.length ? `<div class="list panel-body">${active.map(runItem).join("")}</div>` : `<div class="empty">No active run. <a href="#" data-action="go" data-view="runs">Inspect run history</a></div>`}
    </section>
    <section class="panel"><div class="panel-head"><h2>Recent rounds</h2><button class="ghost" data-action="go" data-view="rounds">View all →</button></div>
      ${latestRounds.length ? `<div class="list panel-body">${latestRounds.map(r => `<div class="item"><div class="item-head"><span class="item-title">${esc(r.id || "round")}</span><span class="badge">${esc(r.status || "unknown")}</span></div><div class="muted small">${esc(r.workflow || "default")} · ${esc(r.node || "")} · ${esc(r.startedAt || "")}</div></div>`).join("")}</div>` : `<div class="empty">No round state found under dataDir.</div>`}
    </section>
    <section class="panel"><div class="panel-head"><h2>Workspace</h2></div><div class="panel-body"><dl class="kv">
      <dt>Version</dt><dd>${esc(s.version)}</dd><dt>Data directory</dt><dd class="mono">${esc(s.dataDir)}</dd>
      <dt>Goals</dt><dd>${(s.goals || []).length}</dd><dt>Pending approvals</dt><dd>${(s.approvals || []).length}</dd>
    </dl></div></section>`;
  }
  function runItem(r) {
    return `<div class="item"><div class="item-head"><span class="item-title mono">${esc(r.runId)}</span><span class="badge">${esc(r.status)}</span></div>
      <div class="muted small">${esc(r.projectRoot || "standalone")} · ${esc(r.startedAt || "")}${r.error ? " · " + esc(r.error) : ""}</div></div>`;
  }
  function renderProjects(s) {
    const ps = s.projects || [];
    if (!ps.length) return `<div class="panel"><div class="empty">No projects registered in this dataDir. Run <code>truss run --project &lt;dir&gt;</code> once.</div></div>`;
    return `<div class="cards"><div class="card"><div class="label">Local projects</div><div class="value">${ps.length}</div></div></div>
      <section class="panel"><div class="panel-head"><h2>Project registry</h2></div><div class="table-wrap"><table><thead><tr><th>Project</th><th>ID</th><th>Root</th><th>Source</th></tr></thead><tbody>
      ${ps.map(p => `<tr><td><strong>${esc(p.name)}</strong></td><td class="mono">${esc(p.id)}</td><td class="mono">${esc(p.root)}</td><td>${esc(p.source)}</td></tr>`).join("")}
      </tbody></table></div></section>`;
  }
  function renderRuns(s) {
    const runs = s.runs || [];
    return `<div class="notice">Read-only run history from runstore. Result details may contain potentially sensitive output; review before sharing.</div>
      <section class="panel"><div class="panel-head"><h2>Run history</h2><span class="muted small">${runs.length} runs</span></div>
      ${runs.length ? `<div class="table-wrap"><table><thead><tr><th>Run ID</th><th>Status</th><th>Project</th><th>Started</th><th>Finished</th><th>Detail</th></tr></thead><tbody>
      ${runs.map((r,i) => `<tr><td class="mono">${esc(r.runId)}</td><td><span class="badge ${["failed","error"].includes(r.status) ? "bad" : "ok"}">${esc(r.status)}</span></td><td class="mono">${esc(r.projectRoot || "—")}</td><td>${esc(r.startedAt || "")}</td><td>${esc(r.finishedAt || "—")}</td><td><details><summary>JSON</summary><pre class="pre">${esc(JSON.stringify(r, null, 2))}</pre></details></td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">No workflow runs.</div>`}</section>`;
  }
  function renderRounds(s) {
    const rs = s.rounds || [];
    if (!rs.length) return `<section class="panel"><div class="empty">No rounds.json under dataDir/projects.</div></section>`;
    return `<div class="notice">Active write round is shown per project with its state version, fencing token, node and lease expiry. Journal actions and checks are read-only.</div>` +
      rs.map(rp => {
        const a = rp.state?.round, last = rp.state?.last;
        return `<section class="panel"><div class="panel-head"><h2>${esc(rp.projectId)}</h2><span class="muted small">stateVersion ${esc(rp.state?.stateVersion ?? "—")}</span></div><div class="panel-body">
          <h3>Active / current</h3>${a ? `<dl class="kv"><dt>Round</dt><dd class="mono">${esc(a.id)}</dd><dt>Status</dt><dd>${esc(a.status)} ${esc(a.outcome||"")}</dd><dt>Workflow / node</dt><dd>${esc(a.workflow||"default")} / ${esc(a.node||"")}</dd><dt>Owner session</dt><dd class="mono">${esc(a.ownerSessionId||"—")}</dd><dt>Fencing</dt><dd>${esc(a.fencingToken)}</dd><dt>Lease expires</dt><dd>${esc(a.leaseExpiresAt||"")}</dd></dl>` : `<p class="muted">No round object.</p>`}
          <h3>Last finished</h3>${last ? `<dl class="kv"><dt>Round</dt><dd class="mono">${esc(last.id)}</dd><dt>Outcome</dt><dd>${esc(last.outcome||"")}</dd><dt>Finished</dt><dd>${esc(last.finishedAt||"")}</dd><dt>Journal</dt><dd class="mono">${esc(last.journalPath||"")}</dd></dl>` : `<p class="muted">No last round.</p>`}
          <details><summary>Raw rounds state</summary><pre class="pre">${esc(JSON.stringify(rp.state, null, 2))}</pre></details>
        </div></section>`;
      }).join("");
  }
  function renderPlugins(s) {
    const ps = s.plugins || [];
    return `<section class="panel"><div class="panel-head"><h2>Installed plugins</h2><span class="muted small">${ps.length} installed</span></div>
      ${ps.length ? `<div class="table-wrap"><table><thead><tr><th>Plugin</th><th>Version</th><th>Publisher</th><th>Installed</th><th>UI</th><th>Hash</th></tr></thead><tbody>
      ${ps.map(p => `<tr><td><strong>${esc(p.name)}</strong><div class="muted small mono">${esc(p.id)}</div></td><td>${esc(p.version)}</td><td>${esc(p.publisher || "—")}</td><td>${esc(p.installedAt || "")}</td><td>${p.hasUi ? `<button class="ghost" data-action="open-ui" data-plugin="${esc(p.name)}">Open UI ↗</button>` : "—"}</td><td class="mono">${esc((p.hash||"").slice(0,12))}…</td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">No plugins installed.</div>`}</section>
      <div class="notice">Direct plugin calls are stored under runs/plugins; this read-only workbench first slice shows the installed inventory and opens UI via a fresh ticket.</div>`;
  }
  function renderGoals(s) {
    const goals = s.goals || [], approvals = s.approvals || [];
    const pending = approvals.filter(a => a.status === "pending");
    return `<div class="cards"><div class="card"><div class="label">Goals</div><div class="value">${goals.length}</div></div><div class="card"><div class="label">Pending approvals</div><div class="value">${pending.length}</div></div><div class="card"><div class="label">Approval history</div><div class="value">${approvals.length}</div></div></div>
      <section class="panel"><div class="panel-head"><h2>Goals</h2></div>${goals.length ? `<div class="table-wrap"><table><thead><tr><th>Goal</th><th>Project</th><th>Status</th><th>Stages</th><th>Rounds</th><th>Detail</th></tr></thead><tbody>
      ${goals.map(g => { const x=g.goal||{}; return `<tr><td><strong>${esc(x.goal || x.id)}</strong></td><td class="mono">${esc(g.projectId)}</td><td><span class="badge">${esc(x.status || "")}</span></td><td>${esc(x.currentStage ?? 0)} / ${(x.stages||[]).length}</td><td>${esc(x.totalRounds ?? 0)}</td><td><details><summary>JSON</summary><pre class="pre">${esc(JSON.stringify(x,null,2))}</pre></details></td></tr>`; }).join("")}
      </tbody></table></div>` : `<div class="empty">No goal files under dataDir/projects/&lt;id&gt;/goals.</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>Pending approvals</h2></div>${pending.length ? `<div class="table-wrap"><table><thead><tr><th>ID</th><th>Plugin</th><th>Capability</th><th>Run</th><th>Reason</th></tr></thead><tbody>
      ${pending.map(a => `<tr><td class="mono">${esc(a.id)}</td><td>${esc(a.plugin)}</td><td>${esc(a.capability)}</td><td class="mono">${esc(a.runId || "—")}</td><td>${esc(a.reason || "—")}</td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">No pending approvals in loaded project runtimes.</div>`}</section>
      <section class="panel"><div class="panel-head"><h2>Approval history</h2></div>${approvals.length ? `<div class="table-wrap"><table><thead><tr><th>ID</th><th>Status</th><th>Plugin</th><th>Capability</th><th>Requested</th></tr></thead><tbody>
      ${approvals.map(a => `<tr><td class="mono">${esc(a.id)}</td><td>${esc(a.status)}</td><td>${esc(a.plugin)}</td><td>${esc(a.capability)}</td><td>${esc(a.requestedAt || "")}</td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">No approval records in memory.</div>`}</section>`;
  }
  function renderChoreographer(s) {
    const ws = s.workflows || [];
    return `<div class="notice">Workflow definitions are read from each registered project's truss.project/workflows/ directory. Editing remains file/CLI based in this slice.</div>
      ${ws.length ? ws.map(w => { const x=w.workflow||{}; const nodes=x.nodes||x.steps||[]; return `<section class="panel"><div class="panel-head"><h2>${esc(w.id)} <span class="muted small">· ${esc(w.project)}</span></h2><span class="badge">${nodes.length} nodes</span></div><div class="panel-body"><div class="muted small mono">${esc(w.projectId)}</div><ol>${nodes.map(n => `<li><strong>${esc(n.id || "node")}</strong> <span class="muted">${esc(n.builtin || (n.plugin ? n.plugin + " · " + (n.tool||"") : ""))}</span></li>`).join("")}</ol><details><summary>Workflow JSON</summary><pre class="pre">${esc(JSON.stringify(x,null,2))}</pre></details></div></section>`; }).join("") : `<section class="panel"><div class="empty">No workflow definitions found for registered projects.</div></section>`}`;
  }
  function renderLogs(s) {
    const logs = s.logs || [];
    const q = state.logQuery.toLowerCase();
    const list = logs.map((l,i)=>({l,i})).filter(({l}) => !q || JSON.stringify(l).toLowerCase().includes(q));
    return `<div class="filters"><input id="log-search" placeholder="Filter events…" value="${esc(state.logQuery)}"><span class="muted small">${list.length} / ${logs.length} events</span></div>
      <section class="panel"><div class="panel-head"><h2>Log viewer</h2></div>${list.length ? `<div class="table-wrap"><table><thead><tr><th>Time</th><th>Level</th><th>Event</th><th>Fields</th></tr></thead><tbody>
      ${list.map(({l,i})=>`<tr><td>${esc(l.TS || l.ts || "")}</td><td>${esc(l.Level || l.level || "")}</td><td><strong>${esc(l.Name || l.name || "")}</strong></td><td><details><summary>fields</summary><pre class="pre">${esc(JSON.stringify(l.Fields || l.fields || {}, null, 2))}</pre></details></td></tr>`).join("")}
      </tbody></table></div>` : `<div class="empty">No recent events.</div>`}</section>`;
  }
  function renderPlaceholder(title, text) {
    return `<section class="panel"><div class="panel-head"><h2>${esc(title)}</h2><span class="badge">PROTOTYPE</span></div><div class="empty">${esc(text)}</div></section>`;
  }
  function render() {
    const s = state.snap || {};
    const v = state.view;
    $("#page-title").textContent = titles[v] || v;
    $$(".nav button").forEach(b => b.classList.toggle("active", b.dataset.view === v));
    if (v === "overview") $("#content").innerHTML = renderOverview(s);
    else if (v === "projects") $("#content").innerHTML = renderProjects(s);
    else if (v === "runs") $("#content").innerHTML = renderRuns(s);
    else if (v === "rounds") $("#content").innerHTML = renderRounds(s);
    else if (v === "plugins") $("#content").innerHTML = renderPlugins(s);
    else if (v === "goals") $("#content").innerHTML = renderGoals(s);
    else if (v === "logs") $("#content").innerHTML = renderLogs(s);
    else if (v === "choreographer") $("#content").innerHTML = renderChoreographer(s);
    else if (v === "build") $("#content").innerHTML = renderPlaceholder("Build plugins", "Plugin build remains available through truss build. The workbench build workflow UI is deferred to a later slice.");
    else $("#content").textContent = "Unknown view.";
    $$("[data-action=go]").forEach(el => el.onclick = (e) => { e.preventDefault(); state.view = el.dataset.view; render(); });
    $$("[data-action=open-ui]").forEach(el => el.onclick = () => openPluginUI(el.dataset.plugin));
    const search = $("#log-search"); if (search) search.oninput = () => { state.logQuery = search.value; render(); const n = $("#log-search"); if(n){ n.focus(); n.setSelectionRange(n.value.length,n.value.length); } };
    renderSignals();
  }
  async function loadSnap() { state.snap = await api("/v1/workbench/snapshot"); }
  async function refresh() { try { await loadSnap(); render(); } catch(e) { if(e.status === 401) showSignIn("会话已过期，请重新运行 truss workbench。", true); else $("#content").innerHTML = `<div class="notice">Failed to load snapshot: ${esc(e.message)}</div>`; } }
  async function openPluginUI(plugin) {
    try {
      const d = await api(`/v1/plugins/${encodeURIComponent(plugin)}/ui-ticket`, {method:"POST", body:"{}"});
      window.open(d.url, "_blank", "noopener");
    } catch(e) { alert("无法打开插件 UI: " + e.message); }
  }
  $("#token-form").onsubmit = async (e) => {
    e.preventDefault();
    const input = $("#token-input"), token = input.value.trim();
    input.value = "";
    $("#signin-error").textContent = "";
    try {
      const d = await api("/v1/workbench/session/token", {method:"POST", body:JSON.stringify({token})});
      state.me = d;
      await loadSnap(); showApp(); render();
    } catch(err) { $("#signin-error").textContent = err.message; }
  };
  $("#logout").onclick = async () => {
    try { await api("/v1/workbench/logout", {method:"POST"}); } catch {}
    state.me = null; state.snap = null; showSignIn("已退出工作台登录。", true); $("#signin-error").textContent = "";
  };
  $("#refresh").onclick = refresh;
  $$(".nav button").forEach(b => b.onclick = () => { state.view = b.dataset.view; render(); });

  (async () => {
    const hash = new URLSearchParams(location.hash.slice(1));
    if (hash.has("ticket")) {
      try {
        const d = await api("/v1/workbench/session", {method:"POST", body:JSON.stringify({ticket:hash.get("ticket")})});
        history.replaceState(null, "", location.pathname);
        state.me = d;
      } catch(e) { showSignIn("登录 ticket 无效、已使用或已过期。请重新运行 truss workbench。", true); history.replaceState(null, "", location.pathname); return; }
    }
    try {
      if (!state.me) state.me = await api("/v1/workbench/me");
      await loadSnap(); showApp(); render();
    } catch(e) { showSignIn(undefined, false); if(e.status && e.status !== 401) $("#signin-error").textContent = e.message; }
  })();
})();

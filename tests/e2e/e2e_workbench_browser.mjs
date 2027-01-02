// 本文件（e2e_workbench_browser.mjs）：0117 真实 Edge/Chromium CDP 冒烟——
// 本机免登录工作台（默认）/严格模式 token 登录（TRUSS_E2E_STRICT=1）、双语切换、
// Workflow 用途说明、Logs 双栏与筛选、Hooks 分组宽编辑器、Build 只读页、
// Workflow runs 摘要分页/详情按需加载/摘要未变跳过重绘；
// 可选 TRUSS_UI_PLUGIN=<short-name> 时验证本机直接打开插件 UI。
//
// 用法：先启动宿主并设置 TRUSS_URL；
//   本机模式：node tests/e2e/e2e_workbench_browser.mjs
//   严格模式：启动宿主加 -require-local-auth，设置 TRUSS_E2E_STRICT=1 与 TRUSS_ADMIN_TOKEN
// 可选 TRUSS_E2E_BROWSER 指定浏览器路径；Windows 默认 Edge。

import { spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";

const base = (process.env.TRUSS_URL || "http://127.0.0.1:7788").replace(/\/$/, "");
const token = process.env.TRUSS_ADMIN_TOKEN || "";
const strict = process.env.TRUSS_E2E_STRICT === "1" || process.env.TRUSS_REQUIRE_LOCAL_AUTH === "1";
const uiPlugin = process.env.TRUSS_UI_PLUGIN || "";
const requireDescriptions = process.env.TRUSS_E2E_REQUIRE_DESCRIPTIONS === "1";
const browser = process.env.TRUSS_E2E_BROWSER || "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe";
if (strict && !token) throw new Error("strict mode requires TRUSS_ADMIN_TOKEN");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const debugPort = Number(process.env.TRUSS_E2E_DEBUG_PORT || 9338);
const profile = await mkdtemp(path.join(os.tmpdir(), "truss-workbench-e2e-"));
let child = null;
if (process.env.TRUSS_E2E_ATTACH !== "1") {
  child = spawn(browser, ["--headless=new", "--disable-gpu", "--no-sandbox", "--no-first-run", "--no-default-browser-check",
    `--remote-debugging-port=${debugPort}`, `--user-data-dir=${profile}`, "about:blank"], {stdio: "inherit"});
}

async function waitJson(url, tries = 60) {
  let err;
  for (let i = 0; i < tries; i++) {
    try { const r = await fetch(url); if (r.ok) return await r.json(); } catch (e) { err = e; }
    await sleep(200);
  }
  throw new Error(`CDP endpoint unavailable: ${err?.message || url}; edgeExit=${child.exitCode}`);
}
let ws;
try {
  const tabs = await waitJson(`http://127.0.0.1:${debugPort}/json/list`);
  const tab = tabs.find((x) => x.type === "page");
  if (!tab) throw new Error("no page target");
  ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
  let seq = 0;
  const pending = new Map();
  const exceptions = [];
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data);
    if (m.method === "Runtime.exceptionThrown") exceptions.push(m.params.exceptionDetails?.text || "exception");
    if (m.id && pending.has(m.id)) { const {resolve, reject} = pending.get(m.id); pending.delete(m.id); m.error ? reject(new Error(JSON.stringify(m.error))) : resolve(m.result); }
  };
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++seq; pending.set(id, {resolve, reject}); ws.send(JSON.stringify({id, method, params}));
  });
  const evaluate = async (expression) => {
    const r = await send("Runtime.evaluate", {expression, awaitPromise: true, returnByValue: true});
    if (r.exceptionDetails) throw new Error("page exception: " + JSON.stringify(r.exceptionDetails));
    return r.result?.value;
  };
  const waitFor = async (expression, label, tries = 120) => {
    for (let i = 0; i < tries; i++) {
      if (await evaluate(`Boolean(${expression})`)) return;
      await sleep(100);
    }
    throw new Error("timeout waiting for " + label);
  };
  await send("Page.enable");
  await send("Runtime.enable");
  await send("Emulation.setDeviceMetricsOverride", {width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false});
  await send("Page.navigate", {url: base + "/workbench/"});

  let mode;
  if (strict) {
    await waitFor("document.querySelector('#booting')?.hidden && !document.querySelector('#signin')?.hidden", "strict sign-in page");
    const initial = await evaluate("({signin:!document.querySelector('#signin').hidden, app:!document.querySelector('#app').hidden})");
    if (!initial.signin || initial.app) throw new Error("strict mode should show sign-in only: " + JSON.stringify(initial));
    const result = await evaluate(`(async()=>{
      const input=document.querySelector('#token-input'); input.value=${JSON.stringify(token)};
      document.querySelector('#token-form').requestSubmit();
      for(let i=0;i<100;i++){
        if(!document.querySelector('#app').hidden && document.querySelector('#signin').hidden) return {ok:true,inputValue:input.value};
        await new Promise(r=>setTimeout(r,50));
      }
      return {ok:false,inputValue:input.value,err:document.querySelector('#signin-error').textContent};
    })()`);
    if (!result.ok) throw new Error("token login did not switch to app: " + JSON.stringify(result));
    if (result.inputValue !== "") throw new Error("token input was not cleared after submit");
    const ui = await evaluate("({localBadge:!document.querySelector('#local-noauth').hidden, logout:!document.querySelector('#logout').hidden})");
    if (ui.localBadge || !ui.logout) throw new Error("strict mode controls wrong: " + JSON.stringify(ui));
    mode = "strict-token-login";
  } else {
    await waitFor("document.querySelector('#booting')?.hidden && !document.querySelector('#app')?.hidden", "local no-login app");
    const ui = await evaluate(`({
      signinHidden: document.querySelector('#signin').hidden,
      appHidden: document.querySelector('#app').hidden,
      localBadge: !document.querySelector('#local-noauth').hidden,
      logoutHidden: document.querySelector('#logout').hidden,
      cookieLeak: document.cookie.includes('truss_workbench'),
    })`);
    if (!ui.signinHidden || ui.appHidden) throw new Error("local mode should open app directly: " + JSON.stringify(ui));
    if (!ui.localBadge || !ui.logoutHidden) throw new Error("local mode badge/logout controls wrong: " + JSON.stringify(ui));
    if (ui.cookieLeak) throw new Error("truss_workbench must be HttpOnly");
    mode = "local-no-login";
  }

  const beforeLang = await evaluate("document.documentElement.lang");
  await evaluate("document.querySelector('[data-lang-toggle]').click(); true");
  const afterLang = await evaluate("document.documentElement.lang");
  const titleAfter = await evaluate("document.querySelector('#page-title').textContent");
  if (beforeLang === afterLang) throw new Error(`language did not switch: ${beforeLang}`);
  const expectZh = afterLang.startsWith("zh");
  if (titleAfter !== (expectZh ? "概览" : "Overview")) throw new Error(`translated title mismatch: ${afterLang}/${titleAfter}`);

  await evaluate("document.querySelector('[data-view=build]').click(); true");
  await waitFor("document.querySelector('#content')?.textContent?.includes('Build plan') || document.querySelector('#content')?.textContent?.includes('构建方式')", "build view");
  const buildText = await evaluate("document.querySelector('#content').textContent");
  if (!(buildText.includes("Source folders") || buildText.includes("源码目录"))) throw new Error("build read-only view missing");

  await evaluate("document.querySelector('[data-view=choreographer]').click(); true");
  await waitFor("document.querySelector('.workflow-purpose-text')", "workflow purpose");
  const workflow = await evaluate(`(() => {
    const purposes = [...document.querySelectorAll('.workflow-purpose-text')].map(x => x.textContent.trim()).filter(Boolean);
    const missing = purposes.filter(x => /Purpose not provided|未填写用途说明/.test(x));
    return {count: purposes.length, missing: missing.length, sample: purposes.slice(0, 3), nodes: document.querySelectorAll('.workflow-nodes').length};
  })()`);
  if (workflow.count < 1 || workflow.nodes < 1) throw new Error("workflow purposes/nodes missing: " + JSON.stringify(workflow));
  if (requireDescriptions && workflow.missing > 0) throw new Error("workflow descriptions missing: " + JSON.stringify(workflow));

  await evaluate("document.querySelector('[data-view=logs]').click(); true");
  await waitFor("document.querySelector('.logs-split') && document.querySelector('#log-list') && document.querySelector('#log-detail')", "logs split view");
  await waitFor("document.querySelectorAll('#log-list .log-entry').length > 0", "logs entries");
  const logsBefore = await evaluate(`(() => {
    const list = document.querySelector('#log-list'), detail = document.querySelector('#log-detail');
    const lb = list.getBoundingClientRect(), db = detail.getBoundingClientRect();
    return {entries: document.querySelectorAll('#log-list .log-entry').length, hideHttp: document.querySelector('#log-hide-http')?.checked,
      sideBySide: lb.right <= db.left + 2, count: document.querySelector('#log-count')?.textContent || ''};
  })()`);
  if (!logsBefore.sideBySide) throw new Error("logs split panes are not side-by-side on wide viewport: " + JSON.stringify(logsBefore));
  if (!logsBefore.hideHttp) throw new Error("log hide-http should default on");
  await evaluate("document.querySelector('#log-list .log-entry').click(); true");
  await waitFor("document.querySelector('#log-detail .log-detail-explain')?.textContent?.trim()", "log detail explanation");
  const logDetail = await evaluate("({text: document.querySelector('#log-detail')?.textContent || '', raw: !!document.querySelector('#log-detail details')})");
  if (logDetail.text.length < 10 || !logDetail.raw) throw new Error("log detail missing explanation/raw JSON: " + JSON.stringify(logDetail).slice(0, 300));
  await evaluate("document.querySelector('#log-hide-http').click(); true");
  await sleep(150);
  const logsAfter = await evaluate("({entries: document.querySelectorAll('#log-list .log-entry').length, count: document.querySelector('#log-count')?.textContent || ''})");

  await evaluate("document.querySelector('[data-view=hooks]').click(); true");
  await waitFor("document.querySelector('.hooks-split') && document.querySelector('.hook-template')", "hooks editor");
  const hooks = await evaluate(`(() => {
    const ta = document.querySelector('.hook-template');
    const r = ta.getBoundingClientRect();
    const navItems = document.querySelectorAll('[data-hook-select]').length;
    const groups = document.querySelectorAll('[data-hook-group]').length;
    return {navItems, groups, width: Math.round(r.width), height: Math.round(r.height), preview: (document.querySelector('#hook-preview-text')?.textContent || '').length,
      charText: document.querySelector('#hook-char-count')?.textContent || ''};
  })()`);
  if (hooks.navItems < 17 || hooks.groups < 4) throw new Error("hooks groups/nav missing: " + JSON.stringify(hooks));
  if (hooks.width < 300 || hooks.height < 200) throw new Error("hooks textarea too small: " + JSON.stringify(hooks));
  if (hooks.preview < 10) throw new Error("hooks preview missing");
  if (!/bytes|字节|16/.test(hooks.charText)) throw new Error("hooks byte counter missing: " + JSON.stringify(hooks));
  await evaluate("document.querySelectorAll('[data-hook-select]')[1]?.click(); true");
  await sleep(150);
  const hookSwitched = await evaluate("({active: document.querySelectorAll('.hook-nav-item.active').length, textarea: !!document.querySelector('.hook-template')})");
  if (!hookSwitched.active || !hookSwitched.textarea) throw new Error("hooks template switch failed: " + JSON.stringify(hookSwitched));

  await evaluate("document.querySelector('[data-view=runs]').click(); true");
  await waitFor("document.querySelectorAll('details[data-run-detail]').length > 0", "runs summary list");
  const runsInitial = await evaluate(`(() => {
    const rows = [...document.querySelectorAll('details[data-run-detail]')];
    return {rows: rows.length, firstId: rows[0]?.dataset.runDetail || '',
      total: document.querySelector('.run-table-foot')?.textContent?.trim() || '',
      detailBodies: document.querySelectorAll('.run-detail-body').length,
      rawJson: [...document.querySelectorAll('details[data-detail-key]')].filter(d => (d.dataset.detailKey || '').endsWith(':json')).length,
      runRequests: performance.getEntriesByType('resource').filter(e => e.name.includes('/v1/runs/')).length,
      loadMore: !!document.querySelector('[data-action="load-more-runs"]')};
  })()`);
  if (runsInitial.rows < 1 || runsInitial.rows > 50) throw new Error("runs page should render at most 50 summary rows initially: " + JSON.stringify(runsInitial));
  if (runsInitial.detailBodies !== 0 || runsInitial.rawJson !== 0 || runsInitial.runRequests !== 0) throw new Error("runs page must not prefetch or pre-render details/raw JSON: " + JSON.stringify(runsInitial));
  await evaluate("document.querySelector('details[data-run-detail] summary').click(); true");
  await waitFor("document.querySelector('.run-detail-body') && [...document.querySelectorAll('details[data-detail-key]')].some(d => (d.dataset.detailKey || '').endsWith(':json'))", "lazy run detail and raw JSON");
  const runsExpanded = await evaluate(`(() => {
    const row = document.querySelector('details[data-run-detail]');
    return {open: !!row?.open, detailBodies: document.querySelectorAll('.run-detail-body').length,
      rawJson: [...document.querySelectorAll('details[data-detail-key]')].filter(d => (d.dataset.detailKey || '').endsWith(':json')).length,
      runRequests: performance.getEntriesByType('resource').filter(e => e.name.includes('/v1/runs/')).length,
      steps: row?.querySelectorAll('.run-detail-body ol li').length || 0};
  })()`);
  if (!runsExpanded.open || runsExpanded.detailBodies !== 1 || runsExpanded.rawJson !== 1 || runsExpanded.runRequests < 1 || runsExpanded.steps < 1) throw new Error("lazy run detail did not load on expand: " + JSON.stringify(runsExpanded));
  await evaluate("window.__trussRunsTable = document.querySelector('#content table'); window.__trussRunsStamp = document.querySelector('#stamp')?.textContent || ''; true");
  await sleep(3300);
  const runsStable = await evaluate(`({
    sameTable: !!(window.__trussRunsTable && window.__trussRunsTable.isConnected),
    stampBefore: window.__trussRunsStamp || "", stampAfter: document.querySelector('#stamp')?.textContent || "",
    open: document.querySelector('details[data-run-detail]')?.open === true,
    detailBodies: document.querySelectorAll('.run-detail-body').length
  })`);
  if (!runsStable.sameTable || runsStable.stampBefore === runsStable.stampAfter || !runsStable.open || runsStable.detailBodies !== 1) throw new Error("runs page should skip re-render on unchanged summary while updating the stamp and preserving the open detail: " + JSON.stringify(runsStable));
  let runsMore = null;
  if (runsInitial.loadMore) {
    await evaluate("document.querySelector('[data-action=load-more-runs]').click(); true");
    await waitFor(`document.querySelectorAll('details[data-run-detail]').length > ${runsInitial.rows}`, "load more runs");
    runsMore = await evaluate(`({
      rows: document.querySelectorAll('details[data-run-detail]').length,
      open: document.querySelector('details[data-run-detail]')?.open === true,
      detailBodies: document.querySelectorAll('.run-detail-body').length,
      loadMore: !!document.querySelector('[data-action="load-more-runs"]')
    })`);
    if (runsMore.rows <= runsInitial.rows || !runsMore.open || runsMore.detailBodies !== 1) throw new Error("load more runs failed or lost the open detail: " + JSON.stringify(runsMore));
  }

  let pluginUI = null;
  if (uiPlugin && !strict) {
    const url = base + "/ui/" + encodeURIComponent(uiPlugin) + "/";
    await send("Page.navigate", {url});
    await waitFor("document.querySelector('#frame')?.getAttribute('src')?.includes('/assets/')", "plugin UI iframe");
    const ui = await evaluate(`({
      path: location.pathname,
      srcHasAssets: document.querySelector('#frame')?.getAttribute('src')?.includes('/assets/') || false,
      status: (document.querySelector('#status')?.textContent || '').trim(),
    })`);
    if (!ui.srcHasAssets || ui.status) throw new Error("plugin UI direct open failed: " + JSON.stringify(ui));
    pluginUI = ui;
  }
  if (exceptions.length) throw new Error("browser page exceptions: " + exceptions.join("; "));
  console.log(JSON.stringify({ok:true, mode, language:[beforeLang,afterLang], titleAfter, buildView:true, workflow, logsBefore, logsAfter, hooks, runs:{initial:runsInitial, expanded:runsExpanded, stable:runsStable, more:runsMore}, pluginUI}));
  try { await send("Browser.close"); } catch {}
} finally {
  try { ws?.close(); } catch {}
  try { child?.kill(); } catch {}
  await sleep(300);
  await rm(profile, {recursive:true, force:true}).catch(() => {});
}

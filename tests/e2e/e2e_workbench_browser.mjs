// 本文件（e2e_workbench_browser.mjs）：真实 Edge/Chromium CDP 冒烟——手动 token 登录切换、HttpOnly cookie、双语切换、Build 只读页。
// 用法：先启动宿主并设置 TRUSS_URL / TRUSS_ADMIN_TOKEN；`node tests/e2e/e2e_workbench_browser.mjs`
// 可选 TRUSS_E2E_BROWSER 指定浏览器路径；Windows 默认使用 Edge。

import { spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";

const base = (process.env.TRUSS_URL || "http://127.0.0.1:7788").replace(/\/$/, "");
const token = process.env.TRUSS_ADMIN_TOKEN || "";
const browser = process.env.TRUSS_E2E_BROWSER || "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe";
if (!token) throw new Error("set TRUSS_ADMIN_TOKEN");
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
  await send("Page.enable");
  await send("Runtime.enable");
  await send("Page.navigate", {url: base + "/workbench/"});
  for (let i = 0; i < 100; i++) {
    if (await evaluate("document.readyState === 'complete' && !!document.querySelector('#token-form')")) break;
    await sleep(100);
  }
  // 首次无 cookie：登录页可见，工作台隐藏。
  const initial = await evaluate("({signin:!document.querySelector('#signin').hidden, app:!document.querySelector('#app').hidden})");
  if (!initial.signin || initial.app) throw new Error("unauthenticated page should show sign-in only: " + JSON.stringify(initial));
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
  if (await evaluate("document.cookie.includes('truss_workbench')")) throw new Error("truss_workbench must be HttpOnly");
  const beforeLang = await evaluate("document.documentElement.lang");
  await evaluate("document.querySelector('[data-lang-toggle]').click(); true");
  const afterLang = await evaluate("document.documentElement.lang");
  const titleAfter = await evaluate("document.querySelector('#page-title').textContent");
  if (beforeLang === afterLang) throw new Error(`language did not switch: ${beforeLang}`);
  const expectZh = afterLang.startsWith("zh");
  if (titleAfter !== (expectZh ? "概览" : "Overview")) throw new Error(`translated title mismatch: ${afterLang}/${titleAfter}`);
  await evaluate("document.querySelector('[data-view=build]').click(); true");
  const buildText = await evaluate("document.querySelector('#content').textContent");
  if (!(buildText.includes("Source folders") || buildText.includes("源码目录"))) throw new Error("build read-only view missing");
  if (!(buildText.includes("Build plan") || buildText.includes("构建方式"))) throw new Error("build plan missing");
  if (exceptions.length) throw new Error("browser page exceptions: " + exceptions.join("; "));
  console.log(JSON.stringify({ok:true, login:"token->cookie->workbench", cookie:"HttpOnly", language:[beforeLang,afterLang], titleAfter, buildView:true}));
  try { await send("Browser.close"); } catch {}
} finally {
  try { ws?.close(); } catch {}
  try { child?.kill(); } catch {}
  await sleep(300);
  await rm(profile, {recursive:true, force:true}).catch(() => {});
}

// 本文件（workbench_local_ui_test.go）：0117 本机免登录 UI 的 JS 行为测试——
// localNoAuth=true 时隐藏登录页与 Sign out 并显示“本机免登录 / Local no-login”标识；
// 严格模式保留登录页、手动 token 登录与 Sign out；#ticket 链接流程兼容；
// 缺失 localNoAuth 字段时按严格模式界面兜底（通过 node 执行生产内嵌 workbench.js）。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkbenchLocalNoAuthJSBehavior(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH; skipping JS runtime behavior test")
	}
	js, err := workbenchAssets.ReadFile("workbench_assets/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	jsPath := filepath.Join(dir, "workbench.js")
	if err := os.WriteFile(jsPath, js, 0o644); err != nil {
		t.Fatal(err)
	}
	pathJSON, _ := json.Marshal(filepath.ToSlash(jsPath))
	harness := strings.ReplaceAll(workbenchLocalJSHarness, "__WORKBENCH_JS_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("workbench local-mode JS behavior test failed: %v\n%s", runErr, string(out))
	}
	if !strings.Contains(string(out), "WORKBENCH_LOCAL_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

const workbenchLocalJSHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const rawJs = fs.readFileSync(__WORKBENCH_JS_PATH__, 'utf8');
const trimmed = rawJs.trimEnd();
assert.ok(trimmed.endsWith('})();'), 'workbench.js must end with IIFE close');
const inner = trimmed.slice(0, trimmed.length - '})();'.length);
const code = inner + '\nglobalThis.__wb = { state, render, applyLocalMode, applyLanguage, localNoAuth, showApp, showSignIn, setLang, refresh, pollRefresh, actionFailure, loadSnap, recoverSessionAfter401, refreshMe, cancelRun };\n})();';

const UNAUTH = { status: 401, body: { error: '需要工作台会话' } };
const SNAP = { status: 200, body: { version: 'v-test', dataDir: '/data', projects: [], runs: [], plugins: [], rounds: [], logs: [], goals: [], approvals: [], workflows: [], buildSources: [], pluginConfigs: [], pluginCalls: [], builtinBundles: [] } };
const ME_LOCAL = { status: 200, body: { ok: true, csrf: 'csrf-local', idleExpiresAt: '2099-01-01T00:00:00Z', absoluteExpiresAt: '2099-04-01T00:00:00Z', localNoAuth: true } };
const ME_LOCAL_2 = { status: 200, body: { ok: true, csrf: 'csrf-local-2', idleExpiresAt: '2099-01-01T00:00:00Z', absoluteExpiresAt: '2099-04-01T00:00:00Z', localNoAuth: true } };
const ME_LOCAL_3 = { status: 200, body: { ok: true, csrf: 'csrf-local-3', idleExpiresAt: '2099-01-01T00:00:00Z', absoluteExpiresAt: '2099-04-01T00:00:00Z', localNoAuth: true } };
const ME_LOCAL_4 = { status: 200, body: { ok: true, csrf: 'csrf-local-4', idleExpiresAt: '2099-01-01T00:00:00Z', absoluteExpiresAt: '2099-04-01T00:00:00Z', localNoAuth: true } };
const ME_LOCAL_5 = { status: 200, body: { ok: true, csrf: 'csrf-local-5', idleExpiresAt: '2099-01-01T00:00:00Z', absoluteExpiresAt: '2099-04-01T00:00:00Z', localNoAuth: true } };
const SNAP_401 = { status: 401, body: { error: '需要工作台会话' } };
const ME_LEGACY = { status: 200, body: { ok: true, csrf: 'csrf-legacy' } };
const TOKEN_OK = { status: 200, body: { ok: true, csrf: 'csrf-token', localNoAuth: false } };
const TICKET_OK = { status: 200, body: { ok: true, csrf: 'csrf-ticket', localNoAuth: false } };
const TICKET_BAD = { status: 401, body: { error: 'ticket 无效、已使用或已过期' } };

async function boot(opts) {
  opts = opts || {};
  const els = new Map();
  const calls = [];
  const historyCalls = [];
  function makeEl(tag) {
    tag = tag || 'div';
    return {
      tagName: String(tag).toUpperCase(), innerHTML: '', textContent: '', value: '', placeholder: '', title: '',
      disabled: false, checked: false, hidden: false, className: '',
      dataset: {}, style: {}, classList: { toggle() {}, add() {}, remove() {} },
      focus() {}, click() {}, blur() {}, appendChild() {}, setAttribute() {}, removeAttribute() {},
      addEventListener() {}, removeEventListener() {}, dispatchEvent() { return true; }, setSelectionRange() {},
      querySelector() { return null; }, querySelectorAll() { return []; }, contains() { return false; },
    };
  }
  function getEl(key) { if (!els.has(key)) els.set(key, makeEl('div')); return els.get(key); }
  const location = { hash: opts.hash || '', pathname: '/', href: 'http://127.0.0.1:7788/workbench/' };
  const history = { replaceState(_a, _b, url) { historyCalls.push(url); location.hash = ''; } };
  const queues = {
    me: Array.isArray(opts.meQueue) ? opts.meQueue.slice() : [],
    snapshot: Array.isArray(opts.snapshotQueue) ? opts.snapshotQueue.slice() : [],
  };
  const doc = {
    title: '', hidden: false, documentElement: { dataset: {}, lang: '' }, body: makeEl('body'),
    querySelector: (sel) => getEl('sel:' + sel),
    querySelectorAll: () => [],
    createElement: (tag) => makeEl(tag),
    getElementById: (id) => getEl('id:' + id),
    addEventListener: () => {}, removeEventListener: () => {},
  };
  const store = {};
  const sandbox = {
    console, URLSearchParams, setTimeout: (fn, ms) => (Number(ms) >= 4000 ? 0 : setTimeout(fn, ms)), clearTimeout, setInterval: () => 1, clearInterval: () => {},
    document: doc, navigator: { language: opts.lang || 'en' },
    location, history,
    localStorage: { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); }, removeItem: (k) => { delete store[k]; } },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    alert: () => {}, confirm: () => true,
    Event: function (type, init) { return Object.assign({ type }, init); },
    fetch: async (url, o) => {
      o = o || {};
      const u = String(url);
      calls.push({ url: u, method: o.method || 'GET', body: typeof o.body === 'string' ? o.body : '', headers: o.headers || {} });
      let res;
      if (u === '/v1/workbench/me') res = queues.me.length ? queues.me.shift() : (opts.me || UNAUTH);
      else if (u === '/v1/workbench/snapshot') res = queues.snapshot.length ? queues.snapshot.shift() : (opts.snapshot || SNAP);
      else if (u === '/v1/workbench/session/token') res = opts.token || TOKEN_OK;
      else if (u === '/v1/workbench/session') res = opts.session || TICKET_OK;
      else if (u === '/v1/workbench/logout') res = { status: 200, body: { ok: true } };
      else if (opts.routes && Object.prototype.hasOwnProperty.call(opts.routes, u)) res = opts.routes[u];
      else res = { status: 200, body: { ok: true } };
      if (res && res.delay) await new Promise((resolve) => setTimeout(resolve, res.delay));
      return { ok: res.status >= 200 && res.status < 300, status: res.status, json: async () => res.body };
    },
  };
  sandbox.addEventListener = () => {};
  sandbox.removeEventListener = () => {};
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(code, sandbox, { filename: 'workbench.js' });
  await new Promise((r) => setTimeout(r, 40));
  return { wb: sandbox.__wb, el: (sel) => getEl('sel:' + sel), calls, historyCalls, sandbox };
}

(async () => {
  // 1. 本机免登录：/me 200 + localNoAuth=true → 无登录页、无 Sign out、显示标识；登出被兜底忽略。
  const local = await boot({ me: ME_LOCAL, snapshot: SNAP });
  const wb = local.wb;
  assert.ok(wb, 'workbench test exports missing');
  assert.strictEqual(wb.state.me.localNoAuth, true);
  assert.strictEqual(local.el('#signin').hidden, true, 'login page must be hidden in local no-login mode');
  assert.strictEqual(local.el('#app').hidden, false, 'app must be visible in local no-login mode');
  assert.strictEqual(local.el('#booting').hidden, true, 'loading placeholder is hidden once /me resolves');
  assert.strictEqual(local.el('#local-noauth').hidden, false, 'local no-login badge must be visible');
  assert.strictEqual(local.el('#local-noauth').textContent, 'Local no-login');
  assert.strictEqual(local.el('#logout').hidden, true, 'Sign out must be hidden in local no-login mode');
  assert.strictEqual(local.el('#logout').disabled, true, 'Sign out must be disabled in local no-login mode');
  assert.ok(local.calls.some((c) => c.url === '/v1/workbench/me'), 'boot calls /me');
  assert.ok(local.calls.some((c) => c.url === '/v1/workbench/snapshot'), 'boot loads snapshot');
  assert.ok(!local.calls.some((c) => c.url === '/v1/workbench/logout'), 'no logout request during boot');
  wb.state.lang = 'zh';
  wb.applyLanguage();
  assert.strictEqual(local.el('#local-noauth').textContent, '本机免登录');
  assert.strictEqual(local.el('#logout').textContent, '退出登录');
  const beforeLogout = local.calls.length;
  await local.el('#logout').onclick();
  assert.strictEqual(local.calls.length, beforeLogout, 'local-mode logout handler must not call the API');
  assert.ok(wb.state.me && wb.state.me.localNoAuth, 'local-mode session remains active');

  // 2. 失效 ticket 在本机免登录下回退 /me 直接进入，不把用户留在登录错误页。
  const ticketLocal = await boot({ hash: '#ticket=used-ticket', me: ME_LOCAL, snapshot: SNAP, session: TICKET_BAD });
  assert.strictEqual(ticketLocal.el('#app').hidden, false, 'expired ticket falls back to local auto-login');
  assert.strictEqual(ticketLocal.el('#signin').hidden, true, 'no login page in local mode after expired ticket');
  assert.strictEqual(ticketLocal.el('#local-noauth').hidden, false);
  assert.ok(ticketLocal.historyCalls.includes('/'), 'ticket hash is cleared');
  const sessCall = ticketLocal.calls.find((c) => c.url === '/v1/workbench/session');
  assert.ok(sessCall && sessCall.method === 'POST' && sessCall.body.includes('used-ticket'), 'ticket is posted to /session');
  assert.ok(ticketLocal.calls.some((c) => c.url === '/v1/workbench/me'), 'falls back to /me when ticket fails');

  // 3. 严格模式有效 ticket 流程保持兼容：直接进入，不调用 /me，保留 Sign out。
  const ticketStrict = await boot({ hash: '#ticket=good-ticket', me: UNAUTH, snapshot: SNAP, session: TICKET_OK });
  assert.strictEqual(ticketStrict.el('#app').hidden, false, 'valid ticket enters the app');
  assert.strictEqual(ticketStrict.el('#signin').hidden, true);
  assert.strictEqual(ticketStrict.el('#booting').hidden, true);
  assert.strictEqual(ticketStrict.el('#local-noauth').hidden, true, 'strict ticket flow keeps the local badge hidden');
  assert.strictEqual(ticketStrict.el('#logout').hidden, false, 'strict mode keeps Sign out');
  assert.strictEqual(ticketStrict.wb.state.me.csrf, 'csrf-ticket');
  assert.ok(!ticketStrict.calls.some((c) => c.url === '/v1/workbench/me'), 'valid ticket skips /me');
  assert.ok(ticketStrict.historyCalls.includes('/'), 'ticket hash is cleared');

  // 4. 严格模式：登录页、手动 token 登录、Sign out 保留。
  const strict = await boot({ me: UNAUTH, snapshot: SNAP });
  assert.strictEqual(strict.el('#signin').hidden, false, 'strict mode shows the login page');
  assert.strictEqual(strict.el('#app').hidden, true);
  assert.strictEqual(strict.el('#booting').hidden, true, 'loading placeholder is hidden once strict /me 401 resolves');
  assert.strictEqual(strict.el('#local-noauth').hidden, true, 'strict mode hides the local badge');
  assert.strictEqual(strict.el('#logout').hidden, false, 'strict mode keeps Sign out available');
  assert.strictEqual(strict.wb.state.me, null);
  assert.strictEqual(strict.el('#signin-message').textContent, 'Run truss workbench to open a ticket-signed page, or enter from a workstation entry.');
  strict.el('#token-input').value = ' super-secret ';
  await strict.el('#token-form').onsubmit({ preventDefault() {} });
  assert.strictEqual(strict.el('#token-input').value, '', 'token input is cleared after submit');
  const tokenCall = strict.calls.filter((c) => c.url === '/v1/workbench/session/token').pop();
  assert.ok(tokenCall && tokenCall.method === 'POST', 'manual token exchange uses POST');
  assert.ok(tokenCall.body.includes('super-secret') && !tokenCall.body.includes('super-secret '), 'token is trimmed before sending');
  assert.strictEqual(strict.wb.state.me.csrf, 'csrf-token');
  assert.strictEqual(strict.el('#signin').hidden, true, 'manual login enters the app');
  assert.strictEqual(strict.el('#app').hidden, false);
  assert.strictEqual(strict.el('#local-noauth').hidden, true, 'manual login in strict mode has no local badge');
  assert.strictEqual(strict.el('#logout').hidden, false, 'manual login in strict mode keeps Sign out');
  assert.strictEqual(strict.el('#logout').disabled, false);
  await strict.el('#logout').onclick();
  const logoutCall = strict.calls.filter((c) => c.url === '/v1/workbench/logout').pop();
  assert.ok(logoutCall && logoutCall.method === 'POST', 'logout posts to /v1/workbench/logout');
  assert.strictEqual(strict.wb.state.me, null);
  assert.strictEqual(strict.el('#signin').hidden, false, 'logout returns to the login page');
  assert.strictEqual(strict.el('#app').hidden, true);
  assert.ok(strict.el('#signin-message').textContent.includes('Signed out of the workbench'), 'logout message shown: ' + strict.el('#signin-message').textContent);

  // 5. 严格模式失效 ticket：保留 ticket 错误文案（不会被本机模式吞掉）。
  const badTicket = await boot({ hash: '#ticket=bad-ticket', me: UNAUTH, snapshot: SNAP, session: TICKET_BAD });
  assert.strictEqual(badTicket.el('#signin').hidden, false, 'strict mode shows the login page for an invalid ticket');
  assert.strictEqual(badTicket.el('#app').hidden, true);
  assert.ok(badTicket.el('#signin-message').textContent.includes('Invalid, used or expired sign-in ticket'), 'strict invalid-ticket copy retained: ' + badTicket.el('#signin-message').textContent);
  assert.ok(badTicket.calls.some((c) => c.url === '/v1/workbench/me'), 'strict invalid ticket still checks /me');
  assert.ok(badTicket.historyCalls.includes('/'), 'bad ticket hash is cleared');

  // 6. 容错：后端未返回 localNoAuth 时按严格模式界面兜底，不误显示本机标识。
  const legacy = await boot({ me: ME_LEGACY, snapshot: SNAP });
  assert.strictEqual(legacy.el('#app').hidden, false, '200 /me without localNoAuth still enters the app');
  assert.strictEqual(legacy.el('#signin').hidden, true);
  assert.strictEqual(legacy.el('#local-noauth').hidden, true, 'missing localNoAuth must not show the local badge');
  assert.strictEqual(legacy.el('#logout').hidden, false, 'missing localNoAuth keeps Sign out');

  // 7. P1-3 本机模式会话失效：refresh 收到 401 先 /me 自动补会话，成功后保持 app、不闪登录页。
  const localRefresh = await boot({ meQueue: [ME_LOCAL, ME_LOCAL_2], snapshotQueue: [SNAP, SNAP_401, SNAP] });
  await localRefresh.wb.refresh();
  assert.strictEqual(localRefresh.wb.state.me.csrf, 'csrf-local-2', 'refresh recovers the session via /me');
  assert.strictEqual(localRefresh.el('#signin').hidden, true, 'local 401 refresh must not show the login page');
  assert.strictEqual(localRefresh.el('#app').hidden, false);
  assert.strictEqual(localRefresh.el('#local-noauth').hidden, false);
  assert.strictEqual(localRefresh.el('#booting').hidden, true);
  assert.strictEqual(localRefresh.calls.filter((c) => c.url === '/v1/workbench/snapshot').length, 3, 'snapshot is retried after recovery');
  assert.strictEqual(localRefresh.calls.filter((c) => c.url === '/v1/workbench/me').length, 2, 'recovery calls /me once');

  // 8. 本机模式轮询刷新同样自动补会话。
  const localPoll = await boot({ meQueue: [ME_LOCAL, ME_LOCAL_3], snapshotQueue: [SNAP, SNAP_401, SNAP] });
  await localPoll.wb.pollRefresh();
  assert.strictEqual(localPoll.wb.state.me.csrf, 'csrf-local-3', 'poll refresh recovers the session via /me');
  assert.strictEqual(localPoll.el('#signin').hidden, true, 'local 401 poll must not show the login page');
  assert.strictEqual(localPoll.el('#app').hidden, false);
  assert.strictEqual(localPoll.el('#local-noauth').hidden, false);

  // 9. 本机模式写操作 401：补会话成功、刷新快照并提示重试（不自动重放写操作）。
  const localAction = await boot({ meQueue: [ME_LOCAL, ME_LOCAL_4], snapshotQueue: [SNAP, SNAP] });
  localAction.wb.actionFailure({ status: 401, message: 'expired' });
  await new Promise((r) => setTimeout(r, 40));
  assert.strictEqual(localAction.wb.state.me.csrf, 'csrf-local-4', 'action 401 recovers the session via /me');
  assert.strictEqual(localAction.el('#signin').hidden, true, 'action 401 in local mode keeps the app');
  assert.strictEqual(localAction.el('#app').hidden, false);
  assert.strictEqual(localAction.el('#local-noauth').hidden, false);
  assert.ok(localAction.el('#toast').textContent.includes('Session refreshed'), 'action 401 asks the user to retry: ' + localAction.el('#toast').textContent);
  assert.strictEqual(localAction.calls.filter((c) => c.url === '/v1/workbench/me').length, 2);

  // 10. 严格模式会话过期：/me 也 401 时才回登录页。
  const strictExpired = await boot({ hash: '#ticket=t', meQueue: [UNAUTH], snapshotQueue: [SNAP, SNAP_401], session: TICKET_OK });
  await strictExpired.wb.refresh();
  assert.strictEqual(strictExpired.wb.state.me, null, 'strict refresh 401 clears the session');
  assert.strictEqual(strictExpired.el('#signin').hidden, false, 'strict mode shows the login page when /me recovery fails');
  assert.strictEqual(strictExpired.el('#app').hidden, true);
  assert.strictEqual(strictExpired.el('#local-noauth').hidden, true);
  assert.ok(strictExpired.el('#signin-message').textContent.includes('Session expired'), 'expired-session message: ' + strictExpired.el('#signin-message').textContent);
  assert.ok(strictExpired.calls.some((c) => c.url === '/v1/workbench/me'), 'strict mode tries /me before showing sign-in');

  // 11. P2-8：boot 失败 / 回登录页时清空 state.me，本机 badge 不与登录页并存。
  const bootFail = await boot({ me: ME_LOCAL, snapshot: { status: 500, body: { error: 'snapshot exploded' } } });
  assert.strictEqual(bootFail.wb.state.me, null, 'failed boot clears state.me');
  assert.strictEqual(bootFail.el('#signin').hidden, false, 'failed boot shows the login page');
  assert.strictEqual(bootFail.el('#app').hidden, true);
  assert.strictEqual(bootFail.el('#local-noauth').hidden, true, 'local badge must not coexist with the login page');
  assert.strictEqual(bootFail.el('#logout').hidden, false, 'failed boot restores strict-mode Sign out chrome');
  assert.strictEqual(bootFail.el('#logout').disabled, false);
  assert.ok(bootFail.el('#signin-message').textContent.includes('Unable to refresh'), 'boot failure message: ' + bootFail.el('#signin-message').textContent);
  const ticketBootFail = await boot({ hash: '#ticket=ok', session: TICKET_OK, snapshot: { status: 500, body: { error: 'snapshot exploded' } } });
  assert.strictEqual(ticketBootFail.wb.state.me, null, 'ticket boot failure clears state.me');
  assert.strictEqual(ticketBootFail.el('#signin').hidden, false, 'ticket boot failure shows the login page');
  assert.strictEqual(ticketBootFail.el('#local-noauth').hidden, true);
  const back = await boot({ me: ME_LOCAL, snapshot: SNAP });
  assert.strictEqual(back.el('#local-noauth').hidden, false);
  back.wb.showSignIn('signinExpired', true);
  assert.strictEqual(back.wb.state.me, null, 'returning to sign-in clears state.me');
  assert.strictEqual(back.el('#signin').hidden, false);
  assert.strictEqual(back.el('#local-noauth').hidden, true, 'badge hidden after returning to sign-in');
  assert.strictEqual(back.el('#logout').hidden, false);

  // 12. P2-3：并发 401 恢复 single-flight，共用进行中的 /me 请求。
  const delayed2 = Object.assign({}, ME_LOCAL_2, { delay: 30 });
  const sf = await boot({ meQueue: [ME_LOCAL, delayed2], snapshot: SNAP });
  const sfResults = await Promise.all([sf.wb.recoverSessionAfter401(), sf.wb.recoverSessionAfter401()]);
  assert.strictEqual(sfResults[0], true);
  assert.strictEqual(sfResults[1], true);
  assert.strictEqual(sf.calls.filter((c) => c.url === '/v1/workbench/me').length, 2, 'concurrent recovery calls share one /me request');
  assert.strictEqual(sf.wb.state.me.csrf, 'csrf-local-2');

  // 13. 轮询刷新与写操作同时 401：也复用同一个 /me。
  const delayed3 = Object.assign({}, ME_LOCAL_3, { delay: 30 });
  const race = await boot({ meQueue: [ME_LOCAL, delayed3], snapshotQueue: [SNAP, SNAP_401, SNAP, SNAP] });
  const racePoll = race.wb.pollRefresh();
  race.wb.actionFailure({ status: 401, message: 'expired' });
  await racePoll;
  await new Promise((r) => setTimeout(r, 40));
  assert.strictEqual(race.calls.filter((c) => c.url === '/v1/workbench/me').length, 2, 'poll + write 401 share one /me request');
  assert.strictEqual(race.calls.filter((c) => c.url === '/v1/workbench/snapshot').length, 4, 'both retries reload the snapshot');
  assert.strictEqual(race.wb.state.me.csrf, 'csrf-local-3');
  assert.strictEqual(race.el('#signin').hidden, true);
  assert.strictEqual(race.el('#app').hidden, false);
  assert.ok(race.el('#toast').textContent.includes('Session refreshed'));

  // 14. P2-3：写操作遇 403 CSRF 时刷新 /me、提示重试，不自动重放写请求。
  const csrfRoutes = { '/v1/runs/run-1/cancel': { status: 403, body: { error: '工作台写请求需要同源 Origin 与 X-Truss-CSRF' } } };
  const csrf = await boot({ meQueue: [ME_LOCAL, ME_LOCAL_5], snapshot: SNAP, routes: csrfRoutes });
  const cancelBtn = { dataset: { run: 'run-1' }, disabled: false, textContent: 'Stop run' };
  await csrf.wb.cancelRun(cancelBtn);
  await new Promise((r) => setTimeout(r, 40));
  const writeCalls = csrf.calls.filter((c) => c.url === '/v1/runs/run-1/cancel');
  assert.strictEqual(writeCalls.length, 1, 'failed write is not automatically replayed');
  assert.strictEqual(writeCalls[0].method, 'POST');
  assert.strictEqual(writeCalls[0].headers['X-Truss-CSRF'], 'csrf-local', 'the failed write used the old CSRF token');
  assert.strictEqual(csrf.calls.filter((c) => c.url === '/v1/workbench/me').length, 2, '403 CSRF refreshes /me once');
  assert.strictEqual(csrf.calls.filter((c) => c.url === '/v1/workbench/snapshot').length, 1, '403 CSRF recovery does not replay work or reload the snapshot');
  assert.strictEqual(csrf.wb.state.me.csrf, 'csrf-local-5', 'latest CSRF is stored for the manual retry');
  assert.ok(csrf.el('#toast').textContent.includes('Security token refreshed'), '403 CSRF prompts the user to retry: ' + csrf.el('#toast').textContent);
  assert.strictEqual(csrf.el('#signin').hidden, true, '403 CSRF keeps the app open');
  assert.strictEqual(csrf.el('#app').hidden, false);
  assert.strictEqual(cancelBtn.disabled, false, 'action button is re-enabled for manual retry');

  // 15. 非 CSRF 的 403（同一 CSRF）保留通用失败提示，不误报令牌刷新。
  const perm = await boot({ meQueue: [ME_LOCAL, ME_LOCAL], snapshot: SNAP });
  perm.wb.actionFailure({ status: 403, message: 'forbidden by policy' });
  await new Promise((r) => setTimeout(r, 40));
  assert.strictEqual(perm.calls.filter((c) => c.url === '/v1/workbench/me').length, 2, '403 probes /me once');
  assert.ok(perm.el('#toast').textContent.includes('Action failed: forbidden by policy'), 'non-CSRF 403 keeps generic failure toast: ' + perm.el('#toast').textContent);
  assert.strictEqual(perm.el('#signin').hidden, true);
  assert.strictEqual(perm.wb.state.me.csrf, 'csrf-local');

  // 16. 严格模式 403 且 /me 失效：回登录页并清空状态。
  const csrfStrict = await boot({ hash: '#ticket=t', session: TICKET_OK, meQueue: [UNAUTH], snapshot: SNAP });
  csrfStrict.wb.actionFailure({ status: 403, message: '工作台写请求需要同源 Origin 与 X-Truss-CSRF' });
  await new Promise((r) => setTimeout(r, 40));
  assert.strictEqual(csrfStrict.wb.state.me, null);
  assert.strictEqual(csrfStrict.el('#signin').hidden, false, '403 with expired session falls back to sign-in');
  assert.strictEqual(csrfStrict.el('#app').hidden, true);
  assert.strictEqual(csrfStrict.el('#local-noauth').hidden, true);

  console.log('WORKBENCH_LOCAL_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

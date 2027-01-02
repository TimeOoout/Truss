// 本文件（workbench_logs_ui_test.go）：0117 工作台 Logs 页——事件解释词典（中英文）、
// 最新在上排序、默认选中最新可见条目、双栏列表/详情、隐藏 http.request 开关、
// 搜索/级别/项目筛选、自动刷新保持选中与未知事件回退的 JS 行为测试
// （通过 node 执行生产内嵌 workbench.js）。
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

func TestWorkbenchLogsJSExplanationSelectionAndFilters(t *testing.T) {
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
	harness := strings.ReplaceAll(workbenchLogsJSHarness, "__WORKBENCH_JS_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("workbench logs JS behavior test failed: %v\n%s", runErr, string(out))
	}
	if !strings.Contains(string(out), "WORKBENCH_LOGS_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

const workbenchLogsJSHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const rawJs = fs.readFileSync(__WORKBENCH_JS_PATH__, 'utf8');
const trimmed = rawJs.trimEnd();
assert.ok(trimmed.endsWith('})();'), 'workbench.js must end with IIFE close');
const inner = trimmed.slice(0, trimmed.length - '})();'.length);
const code = inner + '\nglobalThis.__wb = { state, render, renderLogs, renderBuild, logExplanation, logVisibleEntries, logSortNewestFirst, logDetailKey, logEventName, selectLog, setHideHttp };\n})();';

const els = new Map();
function makeEl(tag = 'div') {
  return {
    tagName: tag.toUpperCase(), innerHTML: '', textContent: '', value: '', disabled: false, checked: false, hidden: false, className: '',
    dataset: {}, style: {}, classList: { toggle() {}, add() {}, remove() {} },
    focus() {}, click() {}, appendChild() {}, setAttribute() {}, removeAttribute() {}, addEventListener() {}, removeEventListener() {},
    setSelectionRange() {}, querySelector() { return null; }, querySelectorAll() { return []; }, dispatchEvent() { return true; },
  };
}
function getEl(key) { if (!els.has(key)) els.set(key, makeEl()); return els.get(key); }
function decodeAttr(v) {
  return v.replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
}

const content = makeEl('div');
const logList = { tagName: 'DIV', className: 'log-list', id: 'log-list', dataset: {}, scrollTop: 0, closest() { return null; } };
content._html = '';
Object.defineProperty(content, 'innerHTML', {
  get() { return this._html; },
  set(v) { this._html = String(v); logList.scrollTop = 0; },
});
content.contains = (node) => !!(node && node.__inContent);
content.querySelectorAll = (sel) => sel === '.log-list' ? [logList] : [];

let nextSnap = { runs: [], projects: [], plugins: [], rounds: [], logs: [], goals: [], approvals: [], workflows: [], buildSources: [], pluginConfigs: [], pluginCalls: [], builtinBundles: [] };
const doc = {
  title: '', hidden: false, documentElement: { dataset: {}, lang: '' }, body: makeEl('body'),
  querySelector: (sel) => sel === '#content' ? content : getEl('sel:' + sel),
  querySelectorAll: () => [],
  createElement: (tag) => makeEl(tag),
  getElementById: (id) => getEl('id:' + id),
  addEventListener: () => {}, removeEventListener: () => {},
};
const store = {};
const sandbox = {
  console, URLSearchParams, setTimeout, clearTimeout, setInterval: () => 1, clearInterval: () => {},
  document: doc, navigator: { language: 'en' },
  location: { hash: '', pathname: '/', href: 'http://localhost/' },
  history: { replaceState() {} },
  localStorage: { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); }, removeItem: (k) => { delete store[k]; } },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  alert: () => {}, Event: function (type, init) { return Object.assign({ type }, init); },
  fetch: async (url) => {
    const u = String(url);
    const data = u === '/v1/workbench/snapshot' ? nextSnap : (u === '/v1/workbench/me' ? { ok: true, csrf: 'csrf', localNoAuth: false } : { ok: true, csrf: 'csrf' });
    return { ok: true, status: 200, json: async () => data };
  },
};
sandbox.addEventListener = () => {};
sandbox.removeEventListener = () => {};
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(code, sandbox, { filename: 'workbench.js' });

function rowKeys(html) {
  const out = [];
  const re = /data-log-key="([^"]+)"/g;
  let m;
  while ((m = re.exec(html))) out.push(decodeAttr(m[1]));
  return out;
}
function selectedRowKey(html) {
  const m = /data-log-key="([^"]+)" role="option" aria-selected="true"/.exec(html);
  return m ? decodeAttr(m[1]) : '';
}

(async () => {
  await new Promise((r) => setTimeout(r, 30));
  const wb = sandbox.__wb;
  assert.ok(wb, 'workbench test exports missing');
  const x300 = 'x'.repeat(300);
  // 真实 lg（工作台 logs）事件：服务器按时间正序返回，ts 是 "HH:MM:SS.mmm"（无日期）；
  // 最新在上按数组逆序实现（不能按日内时间排序，见下方跨午夜用例）。
  // 注：goals.recovered / runs.recovered / registry.* 等启动 slog 事件不会进入工作台 logs，
  // 它们的解释只作为词典单测，不作为真实展示断言。
  const LOGS = [
    { ts: '09:00:00.000', level: 'info', name: 'app.started', fields: { addr: '127.0.0.1:7788', version: 'v2.7.11-alpha' } },
    { ts: '09:00:00.100', level: 'info', name: 'admin.token', fields: { path: '/data/admin.token' } },
    { ts: '09:00:00.200', level: 'info', name: 'plugin.uninstalled', fields: { id: 'p2' } },
    { ts: '09:00:00.300', level: 'info', name: 'http.request', fields: { method: 'GET', path: '/v1/workbench/snapshot', ms: 2 } },
    { ts: '09:00:00.400', level: 'error', name: 'host.ready.failed', fields: { error: x300 } },
    { ts: '09:00:00.500', level: 'error', name: 'plugin.install.failed', fields: { error: 'bad zip' } },
    { ts: '09:00:00.600', level: 'info', name: 'plugin.installed', fields: { id: 'p1', name: 'demo', version: '1.0.0' } },
    { ts: '09:00:00.700', level: 'info', name: 'http.request', fields: { method: 'POST', path: '/v1/plugins/install', ms: 12 } },
    { ts: '09:00:00.800', level: 'info', name: 'plugin.purged', fields: { id: 'p2' } },
    { ts: '09:00:00.900', level: 'info', name: 'round.journal.append_failed', fields: { runId: 'run-1', error: 'disk full' } },
    { ts: '09:00:01.000', level: 'info', name: 'plugin.call', fields: { caller: 'a', target: 'b', tool: 'T', depth: 2 } },
    { ts: '09:00:01.100', level: 'info', name: 'plugin.ui.project_runtime.start_failed', fields: { projectId: 'p1', error: 'no runtime' } },
    { ts: '09:00:01.200', level: 'info', name: 'custom.event', fields: { foo: 'bar', n: 7 } },
    { ts: '09:00:01.300', level: 'info', name: 'bus.publish', fields: { caller: 'c', topic: 'topic-a' } },
  ];
  const projects = [{ id: 'p1', name: 'ProjOne' }];
  function keyFor(pred, list = LOGS) {
    const l = list.find(pred);
    assert.ok(l, 'log fixture missing');
    return wb.logDetailKey(l);
  }
  const appKey = keyFor((l) => l.name === 'app.started');
  const hostKey = keyFor((l) => l.name === 'host.ready.failed');
  const httpKey = keyFor((l) => l.name === 'http.request');
  const busKey = keyFor((l) => l.name === 'bus.publish');
  const installFailedKey = keyFor((l) => l.name === 'plugin.install.failed');

  wb.state.me = { csrf: 'csrf', localNoAuth: false };
  wb.state.snap = { logs: LOGS, projects };
  wb.state.view = 'logs';
  wb.state.logSelected = '';
  wb.state.logHideHttp = true;
  wb.state.logQuery = '';
  wb.state.logLevel = '';
  wb.state.logProject = '';
  wb.state.lang = 'en';
  wb.render();

  // 1. 双栏结构、默认隐藏 http.request、最新在上、默认选中最新可见条目、当前/总数。
  let html = content.innerHTML;
  assert.ok(html.includes('class="logs-split"'), 'logs must render a split layout');
  assert.ok(html.includes('id="log-list"') && html.includes('id="log-detail"'), 'logs need list and detail panels');
  assert.ok(html.includes('id="log-hide-http"') && /id="log-hide-http"[^>]*checked/.test(html), 'hide HTTP requests must default on');
  assert.ok(html.includes('12 / 14 events'), 'count must show visible / total events, got: ' + (html.match(/\d+ \/ \d+ events/) || [''])[0]);
  let keys = rowKeys(html);
  assert.strictEqual(keys.length, 12, 'the two http.request entries must be hidden by default');
  assert.strictEqual(keys[0], busKey, 'newest visible entry must be first');
  assert.strictEqual(selectedRowKey(html), busKey, 'newest visible entry must be selected by default');
  assert.strictEqual(wb.state.logSelected, busKey);
  assert.ok(!html.includes('log-row-event mono">http.request<'), 'http.request rows must be hidden by default');
  assert.ok(html.includes('Event detail') && html.includes('Bus publish') && html.includes('topic-a'), 'detail must explain the selected event with fields');
  assert.ok(html.includes('Raw JSON') && html.includes('data-detail-key="' + busKey + '"'), 'raw JSON must stay available and keyed for re-render preservation');

  // 2. 解释词典：字段参与解释，未知事件回退原始名 + 字段摘要。
  const httpLog = LOGS.find((l) => l.name === 'http.request');
  const httpEx = wb.logExplanation(httpLog);
  assert.strictEqual(httpEx.title, 'HTTP request');
  assert.ok(httpEx.detail.includes('GET /v1/workbench/snapshot') && httpEx.detail.includes('2 ms'), 'http.request explanation uses the real method/path/ms fields: ' + httpEx.detail);
  const assetToken = '0123456789abcdef0123456789abcdef0123456789abcdef';
  const assetLog = { name: 'http.request', fields: { method: 'GET', path: '/ui/demo/assets/' + assetToken + '/index.html', ms: 7 } };
  const assetEx = wb.logExplanation(assetLog);
  assert.ok(assetEx.detail.includes('/ui/demo/assets/<redacted>/index.html'), 'asset token is redacted in the explanation: ' + assetEx.detail);
  assert.ok(!assetEx.detail.includes(assetToken), 'asset token must not appear in the explanation');

  // 启动 slog 事件（不会进入工作台 logs 流）仍保留解释词典，这里只做词典单测。
  const goalsZero = { name: 'goals.recovered', fields: { count: 0, blocked: 0, roundsClosed: 0 } };
  assert.strictEqual(wb.logExplanation(goalsZero).title, 'Goal recovery check');
  assert.ok(wb.logExplanation(goalsZero).detail.includes('no goals needed recovery'));
  wb.state.lang = 'zh';
  const zhGoals = wb.logExplanation(goalsZero);
  assert.strictEqual(zhGoals.title, '目标恢复检查');
  assert.strictEqual(zhGoals.detail, '启动检查：没有需要恢复的目标。');
  const someGoals = wb.logExplanation({ name: 'goals.recovered', fields: { count: 2, blocked: 1, roundsClosed: 3 } });
  assert.ok(someGoals.detail.includes('恢复 2 个目标') && someGoals.detail.includes('阻塞 1 个') && someGoals.detail.includes('自动关闭 3 个 round'), 'recovered goal counts: ' + someGoals.detail);
  const appZh = wb.logExplanation(LOGS[0]);
  assert.strictEqual(appZh.title, '宿主已启动');
  assert.ok(appZh.detail.includes('127.0.0.1:7788') && appZh.detail.includes('v2.7.11-alpha'), 'app.started explanation includes addr/version');
  wb.state.lang = 'en';

  const explained = [
    ['runs.recovered', { count: 3 }, 'Recovered unfinished runs', '3'],
    ['registry opened', { root: '/data', installed: 2 }, 'Plugin registry opened', '2'],
    ['registry.recovered', { root: '/data', recovered: 1, skipped: 1 }, 'Plugin registry rebuilt', '1 plugin(s) recovered'],
    ['registry.recovery.skipped', { path: '/p', reason: 'bad' }, 'Registry recovery skipped an entry', '/p'],
    ['datadir.permissions.repaired', { root: '/data' }, 'Data directory permissions repaired', '/data'],
    ['goals.recovery.issue', { detail: 'goal g1 broken' }, 'Goal recovery issue', 'goal g1 broken'],
    ['host.ready.failed', { error: 'boom' }, 'Host readiness failed', 'boom'],
    ['http.panic', { method: 'GET', path: '/v1/x' }, 'HTTP handler panic', '/v1/x'],
    ['admin.token', { path: '/data/admin.token' }, 'Admin token file', '/data/admin.token'],
    ['plugin.installed', { id: 'p1', name: 'demo', version: '1.0.0' }, 'Plugin installed', 'demo'],
    ['plugin.install.failed', { error: 'bad zip' }, 'Plugin installation failed', 'bad zip'],
    ['plugin.uninstalled', { id: 'p1' }, 'Plugin uninstalled', 'p1'],
    ['plugin.uninstall.failed', { id: 'p1', error: 'boom' }, 'Plugin uninstall failed', 'p1'],
    ['plugin.activate.failed', { error: 'boom' }, 'Plugin activation failed', 'boom'],
    ['plugin.deactivate.failed', { error: 'boom' }, 'Plugin deactivation failed', 'boom'],
    ['plugin.purged', { id: 'p1' }, 'Plugin purged', 'p1'],
    ['plugin.purge.failed', { id: 'p1', error: 'boom' }, 'Plugin purge failed', 'boom'],
    ['plugin.reopen.failed', { plugin: 'demo', error: 'boom' }, 'Plugin reopen failed', 'demo'],
    ['plugin.call', { caller: 'a', target: 'b', tool: 'T', depth: 2 }, 'Plugin call', 'b.T'],
    ['plugin.call.denied', { caller: 'a', target: 'b', tool: 'T', error: 'denied' }, 'Plugin call denied', 'denied'],
    ['plugin.call.error', { caller: 'a', target: 'b', tool: 'T', error: 'boom' }, 'Plugin call failed', 'boom'],
    ['plugin.call_record.failed', { callId: 'c1', error: 'boom' }, 'Plugin call record failed', 'c1'],
    ['plugin.standalone_call', { plugin: 'demo', tool: 'T', status: 'ok', durationMs: 5 }, 'Standalone plugin call', 'demo.T'],
    ['plugin.idle.reclaimed', { plugins: ['a', 'b'] }, 'Idle plugin reclaimed', 'a, b'],
    ['plugin.ui.project_runtime.start_failed', { projectId: 'p1', error: 'boom' }, 'Plugin UI project runtime failed to start', 'p1'],
    ['bus.publish', { caller: 'c', topic: 't' }, 'Bus publish', 't'],
    ['bus.publish.denied', { caller: 'c', topic: 't', error: 'denied' }, 'Bus publish denied', 'denied'],
    ['bus.publish.error', { caller: 'c', topic: 't', error: 'boom' }, 'Bus publish failed', 'boom'],
    ['bus.publish.delivery.failed', { subscriber: 's', topic: 't', error: 'boom' }, 'Bus delivery failed', 's'],
    ['bus.subscribe', { caller: 'c', topic: 't' }, 'Bus subscribe', 't'],
    ['bus.subscribe.denied', { caller: 'c', topic: 't', reason: 'no' }, 'Bus subscribe denied', 'no'],
    ['runs.cache.cleanup.failed', { error: 'boom' }, 'Run cache cleanup failed', 'boom'],
    ['round.journal.append_failed', { runId: 'run-1', error: 'boom' }, 'Round journal append failed', 'run-1'],
    ['round.journal.error_record_failed', { runId: 'run-1', error: 'boom' }, 'Round journal error record failed', 'run-1'],
    ['capability.denied', { plugin: 'p', cap: 'fs.read', error: 'boom' }, 'Capability denied', 'fs.read'],
    ['capability.call', { plugin: 'p', cap: 'fs.read', path: '/x' }, 'Capability call', '/x'],
  ];
  for (const [name, fields, title, part] of explained) {
    const ex = wb.logExplanation({ name, fields });
    assert.strictEqual(ex.known, true, name + ' should be in the explanation dictionary');
    assert.strictEqual(ex.title, title, name + ' title');
    assert.ok(ex.detail.includes(part), name + ' detail should include ' + part + ', got: ' + ex.detail);
  }
  const unkEn = wb.logExplanation({ name: 'custom.event', fields: { foo: 'bar', n: 7 } });
  assert.strictEqual(unkEn.known, false);
  assert.strictEqual(unkEn.title, 'custom.event', 'unknown event keeps its raw name');
  assert.ok(unkEn.detail.includes('foo=bar') && unkEn.detail.includes('n=7'), 'unknown event fallback includes fields: ' + unkEn.detail);
  wb.state.lang = 'zh';
  const unkZh = wb.logExplanation({ name: 'custom.event', fields: { foo: 'bar' } });
  assert.ok(unkZh.detail.includes('暂无这条事件的内置解释') && unkZh.detail.includes('foo=bar'), 'zh unknown fallback: ' + unkZh.detail);
  wb.state.lang = 'en';
  const fam = wb.logExplanation({ name: 'bus.future.event', fields: { topic: 'x' } });
  assert.strictEqual(fam.known, true);
  assert.strictEqual(fam.title, 'Bus event');
  assert.ok(fam.detail.includes('topic=x'), 'family fallback still shows fields');

  // 3. 打开“隐藏 HTTP 请求”开关后 http.request 出现，选中保持不变；再用 onchange 关闭。
  wb.setHideHttp(false);
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html).length, 14, 'all entries visible when hide-http is off');
  assert.ok(html.includes('14 / 14 events'));
  assert.strictEqual(selectedRowKey(html), busKey, 'selection kept when toggling hide-http');
  assert.ok(rowKeys(html).includes(httpKey), 'http row visible when toggle is off');
  const hideEl = els.get('sel:#log-hide-http');
  assert.ok(hideEl && typeof hideEl.onchange === 'function', 'hide-http onchange handler must be bound');
  hideEl.checked = true;
  hideEl.onchange();
  assert.strictEqual(wb.state.logHideHttp, true);
  assert.strictEqual(rowKeys(content.innerHTML).length, 12, 'onchange handler hides http.request again');

  // 4. 选中状态、详情字段/原始 JSON、长字段可滚动。
  wb.selectLog(appKey);
  html = content.innerHTML;
  assert.strictEqual(wb.state.logSelected, appKey);
  assert.strictEqual(selectedRowKey(html), appKey, 'clicked row is marked selected');
  assert.ok(html.includes('<strong class="log-detail-title">Host started</strong>'), 'detail shows the friendly title');
  assert.ok(html.includes('<details data-detail-key="' + appKey + '">') && html.includes('<summary>Raw JSON</summary>'), 'raw JSON remains folded and keyed');
  assert.ok(html.includes('&quot;name&quot;: &quot;app.started&quot;'), 'raw JSON keeps the original event');
  wb.selectLog(hostKey);
  html = content.innerHTML;
  assert.ok(html.includes('Host readiness failed') && html.includes('log-long-value'), 'long field values render in a scrollable pre');
  assert.ok(html.includes(x300), 'full long field value stays available in the detail panel');
  assert.ok(html.includes('log-field-key'), 'rows keep inline field summaries');

  // 5. 自动刷新/SSE 重绘保持选中；选中条目消失时回到最新可见条目。
  wb.selectLog(appKey);
  const purgedLog = { ts: '09:00:02.000', level: 'info', name: 'plugin.purged', fields: { id: 'p3' } };
  const logs2 = LOGS.concat([purgedLog]);
  const purgedKey = wb.logDetailKey(purgedLog);
  wb.state.snap = { logs: logs2, projects };
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(wb.state.logSelected, appKey, 'auto refresh must keep the selected event key');
  assert.strictEqual(selectedRowKey(html), appKey, 'selected row stays selected after re-render');
  assert.ok(rowKeys(html).includes(purgedKey), 'new events appear after re-render');
  assert.ok(html.includes('13 / 15 events'), 'count updates after refresh');
  wb.state.logSelected = httpKey;
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(wb.state.logSelected, purgedKey, 'hidden selection falls back to the newest visible entry');
  assert.strictEqual(selectedRowKey(html), purgedKey);

  // 6. 级别、项目、搜索筛选保留；搜索覆盖人话解释（当前语言）。
  wb.state.logLevel = 'error';
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html).length, 2, 'level filter keeps only error entries');
  assert.ok(html.includes('2 / 15 events'));
  assert.strictEqual(selectedRowKey(html), installFailedKey, 'level filter selects the newest matching entry');
  wb.state.logLevel = '';
  wb.state.logProject = 'p1';
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html).length, 2, 'project filter matches project id/name in event JSON');
  assert.ok(html.includes('2 / 15 events'));
  wb.state.logProject = '';
  wb.state.lang = 'zh';
  wb.state.logQuery = '正在监听';
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html).length, 1, 'search matches the localized explanation');
  assert.ok(html.includes('1 / 15 条事件'), 'count follows the page language');
  assert.ok(html.includes('<strong class="log-detail-title">宿主已启动</strong>'));
  assert.ok(html.includes('127.0.0.1:7788'), 'detail exposes fields for the selected log');
  wb.state.logQuery = '';
  wb.state.logLevel = '';
  wb.state.logProject = '';
  wb.state.lang = 'en';

  // 7. 展示层脱敏：http.request path 中 /ui/<name>/assets/<asset-token>/ 的 token 不出现在 Logs 页面
  // （列表字段摘要、详情字段与原始 JSON 均脱敏；内部 key 仍基于原事件）。
  wb.state.logSelected = '';
  wb.state.logHideHttp = false;
  wb.state.snap = { logs: [assetLog], projects: [] };
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html).length, 1);
  assert.strictEqual(rowKeys(html)[0], wb.logDetailKey(assetLog), 'asset event row is keyed by the original event');
  assert.ok(html.includes('/ui/demo/assets/&lt;redacted&gt;/index.html'), 'redacted asset path is shown in the Logs UI');
  assert.ok(!html.includes(assetToken), 'asset token must never be rendered in the Logs page');
  assert.ok(html.includes('&quot;path&quot;: &quot;/ui/demo/assets/&lt;redacted&gt;/index.html&quot;'), 'raw JSON also shows the redacted path');
  assert.strictEqual(assetLog.fields.path, '/ui/demo/assets/' + assetToken + '/index.html', 'original snapshot log object is not mutated');

  // 7b. review P2-4：脱敏扩展到所有事件与递归字符串字段（http.panic 的 path/error/nested/list），
  // 解释、列表摘要、详情字段、原始 JSON 全部脱敏；搜索仍匹配原始 snapshot 值。
  const panicToken = 'feedfacefeedfacefeedfacefeedfacefeedfacefeedface';
  const panicLog = {
    ts: '09:00:03.000', level: 'error', name: 'http.panic',
    fields: {
      method: 'GET',
      path: '/ui/demo/assets/' + panicToken + '/index.html?x=1',
      error: 'GET /ui/demo/assets/' + panicToken + '/app.js failed',
      nested: { url: '/ui/demo/assets/' + panicToken + '/nested.js' },
      list: ['/ui/demo/assets/' + panicToken + '/a.css'],
    },
  };
  const panicBefore = JSON.stringify(panicLog);
  const panicEx = wb.logExplanation(panicLog);
  assert.strictEqual(panicEx.title, 'HTTP handler panic');
  assert.ok(panicEx.detail.includes('/ui/demo/assets/<redacted>/index.html'), 'http.panic explanation redacts the asset token: ' + panicEx.detail);
  assert.ok(!panicEx.detail.includes(panicToken), 'http.panic explanation must not contain the asset token');
  wb.state.logQuery = '';
  wb.state.logHideHttp = false;
  wb.state.logSelected = '';
  wb.state.snap = { logs: [panicLog], projects: [] };
  wb.render();
  html = content.innerHTML;
  assert.ok(!html.includes(panicToken), 'asset token must not be rendered for http.panic (explanation/fields/raw JSON)');
  assert.ok(html.includes('/ui/demo/assets/&lt;redacted&gt;/index.html'));
  assert.ok(html.includes('/ui/demo/assets/&lt;redacted&gt;/app.js'), 'string fields are redacted in details/raw JSON');
  assert.ok(html.includes('/ui/demo/assets/&lt;redacted&gt;/nested.js'), 'nested object strings are redacted');
  assert.ok(html.includes('/ui/demo/assets/&lt;redacted&gt;/a.css'), 'array element strings are redacted');
  assert.strictEqual(JSON.stringify(panicLog), panicBefore, 'original snapshot log object is never mutated');
  // 搜索仍用原始快照（可以按 asset token 找到事件），但展示仍然脱敏。
  wb.state.logQuery = panicToken;
  wb.state.logSelected = '';
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html).length, 1, 'search still matches the original token in the snapshot');
  assert.ok(html.includes('value="' + panicToken + '"'), 'search input keeps the typed query');
  const displayOnly = html.replace(/<input id="log-search"[^>]*>/, '');
  assert.ok(!displayOnly.includes(panicToken), 'search result display still redacts the asset token');
  wb.state.logQuery = '';

  // 7c. review P2-5：.log-list scrollTop 在刷新与选择日志后保持（harness 模拟 DOM 重建时滚动归零）。
  wb.state.logHideHttp = false;
  wb.state.logSelected = '';
  wb.state.snap = { logs: LOGS, projects };
  wb.render();
  logList.scrollTop = 120;
  wb.render();
  assert.strictEqual(logList.scrollTop, 120, '.log-list scrollTop must survive a refresh re-render');
  wb.selectLog(appKey);
  assert.strictEqual(logList.scrollTop, 120, '.log-list scrollTop must survive selecting a log');
  wb.state.snap = { logs: LOGS, projects };
  wb.render();
  assert.strictEqual(logList.scrollTop, 120, '.log-list scrollTop must survive repeated auto-refresh');

  // 7d. review P2-5：恶意字段/事件名在列表、详情与原始 JSON 中均转义，不能注入标签。
  const evilLog = {
    ts: '09:00:03.000', level: 'info', name: 'evil.<img src=x onerror=alert(1)>',
    fields: {
      msg: '<img src=x onerror="alert(1)">',
      html: '<script>alert(2)</script>',
      nested: { x: '<b onmouseover=alert(3)>' },
    },
  };
  wb.state.logHideHttp = true;
  wb.state.logSelected = '';
  wb.state.snap = { logs: [evilLog], projects: [] };
  wb.render();
  html = content.innerHTML;
  assert.ok(!/<img\b/i.test(html), 'no raw <img> tag from malicious event name/fields');
  assert.ok(!/<script\b/i.test(html), 'no raw <script> tag from malicious fields');
  assert.ok(!/<b\s+onmouseover/i.test(html), 'no raw nested tag from malicious fields');
  assert.ok(html.includes('&lt;img src=x onerror=&quot;alert(1)&quot;&gt;'), 'malicious value escaped in row/detail/raw JSON');
  assert.ok(html.includes('&lt;script&gt;alert(2)&lt;/script&gt;'), 'malicious script value escaped');
  assert.ok(html.includes('&lt;b onmouseover=alert(3)&gt;'), 'nested malicious value escaped');
  assert.ok(html.includes('evil.&lt;img'), 'malicious event name escaped');

  // 8. 跨午夜排序：按后端数组逆序（最新在上），不比较 ts 的日内时间。
  const midnightLogs = [
    { ts: '23:59:59.999', level: 'info', name: 'app.started', fields: { addr: '127.0.0.1:7788', version: 'v2.7.11-alpha' } },
    { ts: '00:00:00.001', level: 'info', name: 'bus.publish', fields: { caller: 'c', topic: 'after-midnight' } },
  ];
  const ordered = wb.logSortNewestFirst(midnightLogs);
  assert.strictEqual(ordered[0].name, 'bus.publish', 'after-midnight event is newer because it appears later in the chronological array');
  wb.state.logHideHttp = true;
  wb.state.logSelected = '';
  wb.state.snap = { logs: midnightLogs, projects: [] };
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowKeys(html)[0], wb.logDetailKey(midnightLogs[1]), 'cross-midnight newest row comes first');
  assert.strictEqual(selectedRowKey(html), wb.logDetailKey(midnightLogs[1]), 'cross-midnight newest row is selected by default');
  assert.ok(html.includes('after-midnight'));

  // 9. Build 页仍复用日志详情折叠（不受 Logs 双栏改动影响）。
  const buildLog = { ts: '09:00:00.000', level: 'info', name: 'build.done', fields: { a: 1 } };
  assert.ok(wb.renderBuild({ buildSources: [], logs: [buildLog] }).includes('data-detail-key="' + wb.logDetailKey(buildLog) + '"'));

  console.log('WORKBENCH_LOGS_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

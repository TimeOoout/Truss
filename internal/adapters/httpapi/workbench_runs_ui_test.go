// 本文件（workbench_runs_ui_test.go）：0117 Workflow runs 页面性能修复的 JS 行为测试——
// 200 条摘要仅渲染前 50 行、不预渲染完整详情/原始 JSON；展开或 state.openRun 时按需请求
// GET /v1/runs/<id> 并缓存 state.runDetails；Load more 每次 +50；50 条外的 openRun 仍可见并打开；
// 摘要签名不变时 SSE/poll 跳过整页重绘只更新信号；签名变化才重绘并失效缓存、保持展开/滚动；
// 详情 loading/error + 重试；缓存缺失的已展开行在重绘后自动重新加载。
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

func TestWorkbenchRunsJSLazyDetailPagingAndSkipRender(t *testing.T) {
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
	harness := strings.ReplaceAll(workbenchRunsJSHarness, "__WORKBENCH_JS_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("workbench runs JS behavior test failed: %v\n%s", runErr, string(out))
	}
	if !strings.Contains(string(out), "WORKBENCH_RUNS_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

const workbenchRunsJSHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const rawJs = fs.readFileSync(__WORKBENCH_JS_PATH__, 'utf8');
const trimmed = rawJs.trimEnd();
assert.ok(trimmed.endsWith('})();'), 'workbench.js must end with IIFE close');
const inner = trimmed.slice(0, trimmed.length - '})();'.length);
const code = inner + '\nglobalThis.__wb = { state, render, renderSignals, pollRefresh, renderRuns, renderOverview, ensureRunDetail, retryRunDetail, loadMoreRuns, runSummarySignature, runListSignature };\n})();';

const els = new Map();
function makeEl(tag = 'div') {
  return {
    tagName: tag.toUpperCase(), innerHTML: '', textContent: '', value: '', disabled: false, checked: false, hidden: false, className: '',
    dataset: {}, style: {}, classList: { toggle() {}, add() {}, remove() {} },
    focus() {}, click() {}, appendChild() {}, setAttribute() {}, removeAttribute() {}, addEventListener() {}, removeEventListener() {},
    setSelectionRange() {}, querySelector() { return null; }, querySelectorAll() { return []; }, dispatchEvent() { return true; },
    contains() { return false; },
  };
}
function getEl(key) { if (!els.has(key)) els.set(key, makeEl()); return els.get(key); }
function decodeAttr(v) {
  return v.replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
}

const tableWrap = { tagName: 'DIV', className: 'table-wrap', id: '', dataset: {}, scrollTop: 0, closest() { return null; } };
const content = makeEl('div');
content.setCount = 0;
content._html = '';
content._details = [];
content._runDetails = [];
content._buttons = [];

function parseDetails(html) {
  const arr = [];
  const re = /<details\b([^>]*)>/g;
  let m;
  while ((m = re.exec(html))) {
    const attrs = m[1];
    const km = /data-detail-key="([^"]*)"/.exec(attrs);
    const rm = /data-run-detail="([^"]*)"/.exec(attrs);
    const d = {
      dataset: {},
      open: /(^|\s)open(\s|$)/.test(attrs),
      ontoggle: null,
      hasAttribute(name) { return name === 'open' && this.open; },
      querySelector() { return null; },
      querySelectorAll() { return []; },
    };
    if (km) d.dataset.detailKey = decodeAttr(km[1]);
    if (rm) d.dataset.runDetail = decodeAttr(rm[1]);
    arr.push(d);
  }
  return arr;
}
function parseButtons(html) {
  const arr = [];
  const re = /<button\b([^>]*)>/g;
  let m;
  while ((m = re.exec(html))) {
    const attrs = m[1];
    const act = /data-action="([^"]*)"/.exec(attrs);
    if (!act) continue;
    const btn = { dataset: { action: decodeAttr(act[1]) }, onclick: null, disabled: false, textContent: '' };
    const runM = /data-run="([^"]*)"/.exec(attrs);
    if (runM) btn.dataset.run = decodeAttr(runM[1]);
    arr.push(btn);
  }
  return arr;
}

Object.defineProperty(content, 'innerHTML', {
  get() { return this._html; },
  set(v) {
    this._html = String(v);
    this.setCount++;
    tableWrap.scrollTop = 0;
    this._details = parseDetails(this._html);
    this._runDetails = this._details.filter((d) => d.dataset.runDetail);
    this._buttons = parseButtons(this._html);
  },
});
content.querySelectorAll = (sel) => {
  if (sel === 'details[data-detail-key]') return content._details;
  if (sel === 'details[data-run-detail]') return content._runDetails;
  if (sel === '.pre, .table-wrap') return [tableWrap];
  if (sel === '.log-list') return [];
  return [];
};
content.contains = (node) => !!(node && node.__inContent);

const esInstances = [];
function FakeEventSource(url) {
  this.url = url; this.listeners = {}; this.closed = false; this.onopen = null; this.onerror = null;
  esInstances.push(this);
}
FakeEventSource.prototype.addEventListener = function (type, fn) {
  (this.listeners[type] = this.listeners[type] || []).push(fn);
};
FakeEventSource.prototype.close = function () { this.closed = true; };

const BASE = new Date('2026-12-27T00:00:00Z').getTime();
const RUN_TOTAL = 200;
function makeSummary(i) {
  const id = 'run-' + String(i).padStart(3, '0');
  const active = i === 2;
  const partial = i === 3;
  const failed = i === 4;
  const startedAt = new Date(BASE + (RUN_TOTAL - i) * 1000).toISOString();
  return {
    runId: id, roundId: 'round-' + id, projectRoot: '/proj/' + ((i % 3) + 1),
    status: active ? 'running' : partial ? 'succeeded_with_skips' : failed ? 'failed' : 'succeeded',
    startedAt,
    finishedAt: active ? undefined : new Date(BASE + (RUN_TOTAL - i) * 1000 + 500).toISOString(),
    error: failed ? 'boom' : undefined,
  };
}
function makeFull(summary) {
  const rec = Object.assign({}, summary);
  rec.inputs = { run: summary.runId };
  rec.result = {
    runDir: '/run/' + summary.runId,
    steps: [
      { id: 'build', status: 'ok', durationMs: 3, output: { value: 'out-' + summary.runId } },
      { id: 'verify', status: 'ok', durationMs: 4, output: { ok: true } },
    ],
  };
  return rec;
}
const RUNS = [];
const runRecords = {};
for (let i = 1; i <= RUN_TOTAL; i++) {
  const s = makeSummary(i);
  RUNS.push(s);
  runRecords[s.runId] = makeFull(s);
}
const runFetchCalls = [];
const runFailures = {};

let nextSnap = {
  version: 'v1', dataDir: '/data', runs: RUNS, projects: [], plugins: [], rounds: [], logs: [], goals: [], approvals: [],
  workflows: [], buildSources: [], pluginConfigs: [], pluginCalls: [], builtinBundles: [],
};
const doc = {
  title: '', hidden: false, documentElement: { dataset: {}, lang: '' }, body: makeEl('body'),
  querySelector: (sel) => sel === '#content' ? content : getEl('sel:' + sel),
  querySelectorAll: (sel) => {
    if (sel === 'details[data-run-detail]') return content._runDetails;
    if (sel === 'details[data-detail-key]') return content._details;
    const m = /^\[data-action=([^\]]+)\]$/.exec(sel);
    if (m) return content._buttons.filter((b) => b.dataset.action === m[1]);
    return [];
  },
  createElement: (tag) => makeEl(tag),
  addEventListener: () => {}, removeEventListener: () => {},
};
const store = {};
const sandbox = {
  console, URLSearchParams, setTimeout: (fn, ms) => (Number(ms) >= 4000 ? 0 : setTimeout(fn, ms)), clearTimeout,
  setInterval: () => 1, clearInterval: () => {},
  document: doc, navigator: { language: 'en' },
  location: { hash: '', pathname: '/', href: 'http://localhost/' },
  history: { replaceState() {} },
  localStorage: { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); }, removeItem: (k) => { delete store[k]; } },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  alert: () => {}, confirm: () => true,
  Event: function (type, init) { return Object.assign({ type }, init); },
  EventSource: FakeEventSource,
  fetch: async (url) => {
    const u = String(url);
    let data, status = 200;
    if (u === '/v1/workbench/me') data = { ok: true, csrf: 'csrf', localNoAuth: false };
    else if (u === '/v1/workbench/snapshot') data = nextSnap;
    else if (u.indexOf('/v1/runs/') === 0) {
      const id = decodeURIComponent(u.slice('/v1/runs/'.length));
      runFetchCalls.push(id);
      if (runFailures[id] > 0) { runFailures[id]--; status = 500; data = { error: 'boom-' + id }; }
      else if (!Object.prototype.hasOwnProperty.call(runRecords, id)) { status = 404; data = { error: 'missing-' + id }; }
      else data = { run: runRecords[id] };
    } else data = { ok: true, csrf: 'csrf' };
    return { ok: status >= 200 && status < 300, status, json: async () => data };
  },
};
sandbox.addEventListener = () => {};
sandbox.removeEventListener = () => {};
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(code, sandbox, { filename: 'workbench.js' });

function rowCount(html) {
  return (html.match(/<details data-run-detail="/g) || []).length;
}
function detailByKey(key) {
  return content._details.find((d) => d.dataset.detailKey === key) || null;
}
function buttonByAction(action, run) {
  return content._buttons.find((b) => b.dataset.action === action && (run === undefined || b.dataset.run === run)) || null;
}
function wait(ms) { return new Promise((r) => setTimeout(r, ms || 20)); }

(async () => {
  await wait(30);
  const wb = sandbox.__wb;
  assert.ok(wb, 'workbench test exports missing');
  wb.state.me = { csrf: 'csrf', localNoAuth: false };
  wb.state.view = 'runs';
  wb.state.runLimit = 50;
  wb.state.runDetails = {};
  wb.state.runOpenIds = {};
  wb.state.runsRenderedSig = '';
  wb.state.snap = { version: 'v1', runs: RUNS };

  // 1. 200 条摘要只渲染前 50 行；初始只放 loading 占位，不预渲染详情/步骤输出/原始 JSON。
  wb.render();
  let html = content.innerHTML;
  assert.strictEqual(rowCount(html), 50, 'initial runs page renders only the first 50 summary rows');
  assert.ok(html.includes('data-detail-key="run:run-001"'));
  assert.ok(!html.includes('data-run-detail="run-051"'), 'rows beyond the first 50 are not rendered');
  assert.ok(html.includes('Showing 50 / 200 runs'), 'showing counter: ' + (html.match(/Showing[^<]*/) || [''])[0]);
  assert.ok(html.includes('data-action="load-more-runs"'), 'Load more button must be present');
  assert.ok(!html.includes('run-detail-body'), 'run detail body must not be pre-rendered');
  assert.ok(!html.includes('<summary>JSON</summary>'), 'raw JSON must not be pre-rendered');
  assert.ok(!html.includes('out-run-001'), 'step outputs must not be pre-rendered');
  assert.strictEqual((html.match(/run-detail-loading/g) || []).length, 50, 'every unloaded row shows a loading placeholder');
  assert.strictEqual(runFetchCalls.length, 0, 'initial render must not fetch any run detail');
  assert.ok(html.includes('badge warn') && html.includes('succeeded_with_skips'), 'active/partial runs keep warn badges');
  assert.ok(html.includes('data-action="cancel-run" data-run="run-002"'), 'active run keeps its cancel action');
  assert.ok(!html.includes('data-action="cancel-run" data-run="run-003"'), 'partial run must not be cancellable');

  // 2. Load more：每次 +50；全部显示后按钮消失。
  let loadMore = buttonByAction('load-more-runs');
  assert.ok(loadMore && typeof loadMore.onclick === 'function', 'Load more click handler bound');
  loadMore.onclick();
  html = content.innerHTML;
  assert.strictEqual(wb.state.runLimit, 100);
  assert.strictEqual(rowCount(html), 100);
  assert.ok(html.includes('Showing 100 / 200 runs'));
  loadMore = buttonByAction('load-more-runs');
  loadMore.onclick();
  assert.strictEqual(wb.state.runLimit, 150);
  loadMore = buttonByAction('load-more-runs');
  loadMore.onclick();
  html = content.innerHTML;
  assert.strictEqual(wb.state.runLimit, 200);
  assert.strictEqual(rowCount(html), 200);
  assert.ok(html.includes('Showing 200 / 200 runs'));
  assert.ok(!html.includes('data-action="load-more-runs"'), 'Load more disappears once every run is shown');
  wb.state.runLimit = 50;
  wb.render();
  assert.strictEqual(rowCount(content.innerHTML), 50);

  // 3. state.openRun 指向 50 条之外的 run：仍显示并打开，按需 fetch 完整记录后渲染详情与原始 JSON。
  wb.state.openRun = 'run-150';
  wb.render();
  html = content.innerHTML;
  assert.strictEqual(rowCount(html), 51, 'pinned open run outside the first 50 stays visible');
  assert.ok(html.includes('data-detail-key="run:run-150" open'), 'openRun row is rendered open');
  assert.ok(html.includes('Showing 51 / 200 runs'));
  assert.ok(runFetchCalls.includes('run-150'), 'state.openRun triggers GET /v1/runs/run-150');
  await wait();
  html = content.innerHTML;
  assert.strictEqual(wb.state.runDetails['run-150'].status, 'ready');
  assert.ok(html.includes('run-detail-body'), 'loaded full record is rendered');
  assert.ok(html.includes('out-run-150'), 'step output visible after lazy load');
  assert.ok(html.includes('<summary>JSON</summary>') && html.includes('data-detail-key="run:run-150:json"'), 'raw JSON renders only after load');
  assert.ok(html.includes('Showing 51 / 200 runs'), 'pinned run remains visible after the lazy reload');
  let open150 = detailByKey('run:run-150');
  assert.ok(open150 && open150.open, 'run-150 stays open after the lazy reload');

  // 收起并重绘回前 50 条。
  open150.open = false;
  open150.ontoggle();
  wb.render();
  assert.strictEqual(rowCount(content.innerHTML), 50, 'closing the pinned run returns to the 50-row page');

  // 4. 展开（toggle）按需加载：详情/步骤输出/原始 JSON 只在加载后出现，重绘保持展开。
  let row003 = content._runDetails.find((d) => d.dataset.runDetail === 'run-003');
  assert.ok(row003 && typeof row003.ontoggle === 'function', 'detail toggle handler bound');
  row003.open = true;
  row003.ontoggle();
  assert.ok(runFetchCalls.includes('run-003'), 'expanding a row fetches GET /v1/runs/run-003');
  await wait();
  html = content.innerHTML;
  assert.strictEqual(wb.state.runDetails['run-003'].status, 'ready');
  assert.ok(html.includes('out-run-003'), 'step output for run-003 rendered after expanding');
  assert.ok(html.includes('data-detail-key="run:run-003:json"'), 'raw JSON rendered after expanding');
  const open003 = detailByKey('run:run-003');
  assert.ok(open003 && open003.open, 'run-003 stays open after detail renders');

  // 5. 已打开行缺缓存：重绘后应再次触发加载。
  let row004 = content._runDetails.find((d) => d.dataset.runDetail === 'run-004');
  row004.open = true;
  row004.ontoggle();
  await wait();
  assert.strictEqual(wb.state.runDetails['run-004'].status, 'ready');
  delete wb.state.runDetails['run-004'];
  const fetches004Before = runFetchCalls.filter((id) => id === 'run-004').length;
  wb.render();
  await wait();
  assert.strictEqual(runFetchCalls.filter((id) => id === 'run-004').length, fetches004Before + 1, 'open row missing cache reloads after a re-render');
  assert.strictEqual(wb.state.runDetails['run-004'].status, 'ready');
  const open004 = detailByKey('run:run-004');
  assert.ok(open004 && open004.open, 'run-004 stays open after the missing-cache reload');

  // 6. 详情加载失败显示错误与重试；重试成功后渲染详情。
  runFailures['run-006'] = 1;
  let row006 = content._runDetails.find((d) => d.dataset.runDetail === 'run-006');
  row006.open = true;
  row006.ontoggle();
  await wait();
  html = content.innerHTML;
  assert.strictEqual(wb.state.runDetails['run-006'].status, 'error');
  assert.ok(html.includes('Failed to load run details: boom-run-006'), 'error details shown: ' + (html.match(/Failed to load run details:[^<]*/) || [''])[0]);
  let retryBtn = buttonByAction('retry-run-detail', 'run-006');
  assert.ok(retryBtn && typeof retryBtn.onclick === 'function', 'retry handler bound');
  retryBtn.onclick();
  await wait();
  html = content.innerHTML;
  assert.strictEqual(wb.state.runDetails['run-006'].status, 'ready');
  assert.ok(html.includes('out-run-006'), 'retry loads the full run detail');
  const open006 = detailByKey('run:run-006');
  assert.ok(open006 && open006.open, 'failed row stays open and loads after retry');

  // 7. runs 页 poll：摘要签名不变时跳过整页重绘，只更新信号；签名变化才重绘并保持展开/滚动。
  const setsBeforeSkip = content.setCount;
  els.get('sel:#stamp').textContent = 'STALE';
  nextSnap = Object.assign({}, nextSnap, { version: 'v2-signals', runs: nextSnap.runs.map((r) => Object.assign({}, r)) });
  await wb.pollRefresh();
  assert.strictEqual(content.setCount, setsBeforeSkip, 'poll with unchanged run summary must skip the full render');
  assert.ok(els.get('sel:#stamp').textContent !== 'STALE' && els.get('sel:#stamp').textContent.includes('Snapshot'), 'renderSignals still updates the snapshot timestamp');
  assert.strictEqual(els.get('sel:#version').textContent, 'Truss v2-signals', 'renderSignals consumes the new snapshot version');
  assert.strictEqual(wb.state.snap.version, 'v2-signals');
  assert.ok(detailByKey('run:run-003').open && detailByKey('run:run-003').open, 'open detail remains untouched on skipped render');

  tableWrap.scrollTop = 80;
  const setsBeforeChange = content.setCount;
  const changedRun3 = Object.assign({}, RUNS[2], {
    error: 'updated', finishedAt: new Date(BASE + (RUN_TOTAL - 3) * 1000 + 900).toISOString(),
  });
  const changedRuns = RUNS.map((r, idx) => idx === 2 ? changedRun3 : r);
  nextSnap = Object.assign({}, nextSnap, { version: 'v3-changed', runs: changedRuns });
  const fetches003Before = runFetchCalls.filter((id) => id === 'run-003').length;
  await wb.pollRefresh();
  assert.strictEqual(content.setCount, setsBeforeChange + 1, 'changed run summary triggers a full render');
  assert.strictEqual(els.get('sel:#version').textContent, 'Truss v3-changed');
  assert.strictEqual(tableWrap.scrollTop, 80, 'table scrollTop is preserved across a signature-change render');
  await wait();
  assert.strictEqual(runFetchCalls.filter((id) => id === 'run-003').length, fetches003Before + 1, 'open detail cache is invalidated and reloaded when its summary changes');
  assert.strictEqual(wb.state.runDetails['run-003'].status, 'ready');
  const open003b = detailByKey('run:run-003');
  assert.ok(open003b && open003b.open, 'open row stays open across signature-change render and lazy reload');
  assert.ok(content.innerHTML.includes('out-run-003'));

  // 8. runs 页 SSE：签名不变跳过整页重绘并更新信号；签名变化才重绘。
  const es = esInstances[0];
  assert.ok(es && es.listeners.snapshot && es.listeners.snapshot.length, 'SSE snapshot listener registered');
  const setsBeforeSse = content.setCount;
  els.get('sel:#stamp').textContent = 'STALE-SSE';
  const sseSame = Object.assign({}, nextSnap, { version: 'v4-sse-same', runs: nextSnap.runs.map((r) => Object.assign({}, r)) });
  es.listeners.snapshot[0]({ data: JSON.stringify(sseSame) });
  assert.strictEqual(content.setCount, setsBeforeSse, 'SSE with unchanged run summary must skip the full render');
  assert.ok(els.get('sel:#stamp').textContent !== 'STALE-SSE', 'SSE skip still updates the snapshot timestamp');
  assert.strictEqual(wb.state.snap.version, 'v4-sse-same');
  const sseChangedRuns = nextSnap.runs.map((r, idx) => idx === 1 ? Object.assign({}, r, { status: 'failed', error: 'sse-boom' }) : r);
  const sseChanged = Object.assign({}, nextSnap, { version: 'v5-sse-changed', runs: sseChangedRuns });
  es.listeners.snapshot[0]({ data: JSON.stringify(sseChanged) });
  assert.strictEqual(content.setCount, setsBeforeSse + 1, 'SSE with a changed run summary re-renders');
  assert.strictEqual(wb.state.snap.version, 'v5-sse-changed');

  // 9. 其他页面行为不变：overview 的 poll 仍会整页重绘。
  wb.state.view = 'overview';
  wb.render();
  const setsOverview = content.setCount;
  els.get('sel:#stamp').textContent = 'STALE-OVERVIEW';
  nextSnap = Object.assign({}, nextSnap, { version: 'v6-overview', runs: nextSnap.runs.map((r) => Object.assign({}, r)) });
  await wb.pollRefresh();
  assert.strictEqual(content.setCount, setsOverview + 1, 'non-runs pages still re-render on every poll');
  assert.ok(els.get('sel:#stamp').textContent !== 'STALE-OVERVIEW');
  assert.ok(!content.innerHTML.includes('run-detail-body'), 'overview does not render run details');

  console.log('WORKBENCH_RUNS_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

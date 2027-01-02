// 本文件（workbench_details_ui_test.go）：工作台详情在 2 秒快照刷新下保持展开，
// 输入/文本选择期间不抢换 DOM、Workflow 用途说明与原始 JSON 折叠的 JS 行为回归
// （通过 node 执行生产 workbench.js）。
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

func TestWorkbenchJSPreservesExpandedDetailsAcrossRefresh(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH; skipping JS runtime behavior test")
	}
	js, err := workbenchAssets.ReadFile("workbench_assets/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	total, keyed, runKeyed := strings.Count(string(js), "<details"), strings.Count(string(js), "<details${detailKeyAttr"), strings.Count(string(js), "<details data-run-detail=")
	if total == 0 || total != keyed+runKeyed {
		t.Fatalf("every workbench details node must carry a stable data-detail-key: got %d details, %d keyed, %d lazy-run-keyed", total, keyed, runKeyed)
	}
	dir := t.TempDir()
	jsPath := filepath.Join(dir, "workbench.js")
	if err := os.WriteFile(jsPath, js, 0o644); err != nil {
		t.Fatal(err)
	}
	pathJSON, _ := json.Marshal(filepath.ToSlash(jsPath))
	harness := strings.ReplaceAll(workbenchDetailsJSHarness, "__WORKBENCH_JS_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("workbench details JS behavior test failed: %v\n%s", runErr, string(out))
	}
	if !strings.Contains(string(out), "WORKBENCH_DETAILS_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

const workbenchDetailsJSHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const rawJs = fs.readFileSync(__WORKBENCH_JS_PATH__, 'utf8');
const trimmed = rawJs.trimEnd();
assert.ok(trimmed.endsWith('})();'), 'workbench.js must end with IIFE close');
const inner = trimmed.slice(0, trimmed.length - '})();'.length);
const code = inner + '\nglobalThis.__wb = { state, render, pollRefresh, autoRenderBlocked, captureDetailState, restoreDetailState, captureScrollState, restoreScrollState, renderOverview, renderRuns, renderRounds, renderPlugins, renderGoals, renderChoreographer, renderLogs, renderBuild, logDetailKey, detailKeyAttr, ensureRunDetail, retryRunDetail, runSummarySignature, runListSignature, loadMoreRuns, renderSignals };\n})();';

const els = new Map();
function makeEl(tag = 'div') {
  return {
    tagName: tag.toUpperCase(), innerHTML: '', textContent: '', value: '', disabled: false, hidden: false, className: '',
    dataset: {}, style: {}, classList: { toggle() {}, add() {}, remove() {} },
    focus() {}, click() {}, appendChild() {}, setAttribute() {}, removeAttribute() {}, addEventListener() {}, removeEventListener() {},
    querySelector() { return null; }, querySelectorAll() { return []; }, dispatchEvent() { return true; },
  };
}
function getEl(key) { if (!els.has(key)) els.set(key, makeEl()); return els.get(key); }
function decodeAttr(v) {
  return v.replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
}

const content = makeEl('div');
content.setCount = 0;
content._details = [];
content._html = '';
Object.defineProperty(content, 'innerHTML', {
  get() { return this._html; },
  set(v) {
    this._html = String(v);
    this.setCount++;
    const arr = [];
    const re = /<details\b[^>]*data-detail-key="([^"]*)"/g;
    let m;
    while ((m = re.exec(this._html))) {
      arr.push({ dataset: { detailKey: decodeAttr(m[1]) }, open: false, hasAttribute() { return this.open; } });
    }
    this._details = arr;
  },
});
content.querySelectorAll = (sel) => sel === 'details[data-detail-key]' ? content._details : [];
content.querySelector = (sel) => sel === 'details[open]' ? (content._details.find((d) => d.open) || null) : null;
content.contains = (node) => !!(node && node.__inContent);

let activeElement = null;
let runDetailRecord = null;
let nextSnap = { runs: [], projects: [], plugins: [], rounds: [], logs: [], goals: [], approvals: [], workflows: [], buildSources: [], pluginConfigs: [], pluginCalls: [], builtinBundles: [] };
const doc = {
  title: '', hidden: false, documentElement: { dataset: {}, lang: '' }, body: makeEl('body'),
  querySelector: (sel) => sel === '#content' ? content : getEl('sel:' + sel),
  querySelectorAll: () => [],
  createElement: (tag) => makeEl(tag),
  addEventListener: () => {}, removeEventListener: () => {},
  get activeElement() { return activeElement; },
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
    let data;
    if (u === '/v1/workbench/snapshot') data = nextSnap;
    else if (u === '/v1/workbench/me') data = { csrf: 'csrf' };
    else if (u.indexOf('/v1/runs/') === 0 && runDetailRecord) data = { run: runDetailRecord };
    else data = { ok: true, csrf: 'csrf' };
    return { ok: true, status: 200, json: async () => data };
  },
};
sandbox.addEventListener = () => {};
sandbox.removeEventListener = () => {};
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(code, sandbox, { filename: 'workbench.js' });

function makeRun(status) {
  return {
    runId: 'run-a', status, projectRoot: '/p', startedAt: '2026-12-27T00:00:00Z', finishedAt: '2026-12-27T00:00:01Z',
  };
}
function makeFullRun(status) {
  const r = makeRun(status);
  r.inputs = { x: 1 };
  r.result = { runDir: '/run/a', steps: [
    { id: 's1', status: 'ok', durationMs: 1, output: { a: 1 } },
    { id: 's2', status: 'ok', durationMs: 2, output: { b: 2 } },
  ] };
  return r;
}
function detailsByKey() {
  const out = {};
  for (const d of content.querySelectorAll('details[data-detail-key]')) out[d.dataset.detailKey] = d;
  return out;
}

(async () => {
  await new Promise((r) => setTimeout(r, 30));
  const wb = sandbox.__wb;
  assert.ok(wb, 'workbench test exports missing');
  wb.state.me = { csrf: 'csrf' };
  wb.state.view = 'runs';
  wb.state.runLimit = 50;
  wb.state.runDetails = {};
  const initialRun = makeRun('done');
  const initialFull = makeFullRun('done');
  runDetailRecord = initialFull;
  wb.state.runDetails['run-a'] = { loading: false, status: 'ready', signature: wb.runSummarySignature(initialRun), record: initialFull };
  wb.state.snap = { runs: [initialRun] };
  wb.render();

  let details = detailsByKey();
  const keys = Object.keys(details).sort();
  assert.deepStrictEqual(keys, ['run:run-a', 'run:run-a:inputs', 'run:run-a:json', 'run:run-a:step:s1:output', 'run:run-a:step:s2:output']);
  details['run:run-a'].open = true;
  details['run:run-a:inputs'].open = true;
  details['run:run-a:step:s1:output'].open = true;

  // 2-second snapshot re-render (same run summary) must keep the same details open.
  wb.state.snap = { runs: [makeRun('done')] };
  wb.render();
  details = detailsByKey();
  assert.strictEqual(details['run:run-a'].open, true, 'outer run detail collapsed on render');
  assert.strictEqual(details['run:run-a:inputs'].open, true, 'run inputs collapsed on render');
  assert.strictEqual(details['run:run-a:step:s1:output'].open, true, 'step output collapsed on render');
  assert.strictEqual(details['run:run-a:json'].open, false, 'closed detail must stay closed');
  assert.strictEqual(details['run:run-a:step:s2:output'].open, false, 'closed step output must stay closed');

  // Typing/selection inside content defers automatic polling render; snapshot can still update in memory.
  assert.strictEqual(wb.autoRenderBlocked(), false);
  activeElement = { tagName: 'INPUT', type: 'search', __inContent: true };
  assert.strictEqual(wb.autoRenderBlocked(), true, 'focused search input must block auto render');
  activeElement = { tagName: 'BUTTON', type: 'button', __inContent: true };
  assert.strictEqual(wb.autoRenderBlocked(), false, 'button focus must not block auto render');
  activeElement = null;
  const anchor = { __inContent: true };
  sandbox.getSelection = () => ({ isCollapsed: false, anchorNode: anchor });
  assert.strictEqual(wb.autoRenderBlocked(), true, 'text selection inside content must block auto render');
  sandbox.getSelection = () => ({ isCollapsed: true, anchorNode: anchor });
  assert.strictEqual(wb.autoRenderBlocked(), false);
  delete sandbox.getSelection;

  const setsBeforeTyping = content.setCount;
  nextSnap = { runs: [makeRun('succeeded')] };
  runDetailRecord = makeFullRun('succeeded');
  activeElement = { tagName: 'INPUT', type: 'search', __inContent: true };
  await wb.pollRefresh();
  assert.strictEqual(content.setCount, setsBeforeTyping, 'polling must not replace content while typing');
  assert.strictEqual(wb.state.snap.runs[0].status, 'succeeded', 'snapshot should still be applied in memory');
  assert.strictEqual(detailsByKey()['run:run-a'].open, true, 'blocked poll must leave DOM untouched');

  activeElement = null;
  await wb.pollRefresh();
  assert.strictEqual(content.setCount, setsBeforeTyping + 1, 'poll should render after interaction ends');
  assert.strictEqual(detailsByKey()['run:run-a'].open, true, 'details stay open across deferred render');
  // run 摘要变化会让详情缓存失效；已打开的详情行在重绘后自动重新加载。
  await new Promise((r) => setTimeout(r, 20));
  details = detailsByKey();
  assert.strictEqual(wb.state.runDetails['run-a'].status, 'ready', 'open run detail reloads after the summary changed');
  assert.strictEqual(details['run:run-a'].open, true, 'open run row stays open after the lazy reload');
  assert.ok(details['run:run-a:json'], 'raw JSON renders only after the lazy detail load');

  // Every view with expandable content carries a stable key.
  wb.state.journals = { 'p::r': { outcome: 'ok' } };
  const roundsHtml = wb.renderRounds({ rounds: [{ projectId: 'p', state: { stateVersion: 1, round: { id: 'r', access: 'write' }, last: null }, readRounds: [] }] });
  assert.ok(roundsHtml.includes('data-detail-key="round:p:raw"'));
  assert.ok(roundsHtml.includes('data-detail-key="journal:p:r:raw"'));
  wb.state.journals = {};
  assert.ok(wb.renderPlugins({ plugins: [{ id: 'pid', name: 'x', version: '1' }], pluginConfigs: [{ projectId: 'p', plugin: 'x', config: {} }], pluginCalls: [], builtinBundles: [] }).includes('data-detail-key="plugin:pid"'));
  assert.ok(wb.renderPlugins({ plugins: [{ id: 'pid', name: 'x', version: '1' }], pluginConfigs: [{ projectId: 'p', plugin: 'x', config: {} }], pluginCalls: [], builtinBundles: [] }).includes('data-detail-key="plugin-config:p:x"'));
  assert.ok(wb.renderGoals({ projects: [], goals: [{ projectId: 'p', goal: { id: 'g1', goal: 'G' } }], approvals: [] }).includes('data-detail-key="goal:p:g1"'));
  // 0117：Workflow choreographer 显示用途说明（snapshot 优先、旧定义回退）、节点列表与折叠 JSON。
  const wfHtml = wb.renderChoreographer({ workflows: [
    { id: 'wf', project: 'P', projectId: 'p', description: 'Use this flow when shipping a release.', workflow: { nodes: [{ id: 'check' }, { id: 'test', builtin: 'go-test' }] } },
    { id: 'wf2', project: 'P', projectId: 'p', workflow: { description: 'Legacy inline description', nodes: [] } },
    { id: 'wf3', project: 'P', projectId: 'p', workflow: { nodes: [] } },
  ] });
  assert.ok(wfHtml.includes('data-detail-key="workflow:p:wf"'));
  assert.ok(wfHtml.includes('Use this flow when shipping a release.'), 'workflow purpose from snapshot description');
  assert.ok(wfHtml.includes('Legacy inline description'), 'workflow purpose falls back to the inline definition');
  assert.ok(wfHtml.includes('Purpose not provided'), 'missing workflow purpose shows the fallback copy');
  assert.ok(wfHtml.includes('<ol class="workflow-nodes">') && wfHtml.includes('check') && wfHtml.includes('go-test'), 'node list remains visible');
  assert.ok(wfHtml.includes('<summary>Workflow JSON</summary>'), 'raw workflow JSON remains folded by default');
  wb.state.lang = 'zh';
  const wfZh = wb.renderChoreographer({ workflows: [{ id: 'wf', project: 'P', projectId: 'p', description: '', workflow: { nodes: [] } }] });
  assert.ok(wfZh.includes('未填写用途说明') && wfZh.includes('用途'), 'zh purpose label and missing copy');
  wb.state.lang = 'en';
  const log = { TS: '2026-12-27T00:00:00Z', Level: 'info', Name: 'evt', Fields: { a: 1 } };
  const logKey = wb.logDetailKey(log);
  assert.ok(wb.renderLogs({ logs: [log], projects: [] }).includes('data-detail-key="' + logKey + '"'));

  // Overview must surface latest finished runs instead of only active ones; each links to Runs detail.
  const overviewHtml = wb.renderOverview({ runs: [
    { runId: 'run-recent', status: 'succeeded', projectRoot: '/p', startedAt: '2026-12-28T00:00:00Z', finishedAt: '2026-12-28T00:00:02Z' },
    { runId: 'run-older', status: 'failed', projectRoot: '/p', startedAt: '2026-12-27T00:00:00Z' },
  ], projects: [], plugins: [], rounds: [] });
  assert.ok(overviewHtml.includes('run-recent'), 'overview must show latest finished run');
  assert.ok(overviewHtml.includes('run-older'), 'overview must show recent run history');
  assert.ok(overviewHtml.includes('data-action="go-run"'), 'overview run needs a link into Runs detail');
  assert.ok(!overviewHtml.includes('noActiveRun'), 'recent runs must replace the empty active-run state');
  wb.state.openRun = 'run-a';
  assert.ok(wb.renderRuns({ runs: [makeRun('succeeded')] }).includes('data-detail-key="run:run-a" open'), 'overview link should open the matching run detail');
  wb.state.openRun = '';

  // CR-387: partial runs (onFailure:skip) are terminal, shown as warn, never ok / active.
  const partialHtml = wb.renderRuns({ runs: [makeRun('succeeded_with_skips')] });
  assert.ok(partialHtml.includes('badge warn') && partialHtml.includes('succeeded_with_skips'), 'partial run must show a warn badge');
  assert.ok(!partialHtml.includes('data-action="cancel-run"'), 'partial run is terminal and must not be cancellable');
  const partialOverview = wb.renderOverview({ runs: [makeRun('succeeded_with_skips')], projects: [], plugins: [], rounds: [] });
  assert.ok(partialOverview.includes('badge warn'), 'overview partial run badge must be warn');

  // Logs are readable entries: level/event/time, inline field summary, raw JSON folded.
  const richLog = { TS: '2026-12-28T00:00:00Z', Level: 'warn', Name: 'plugin.call', Fields: { plugin: 'demo', tool: 'search', long: 'x'.repeat(300), nested: { a: 1 } } };
  const richLogHtml = wb.renderLogs({ logs: [richLog], projects: [] });
  assert.ok(richLogHtml.includes('class="log-entry"'), 'log view should render entry cards, not a wide table');
  assert.ok(richLogHtml.includes('badge log-level warn'), 'log level badge should reflect warn');
  assert.ok(richLogHtml.includes('log-field-key') && richLogHtml.includes('plugin') && richLogHtml.includes('search'), 'fields must be readable inline');
  assert.ok(richLogHtml.includes('…'), 'long field values should be clipped in the inline summary');
  assert.ok(richLogHtml.includes('Raw JSON'), 'raw JSON should remain available in folded details');
  const buildLog = { TS: '2026-12-27T00:00:00Z', Level: 'info', Name: 'build.done', Fields: { a: 1 } };
  assert.ok(wb.renderBuild({ buildSources: [], logs: [buildLog] }).includes('data-detail-key="' + wb.logDetailKey(buildLog) + '"'));

  // Inner scroll positions of JSON <pre>/table containers survive the 2-second snapshot re-render.
  const preA = { tagName: 'PRE', className: 'pre', id: '', dataset: { scrollKey: 'run:run-a:json' }, scrollTop: 240 };
  const preB = { tagName: 'PRE', className: 'pre', id: '', dataset: {}, scrollTop: 0, closest() { return null; } };
  const scrollRoot = { querySelectorAll(sel) { return sel === '.pre, .table-wrap' ? [preA, preB] : []; } };
  const savedScroll = wb.captureScrollState(scrollRoot);
  assert.strictEqual(savedScroll.size, 1, 'only scrolled containers are saved');
  preA.scrollTop = 0;
  wb.restoreScrollState(scrollRoot, savedScroll);
  assert.strictEqual(preA.scrollTop, 240, 'inner JSON scrollTop must be restored after re-render');

  // A <pre> inside an open detail derives its key from the detail key (production path).
  const oldPre = { tagName: 'PRE', className: 'pre', id: '', dataset: {}, scrollTop: 180 };
  const oldDetail = { dataset: { detailKey: 'run:run-b:json' }, querySelectorAll(sel) { return sel === '.pre, .table-wrap' ? [oldPre] : []; } };
  oldPre.closest = (sel) => sel === 'details[data-detail-key]' ? oldDetail : null;
  const oldRoot = { querySelectorAll(sel) { return sel === '.pre, .table-wrap' ? [oldPre] : []; } };
  const savedDetailScroll = wb.captureScrollState(oldRoot);
  const newPre = { tagName: 'PRE', className: 'pre', id: '', dataset: {}, scrollTop: 0 };
  const newDetail = { dataset: { detailKey: 'run:run-b:json' }, querySelectorAll(sel) { return sel === '.pre, .table-wrap' ? [newPre] : []; } };
  newPre.closest = (sel) => sel === 'details[data-detail-key]' ? newDetail : null;
  const newRoot = { querySelectorAll(sel) { return sel === '.pre, .table-wrap' ? [newPre] : []; } };
  wb.restoreScrollState(newRoot, savedDetailScroll);
  assert.strictEqual(newPre.scrollTop, 180, 'detail-scoped JSON scrollTop must be restored');

  console.log('WORKBENCH_DETAILS_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

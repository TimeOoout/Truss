// 本文件（workbench_hooks_ui_test.go）：CR-378 / CR-379 工作台 Hooks 页草稿预览、
// scope 继承与保存确认的 JS 行为测试（通过 node 执行生产内嵌 workbench.js）。
//
// truss: v2.7.0-beta

package httpapi

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkbenchHooksJSDraftPreviewAndScope(t *testing.T) {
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
	harness := strings.ReplaceAll(crHookJSHarness, "__WORKBENCH_JS_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("workbench hooks JS behavior test failed: %v\n%s", runErr, string(out))
	}
	if !strings.Contains(string(out), "WORKBENCH_HOOKS_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

const crHookJSHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const rawJs = fs.readFileSync(__WORKBENCH_JS_PATH__, 'utf8');
const trimmed = rawJs.trimEnd();
assert.ok(trimmed.endsWith('})();'), 'workbench.js must end with IIFE close');
const inner = trimmed.slice(0, trimmed.length - '})();'.length);
const code = inner + '\nglobalThis.__wb = { state, render, renderHooks, hookPreviewText, hookRowView, hookInheritedValue, saveHooks, resetHooks, hookMutationURL, insertHookParam, updateHookPreview };\n})();';

const els = new Map();
function makeEl(tag = 'div') {
  return {
    tagName: tag.toUpperCase(), innerHTML: '', textContent: '', value: '', disabled: false, checked: false,
    hidden: false, className: '', selectionStart: 0, selectionEnd: 0, dataset: {}, style: {},
    focusCount: 0, classList: { toggle() {}, add() {}, remove() {} },
    focus() { this.focusCount++; }, click() {},
    appendChild() {}, setAttribute() {}, removeAttribute() {}, addEventListener() {}, removeEventListener() {},
    closest() { return { querySelector: () => ({ textContent: '' }) }; },
    querySelector() { return null; }, querySelectorAll() { return []; },
    dispatchEvent(ev) { if (ev.type === 'input' && typeof this.oninput === 'function') this.oninput(); return true; },
  };
}
function getEl(key) { if (!els.has(key)) els.set(key, makeEl()); return els.get(key); }

const harness = { textareas: [], checkboxes: [], confirmResult: true, confirmCalls: [], fetchCalls: [], clearProjectOnUnscopedGlobalMutation: true };
const doc = {
  title: '', hidden: false, documentElement: { dataset: {}, lang: '' }, body: makeEl('body'),
  getElementById: (id) => getEl('id:' + id),
  querySelector: (sel) => {
    const m = sel.match(/^textarea\[data-hook-key="([^"]+)"\]$/);
    if (m) return harness.textareas.find(t => t.dataset.hookKey === m[1]) || null;
    return getEl('sel:' + sel);
  },
  querySelectorAll: (sel) => {
    if (sel === '[data-hook-enabled]') return harness.checkboxes;
    if (sel === '.hook-template') return harness.textareas;
    return [];
  },
  createElement: (tag) => makeEl(tag), addEventListener: () => {}, removeEventListener: () => {},
};
const store = {};
let __data = null;
const sandbox = {
  console, URLSearchParams, setTimeout, clearTimeout, setInterval: () => 1, clearInterval: () => {},
  document: doc, navigator: { language: 'en' },
  location: { hash: '', pathname: '/', href: 'http://localhost/' },
  history: { replaceState() {} },
  localStorage: { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); }, removeItem: (k) => { delete store[k]; } },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  alert: () => {}, Event: function (type, init) { return Object.assign({ type }, init); },
  confirm: (msg) => { harness.confirmCalls.push(msg); return harness.confirmResult; },
  fetch: async (url, opts = {}) => {
    harness.fetchCalls.push({ url: String(url), opts: { method: opts.method || 'GET', body: opts.body || '' } });
    // Reproduce the real PUT/DELETE response: a global mutation without a
    // project query returns a view with an empty project layer. Caching that
    // under a real project id makes Project scope look empty and a later
    // save silently replaces the existing project hooks file.
    const u = new URL(String(url), 'http://localhost');
    let hooks = __data || {};
    if (harness.clearProjectOnUnscopedGlobalMutation && String(opts.method || 'GET') !== 'GET'
        && u.pathname === '/v1/workbench/hooks/global' && !u.searchParams.get('project')) {
      hooks = Object.assign({}, hooks, { project: { prompts: {} } });
    }
    return { ok: true, status: 200, json: async () => ({ ok: true, csrf: 'csrf', projects: [], hooks }) };
  },
};
sandbox.addEventListener = () => {};
sandbox.removeEventListener = () => {};
sandbox.window = sandbox;

vm.createContext(sandbox);
vm.runInContext(code, sandbox, { filename: 'workbench.js' });

(async () => {
  await new Promise(r => setTimeout(r, 20));
  const { state, render, renderHooks, hookPreviewText, hookRowView, saveHooks, resetHooks, insertHookParam } = sandbox.__wb;
  const H = {
    defaults: { kA: 'DEFAULT_A {{tool}}', kB: 'DEFAULT_B', kC: 'DEFAULT_C', kD: 'DEFAULT_D' },
    global: { prompts: { kB: 'GLOBAL_B', kD: 'GLOBAL_D' } },
    project: { prompts: { kA: 'PROJECT_A' } },
    effective: { kA: 'PROJECT_A', kB: 'PROJECT_B', kC: 'DEFAULT_C', kD: 'GLOBAL_D' },
    sources: { kA: 'project', kB: 'project', kC: 'default', kD: 'global' },
    keys: ['kA', 'kB', 'kC', 'kD'], params: ['tool'],
    projectRoot: '/proj', globalPath: '/data/hooks/config.json', projectPath: '/proj/truss.project/hooks.json',
    install: {}, warnings: [],
  };
  __data = H;
  state.me = { csrf: 'c' }; state.snap = { projects: [{ id: 'p1', name: 'P1' }] };
  state.view = 'hooks'; state.hookProjectId = 'p1'; state.hookScope = 'global';
  state.hookData = H; state.hookDraft = null; state.hookDirty = false; state.lang = 'en';

  // 1. Global scope must inherit defaults (not project effective) and badge override/inherit only.
  assert.strictEqual(hookRowView(H, 'kA').enabled, false);
  assert.strictEqual(hookRowView(H, 'kA').value, 'DEFAULT_A {{tool}}');
  assert.strictEqual(hookRowView(H, 'kB').enabled, true);
  assert.strictEqual(hookRowView(H, 'kB').value, 'GLOBAL_B');
  const prevGlobal = hookPreviewText(H);
  assert.ok(prevGlobal.includes('DEFAULT_A Edit'), 'global preview uses default for uncovered key');
  assert.ok(!prevGlobal.includes('PROJECT_A'), 'global preview must not include project template');
  const htmlGlobal = renderHooks(state.snap);
  assert.ok(!htmlGlobal.includes('>project</span>'), 'global badge must not show project');
  assert.ok(htmlGlobal.includes('>Inherit</span>') && htmlGlobal.includes('>Override</span>'));

  function bindRows() {
    harness.textareas = H.keys.map(k => {
      const row = hookRowView(H, k);
      const el = makeEl('textarea'); el.dataset.hookKey = k; el.value = row.value; el.disabled = !row.enabled;
      return el;
    });
    harness.checkboxes = H.keys.map(k => {
      const el = makeEl('input'); el.dataset.hookEnabled = k; el.checked = hookRowView(H, k).enabled;
      return el;
    });
    els.set('sel:#hook-preview-text', makeEl('pre'));
    render();
    return els.get('sel:#hook-preview-text');
  }

  // 2. Live draft preview on input keeps textarea value/cursor/focus; override toggle restores inherited value.
  const previewEl = bindRows();
  const taC = harness.textareas.find(t => t.dataset.hookKey === 'kC');
  const cbC = harness.checkboxes.find(c => c.dataset.hookEnabled === 'kC');
  cbC.checked = true; cbC.onchange();
  assert.strictEqual(taC.disabled, false);
  taC.value = 'DRAFT_{{tool}}_END'; taC.selectionStart = taC.selectionEnd = 7;
  const focusBefore = taC.focusCount;
  taC.oninput();
  assert.ok(previewEl.textContent.includes('DRAFT_Edit_END'), 'preview must render draft immediately');
  assert.ok(previewEl.textContent.includes('DEFAULT_A Edit'), 'preview still uses inherited for non-draft keys');
  assert.strictEqual(taC.value, 'DRAFT_{{tool}}_END');
  assert.strictEqual(taC.selectionStart, 7);
  assert.strictEqual(taC.focusCount, focusBefore, 'input handler must not re-focus textarea');

  cbC.checked = false; cbC.onchange();
  assert.strictEqual(taC.disabled, true);
  assert.strictEqual(taC.value, 'DEFAULT_C');
  assert.ok(previewEl.textContent.includes('DEFAULT_C'), 'uncheck restores inherited text in preview');

  cbC.checked = true; cbC.onchange();
  taC.onfocus();
  taC.selectionStart = taC.selectionEnd = 0;
  insertHookParam('tool');
  assert.ok(taC.value.startsWith('{{tool}}'), 'insertHookParam inserts token');
  assert.ok(previewEl.textContent.includes('[kC]\nEdit'), 'preview reflects inserted param sample value');

  // 3. Project scope inherits global.prompts ?? defaults.
  state.hookScope = 'project'; state.hookDraft = null; state.hookDirty = false;
  assert.strictEqual(hookRowView(H, 'kA').value, 'PROJECT_A');
  assert.strictEqual(hookRowView(H, 'kD').value, 'GLOBAL_D');
  assert.strictEqual(hookRowView(H, 'kC').value, 'DEFAULT_C');
  const prevProj = hookPreviewText(H);
  assert.ok(prevProj.includes('PROJECT_A') && prevProj.includes('GLOBAL_D') && prevProj.includes('DEFAULT_C'));

  // 4. saveHooks: only checked keys in payload, global save requires confirm with impact warning.
  state.hookScope = 'global'; state.hookDraft = null; state.hookDirty = false;
  bindRows();
  const cbC2 = harness.checkboxes.find(c => c.dataset.hookEnabled === 'kC');
  const taC2 = harness.textareas.find(t => t.dataset.hookKey === 'kC');
  cbC2.checked = true; cbC2.onchange();
  taC2.value = 'GLOBAL_KC_EDIT'; taC2.oninput();

  harness.confirmResult = false; harness.confirmCalls.length = 0;
  const beforeCancelFetches = harness.fetchCalls.length;
  await saveHooks();
  assert.strictEqual(harness.confirmCalls.length, 1, 'global save asks confirmation');
  assert.ok(harness.confirmCalls[0].includes('/data/hooks/config.json') && harness.confirmCalls[0].includes('ALL projects'));
  assert.strictEqual(harness.fetchCalls.length, beforeCancelFetches, 'cancelling confirm sends no request');

  harness.confirmResult = true;
  await saveHooks();
  const lastCall = harness.fetchCalls[harness.fetchCalls.length - 1];
  const lastURL = new URL(lastCall.url, 'http://localhost');
  assert.strictEqual(lastURL.pathname, '/v1/workbench/hooks/global');
  assert.strictEqual(lastURL.searchParams.get('project'), 'p1', 'global save response must include the selected project view');
  assert.strictEqual(lastCall.opts.method, 'PUT');
  const sent = JSON.parse(lastCall.opts.body);
  assert.deepStrictEqual(sent.prompts, { kB: 'GLOBAL_B', kD: 'GLOBAL_D', kC: 'GLOBAL_KC_EDIT' }, 'payload submits only current scope checked overrides');
  state.hookScope = 'project'; state.hookDraft = null; state.hookDirty = false;
  assert.strictEqual(hookRowView(state.hookData, 'kA').enabled, true, 'saving Global must not wipe cached Project overrides');
  assert.strictEqual(hookRowView(state.hookData, 'kA').value, 'PROJECT_A');
  state.hookScope = 'global'; state.hookDraft = null; state.hookDirty = false;
  harness.confirmCalls.length = 0;
  await resetHooks();
  const resetCall = harness.fetchCalls[harness.fetchCalls.length - 1];
  const resetURL = new URL(resetCall.url, 'http://localhost');
  assert.strictEqual(resetCall.opts.method, 'DELETE');
  assert.strictEqual(resetURL.pathname, '/v1/workbench/hooks/global');
  assert.strictEqual(resetURL.searchParams.get('project'), 'p1', 'global reset response must include the selected project view');
  state.hookScope = 'project';
  assert.strictEqual(hookRowView(state.hookData, 'kA').enabled, true, 'resetting Global must not wipe cached Project overrides');
  assert.strictEqual(hookRowView(state.hookData, 'kA').value, 'PROJECT_A');
  console.log('WORKBENCH_HOOKS_JS_TEST_OK');
})().catch(e => { console.error(e && e.stack || e); process.exit(1); });
`

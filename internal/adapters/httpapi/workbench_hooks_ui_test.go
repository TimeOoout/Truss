// 本文件（workbench_hooks_ui_test.go）：CR-378 / CR-379 工作台 Hooks 页草稿预览、
// scope 继承与保存确认，以及 0117 分组导航 + 宽编辑区结构的 JS 行为测试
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
const code = inner + '\nglobalThis.__wb = { state, render, renderHooks, hookPreviewText, hookRowView, hookInheritedValue, saveHooks, resetHooks, hookMutationURL, insertHookParam, updateHookPreview, hookKeyName, hookKeyDesc, hookGroupList, hookSourceHint, selectHookTemplate, hookCharText, hookByteLength, autoGrowHookTextarea, syncHookEditorUI, renderHookRow, setView };\n})();';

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

const harness = { textareas: [], checkboxes: [], scopeButtons: [], confirmResult: true, confirmCalls: [], fetchCalls: [], clearProjectOnUnscopedGlobalMutation: true };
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
    if (sel === '[data-hook-scope]') return harness.scopeButtons;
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
  const { state, render, renderHooks, hookPreviewText, hookRowView, saveHooks, resetHooks, insertHookParam, hookGroupList, hookSourceHint, selectHookTemplate, hookKeyName, hookKeyDesc, hookByteLength, hookCharText, setView } = sandbox.__wb;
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
  assert.ok(htmlGlobal.includes('data-hook-group="other"'), 'unknown keys must be grouped under Other');
  assert.ok(htmlGlobal.includes('data-hook-select="kA"') && htmlGlobal.includes('Custom template'), 'unknown keys keep a fallback name/description');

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
  function bindRows17(HX) {
    harness.textareas = HX.keys.map(k => {
      const row = hookRowView(HX, k);
      const el = makeEl('textarea'); el.dataset.hookKey = k; el.value = row.value; el.disabled = !row.enabled;
      return el;
    });
    harness.checkboxes = HX.keys.map(k => {
      const el = makeEl('input'); el.dataset.hookEnabled = k; el.checked = hookRowView(HX, k).enabled;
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

  // 5. 0117：17 个 key 按使用时机分组；未知 key 归入其他；默认选中第一个模板。
  const H17 = {
    defaults: {
      sessionStartIntro: 'INTRO {{workflow_ids}}',
      sessionStartWorkflows: 'WORKFLOWS {{workflow_ids}}',
      sessionStartOwnedRound: 'OWNED {{active_round_id}}',
      sessionStartInheritedRound: 'INHERITED {{active_round_id}}',
      sessionStartOtherWriteRound: 'OTHER {{owner_session}}',
      sessionStartReadRounds: 'READ {{read_rounds}}',
      sessionStartGoal: 'GOAL {{goal_id}}',
      preToolNoRound: 'PRE_NOROUND {{tool}}',
      preToolOtherOwner: 'PRE_OTHER {{owner_session}}',
      preToolGoalStageMismatch: 'PRE_GOAL {{goal_id}}',
      postToolVerify: 'POST_VERIFY {{tool}}',
      stopRoundOpen: 'STOP_ROUND {{active_round_id}}',
      stopGoalBlocked: 'GOAL_BLOCKED {{goal_id}}',
      stopGoalExhausted: 'GOAL_EXHAUSTED {{goal_id}}',
      stopGoalDone: 'GOAL_DONE {{goal_id}}',
      stopGoalHalted: 'GOAL_HALTED {{goal_id}}',
      stopGoalHostError: 'GOAL_HOSTERR {{goal_id}}',
    },
    global: { prompts: {} }, project: { prompts: {} }, effective: {}, sources: {},
    keys: ['sessionStartIntro', 'sessionStartWorkflows', 'sessionStartOwnedRound', 'sessionStartInheritedRound', 'sessionStartOtherWriteRound', 'sessionStartReadRounds', 'sessionStartGoal', 'preToolNoRound', 'preToolOtherOwner', 'preToolGoalStageMismatch', 'postToolVerify', 'stopRoundOpen', 'stopGoalBlocked', 'stopGoalExhausted', 'stopGoalDone', 'stopGoalHalted', 'stopGoalHostError'],
    params: ['tool', 'workflow_ids'],
    projectRoot: '/proj', globalPath: '/data/hooks/config.json', projectPath: '/proj/truss.project/hooks.json', install: {}, warnings: [],
  };
  const groups = hookGroupList(H17.keys);
  assert.strictEqual(groups.map((g) => g.id).join(','), 'sessionStart,preEdit,postEdit,stopGoal', 'group order by usage timing');
  assert.strictEqual(groups.reduce((n, g) => n + g.keys.length, 0), 17, 'all 17 hook keys grouped');
  const groupsUnknown = hookGroupList(H.keys);
  assert.strictEqual(groupsUnknown.map((g) => g.id).join(','), 'other', 'unknown keys land in Other');
  assert.strictEqual(groupsUnknown[0].keys.join(','), 'kA,kB,kC,kD');

  state.view = 'hooks'; state.lang = 'en'; state.hookScope = 'global';
  state.hookProjectId = 'p1'; state.hookData = H17; state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = '';
  const html17 = renderHooks(state.snap);
  assert.strictEqual(state.hookActiveKey, 'sessionStartIntro', 'first template becomes active by default');
  for (const gid of ['sessionStart', 'preEdit', 'postEdit', 'stopGoal']) {
    assert.ok(html17.includes('data-hook-group="' + gid + '"'), 'missing hook group ' + gid);
  }
  assert.ok(html17.indexOf('data-hook-group="sessionStart"') < html17.indexOf('data-hook-group="preEdit"')
    && html17.indexOf('data-hook-group="preEdit"') < html17.indexOf('data-hook-group="postEdit"')
    && html17.indexOf('data-hook-group="postEdit"') < html17.indexOf('data-hook-group="stopGoal"'), 'groups must render in usage order');
  assert.ok(html17.includes('Session start') && html17.includes('Before edit') && html17.includes('After edit') && html17.includes('Stop &amp; Goal'), 'group labels');
  assert.strictEqual((html17.match(/data-hook-select="/g) || []).length, 17, 'left nav lists all 17 keys');
  assert.ok(html17.includes('data-hook-select="preToolNoRound"') && html17.includes('data-hook-row="preToolNoRound" hidden'), 'inactive editor hidden');
  assert.ok(html17.includes('data-hook-row="sessionStartIntro">') && !html17.includes('data-hook-row="sessionStartIntro" hidden'), 'active editor visible');
  assert.ok(html17.includes('Shown when a session starts'), 'active template description shown');
  assert.ok(html17.includes('<textarea class="hook-template" data-hook-key="sessionStartIntro" rows="10"'), 'wide textarea with rows=10');
  assert.ok(html17.includes('hook-char-count" id="hook-char-count">' + H17.defaults.sessionStartIntro.length + ' / 16384 bytes'), 'byte count for the active template');
  assert.ok(html17.includes('data-hook-source="sessionStartIntro">Inherited from built-in default'), 'inheritance source hint');
  assert.ok(html17.includes('id="hook-save"') && html17.includes('id="hook-reset"'), 'save/reset actions remain');
  assert.ok(html17.includes('/data/hooks/config.json'), 'config path info remains');

  // 6. 切换模板：只显示当前模板的编辑区，草稿与未保存标记保留。
  selectHookTemplate('preToolNoRound');
  let hookHtml = els.get('sel:#content').innerHTML;
  assert.strictEqual(state.hookActiveKey, 'preToolNoRound');
  assert.ok(hookHtml.includes('data-hook-row="preToolNoRound">') && hookHtml.includes('data-hook-row="sessionStartIntro" hidden'), 'selected template becomes the only visible editor');
  assert.ok(hookHtml.includes('Reminder shown before an edit'), 'description follows the active template');
  assert.ok(hookHtml.includes('PRE_NOROUND {{tool}}'));
  assert.ok(hookHtml.includes('hook-char-count" id="hook-char-count">' + H17.defaults.preToolNoRound.length + ' / 16384 bytes'));
  state.hookDraft = { sessionStartIntro: { enabled: true, value: 'CUSTOM {{workflow_ids}}' } };
  state.hookDirty = true;
  selectHookTemplate('sessionStartIntro');
  hookHtml = els.get('sel:#content').innerHTML;
  assert.ok(hookHtml.includes('CUSTOM {{workflow_ids}}'), 'draft survives switching templates');
  assert.ok(hookHtml.includes('id="hook-dirty-flag" class="badge warn">Unsaved'), 'unsaved indicator stays visible');
  assert.ok(hookPreviewText(H17).includes('CUSTOM default'), 'preview includes the draft after switching');
  state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = '';

  // 7. 继承来源提示：Project 继承 global ?? default；Global 只继承 default。
  state.hookDraft = null; state.hookScope = 'project';
  assert.strictEqual(hookSourceHint(H, 'kA'), 'Overridden in this scope');
  assert.strictEqual(hookSourceHint(H, 'kB'), 'Inherited from Global');
  assert.strictEqual(hookSourceHint(H, 'kC'), 'Inherited from built-in default');
  state.hookScope = 'global';
  assert.strictEqual(hookSourceHint(H, 'kA'), 'Inherited from built-in default');

  // 8. 中英文 key 名称/说明。
  assert.strictEqual(hookKeyName('sessionStartIntro'), 'Session start intro');
  state.lang = 'zh';
  assert.strictEqual(hookKeyName('sessionStartIntro'), '会话开始说明');
  assert.ok(hookKeyDesc('sessionStartIntro').includes('会话开始时显示'));
  state.lang = 'en';

  // 9. P2-2 字符计数按 UTF-8 字节（后端单模板 16 KiB 上限），中文/emoji 不能按 JS length 算。
  assert.strictEqual(hookByteLength('中文'), 6, 'two CJK chars are 6 UTF-8 bytes');
  assert.strictEqual(hookByteLength('a中'), 4);
  assert.strictEqual(hookByteLength('😀'), 4, 'a surrogate pair is one 4-byte code point');
  assert.strictEqual(hookCharText('中文'), '6 / 16384 bytes');
  state.lang = 'zh';
  assert.strictEqual(hookCharText('中文'), '6 / 16384 字节');
  state.lang = 'en';
  H17.defaults.postToolVerify = '中文模板';
  state.hookData = H17; state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = 'postToolVerify'; state.hookScope = 'global';
  const htmlChinese = renderHooks(state.snap);
  assert.ok(htmlChinese.includes('hook-char-count" id="hook-char-count">12 / 16384 bytes'), 'UTF-8 byte count for a Chinese template: ' + (htmlChinese.match(/hook-char-count" id="hook-char-count">[^<]+/) || [''])[0]);

  // 10. P1-5 保存回归：17 个 [data-hook-enabled]/textarea 全部在 DOM（hidden 行不丢），
  // 编辑隐藏模板 + 勾选隐藏模板覆盖后保存，payload 含全部勾选 key（含显式空字符串）。
  const H17S = {
    defaults: Object.assign({}, H17.defaults),
    global: { prompts: { preToolGoalStageMismatch: 'STAGE {{goal_id}}', postToolVerify: '', preToolOtherOwner: '' } },
    project: { prompts: {} }, effective: {}, sources: {},
    keys: H17.keys, params: H17.params, projectRoot: H17.projectRoot,
    globalPath: H17.globalPath, projectPath: H17.projectPath, install: {}, warnings: [],
  };
  state.view = 'hooks'; state.lang = 'en'; state.hookScope = 'global'; state.hookProjectId = 'p1';
  state.hookData = H17S; state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = '';
  const htmlHidden = renderHooks(state.snap);
  assert.strictEqual((htmlHidden.match(/data-hook-enabled="/g) || []).length, 17, 'all 17 override checkboxes are in the DOM');
  assert.strictEqual((htmlHidden.match(/class="hook-template"/g) || []).length, 17, 'all 17 textareas are in the DOM (hidden rows included)');
  __data = H17S;
  const preview17 = bindRows17(H17S);
  assert.strictEqual(harness.textareas.length, 17);
  assert.strictEqual(harness.checkboxes.length, 17);
  assert.strictEqual(state.hookActiveKey, 'sessionStartIntro', 'first template is active for the bound 17-key editor');
  const hiddenTa = harness.textareas.find(t => t.dataset.hookKey === 'preToolGoalStageMismatch');
  const hiddenCb = harness.checkboxes.find(c => c.dataset.hookEnabled === 'preToolNoRound');
  assert.ok(hiddenTa && hiddenCb, 'hidden template controls exist');
  hiddenTa.value = 'EDITED_STAGE';
  const hiddenFocusBefore = hiddenTa.focusCount;
  hiddenTa.oninput();
  assert.ok(preview17.textContent.includes('[preToolGoalStageMismatch]\nEDITED_STAGE'), 'draft in a hidden template updates the live preview');
  assert.strictEqual(hiddenTa.focusCount, hiddenFocusBefore, 'editing a hidden template must not refocus/steal focus');
  assert.strictEqual(state.hookActiveKey, 'sessionStartIntro', 'editing a hidden template keeps the active editor');
  hiddenCb.checked = true;
  hiddenCb.onchange();
  harness.confirmResult = true;
  harness.confirmCalls.length = 0;
  await saveHooks();
  assert.strictEqual(harness.confirmCalls.length, 1, 'CR-379 global save confirmation still fires');
  const saveCall17 = harness.fetchCalls[harness.fetchCalls.length - 1];
  assert.strictEqual(saveCall17.opts.method, 'PUT');
  const sent17 = JSON.parse(saveCall17.opts.body);
  assert.strictEqual(sent17.prompts.preToolGoalStageMismatch, 'EDITED_STAGE', 'edited hidden template is included');
  assert.ok(Object.prototype.hasOwnProperty.call(sent17.prompts, 'postToolVerify') && sent17.prompts.postToolVerify === '', 'explicit empty override survives save');
  assert.ok(Object.prototype.hasOwnProperty.call(sent17.prompts, 'preToolOtherOwner') && sent17.prompts.preToolOtherOwner === '', 'explicit empty override survives save');
  assert.strictEqual(sent17.prompts.preToolNoRound, H17S.defaults.preToolNoRound, 'newly checked hidden override uses its inherited default');
  assert.strictEqual(Object.keys(sent17.prompts).length, 4, 'payload includes exactly the four checked keys');

  // 11. P2-9 dirty 状态下切换 scope/project 或离开 Hooks 页先确认；取消保留草稿，确认才丢弃。
  state.view = 'hooks'; state.hookScope = 'global'; state.hookProjectId = 'p1'; state.hookData = H17S;
  state.hookDraft = null; state.hookDirty = false; state.hookActiveKey = '';
  harness.scopeButtons = [
    Object.assign(makeEl('button'), { dataset: { hookScope: 'global' } }),
    Object.assign(makeEl('button'), { dataset: { hookScope: 'project' } }),
  ];
  render();
  state.hookDirty = true;
  state.hookDraft = { sessionStartIntro: { enabled: true, value: 'KEEP' } };
  harness.confirmResult = false; harness.confirmCalls.length = 0;
  harness.scopeButtons[1].onclick();
  assert.strictEqual(state.hookScope, 'global', 'cancelled scope switch keeps the current scope');
  assert.strictEqual(state.hookDirty, true, 'cancelled scope switch keeps the draft');
  assert.strictEqual(harness.confirmCalls.length, 1, 'scope switch asks for confirmation when dirty');
  harness.confirmResult = true;
  harness.scopeButtons[1].onclick();
  assert.strictEqual(state.hookScope, 'project', 'confirmed scope switch applies');
  assert.strictEqual(state.hookDirty, false, 'confirmed scope switch discards the draft');
  assert.strictEqual(harness.confirmCalls.length, 2);
  // 切换项目前同样确认；取消时把选择框恢复为当前项目。
  state.hookScope = 'global'; state.hookDirty = true;
  state.hookDraft = { sessionStartIntro: { enabled: true, value: 'KEEP2' } };
  const hp = els.get('sel:#hook-project');
  hp.value = 'p2';
  harness.confirmResult = false; harness.confirmCalls.length = 0;
  hp.onchange();
  assert.strictEqual(state.hookProjectId, 'p1', 'cancelled project switch keeps the current project');
  assert.strictEqual(hp.value, 'p1', 'cancelled project switch restores the select value');
  assert.strictEqual(harness.confirmCalls.length, 1, 'project switch asks for confirmation when dirty');
  // 离开 Hooks 页同样确认。
  harness.confirmResult = false; harness.confirmCalls.length = 0;
  setView('overview');
  assert.strictEqual(state.view, 'hooks', 'cancelled leave keeps the Hooks view');
  assert.strictEqual(state.hookDirty, true, 'cancelled leave keeps the draft');
  assert.strictEqual(harness.confirmCalls.length, 1, 'leaving Hooks asks for confirmation when dirty');
  harness.confirmResult = true;
  setView('overview');
  assert.strictEqual(state.view, 'overview');
  assert.strictEqual(state.hookDirty, false, 'confirmed leave discards the draft');
  assert.strictEqual(state.hookDraft, null);
  assert.strictEqual(harness.confirmCalls.length, 2);
  console.log('WORKBENCH_HOOKS_JS_TEST_OK');
})().catch(e => { console.error(e && e.stack || e); process.exit(1); });
`

// 本文件（plugin_ui_ticket_reload_ui_test.go）：插件 UI 壳页在同一标签收到新 #ticket=
// 时必须换票并整页重载（反馈：升级后 fragment 导航不会重载旧 JS/bundle）；0117 起
// 本机免登录模式下过期 ticket 回退 GET /session，严格模式仍显示 ticket 错误。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func fetchPluginUIShellScript(t *testing.T, srvURL string) []byte {
	t.Helper()
	resp, err := http.Get(srvURL + "/ui/demo/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("shell status=%d body=%s", resp.StatusCode, body)
	}
	m := regexp.MustCompile(`(?s)<script nonce="[^"]+">(.*?)</script>`).FindSubmatch(body)
	if len(m) != 2 {
		t.Fatal("shell inline script not found")
	}
	return m[1]
}

func runPluginUIShellHarness(t *testing.T, script []byte, harness string) string {
	t.Helper()
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH; skipping JS runtime behavior test")
	}
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "shell.js")
	if err := os.WriteFile(scriptPath, script, 0o644); err != nil {
		t.Fatal(err)
	}
	pathJSON, _ := json.Marshal(filepath.ToSlash(scriptPath))
	harness = strings.ReplaceAll(harness, "__SHELL_SCRIPT_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("plugin UI shell JS test failed: %v\n%s", runErr, string(out))
	}
	return string(out)
}

func TestPluginUIShellReloadsOnNewTicketHash(t *testing.T) {
	deps := PluginUIDeps{Info: func(p string) (PluginUIInfo, error) {
		return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html"}, nil
	}}
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	script := fetchPluginUIShellScript(t, srv.URL)
	out := runPluginUIShellHarness(t, script, pluginUITicketReloadHarness)
	if !strings.Contains(out, "PLUGIN_UI_TICKET_RELOAD_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", out)
	}
}

func TestPluginUIShellInitialExpiredTicketFallsBackInLocalMode(t *testing.T) {
	deps := PluginUIDeps{Info: func(p string) (PluginUIInfo, error) {
		return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html"}, nil
	}}
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	script := fetchPluginUIShellScript(t, srv.URL)
	out := runPluginUIShellHarness(t, script, pluginUIExpiredTicketInitialHarness)
	if !strings.Contains(out, "PLUGIN_UI_EXPIRED_TICKET_FALLBACK_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", out)
	}
}

const pluginUITicketReloadHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const script = fs.readFileSync(__SHELL_SCRIPT_PATH__, 'utf8');
const status = { textContent: '' };
const location = { hash: '', pathname: '/ui/demo/', href: 'http://127.0.0.1:7788/ui/demo/' };
let reloads = 0;
const history = { replaceState(_state, _title, url) { location.pathname = String(url || '/'); location.hash = ''; location.href = 'http://127.0.0.1:7788' + location.pathname; } };
location.reload = () => { reloads++; };
const frame = { addEventListener() {}, contentWindow: { postMessage() {} }, src: '' };
const document = { getElementById: (id) => id === 'status' ? status : (id === 'frame' ? frame : null) };
const listeners = {};
let postStatus = 200;
let sessionOk = true;
const calls = [];
const fetch = async (url, opts = {}) => {
  const method = opts.method || 'GET';
  const u = String(url);
  calls.push({ url: u, method, body: String(opts.body || '') });
  if (u.endsWith('/session') && method === 'POST') {
    if (postStatus !== 200) return { ok: false, status: postStatus, json: async () => ({ error: 'bad ticket' }) };
    return { ok: true, status: 200, json: async () => ({ csrf: 'csrf-new', asset: 'asset-new' }) };
  }
  if (u.endsWith('/session')) {
    if (!sessionOk) return { ok: false, status: 401, json: async () => ({ error: '需要 UI 会话' }) };
    return { ok: true, status: 200, json: async () => ({ csrf: 'csrf-old', asset: 'asset-old' }) };
  }
  if (u.endsWith('/api/instances')) return { ok: true, status: 200, json: async () => [] };
  return { ok: false, status: 404, json: async () => ({}) };
};
const sandbox = {
  console, URLSearchParams, encodeURIComponent, decodeURIComponent, setTimeout, clearTimeout,
  location, history, document, fetch,
  addEventListener(ev, fn) { (listeners[ev] = listeners[ev] || []).push(fn); },
};
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(script, sandbox, { filename: 'shell.js' });

(async () => {
  await new Promise((r) => setTimeout(r, 40));
  assert.strictEqual(status.textContent, '', 'initial shell init failed: ' + status.textContent);
  assert.ok(calls.some((c) => c.url === '/ui/demo/session' && c.method === 'GET'), 'initial session fetch missing');
  assert.ok(frame.src.startsWith('/ui/demo/assets/asset-old/index.html?nonce='), 'initial frame src must carry the session asset token: ' + frame.src);
  assert.strictEqual((listeners.hashchange || []).length, 1, 'hashchange listener must be registered before initial ticket handling');

  // Same-tab new #ticket=: consume the new ticket, replace the URL hash, reload the whole document.
  location.hash = '#ticket=new-ticket';
  await Promise.all(listeners.hashchange.map((fn) => fn()));
  assert.strictEqual(reloads, 1, 'successful hash ticket exchange must reload to fetch the new plugin bundle');
  assert.ok(calls.some((c) => c.url === '/ui/demo/session' && c.method === 'POST' && c.body.includes('new-ticket')), 'new ticket was not exchanged');
  assert.strictEqual(status.textContent, '', 'successful reload must not show an error');

  // Expired ticket in local no-auth mode: fall back to GET /session and continue loading.
  postStatus = 401;
  const getsBefore = calls.filter((c) => c.url === '/ui/demo/session' && c.method === 'GET').length;
  location.hash = '#ticket=expired-local';
  await Promise.all(listeners.hashchange.map((fn) => fn()));
  assert.strictEqual(reloads, 2, 'expired ticket in local mode should fall back to GET session and reload');
  assert.strictEqual(status.textContent, '', 'local fallback must not show a ticket error');
  assert.strictEqual(location.hash, '', 'local fallback should clear the expired ticket hash');
  assert.strictEqual(calls.filter((c) => c.url === '/ui/demo/session' && c.method === 'GET').length, getsBefore + 1, 'local fallback must try GET session once');

  // Strict mode (GET /session 401): expired ticket must surface the original ticket error and not reload.
  sessionOk = false;
  location.hash = '#ticket=expired-strict';
  await Promise.all(listeners.hashchange.map((fn) => fn()));
  assert.strictEqual(reloads, 2, 'strict invalid ticket must not reload');
  assert.ok(status.textContent.includes('ticket'), 'strict invalid ticket error must be visible: ' + status.textContent);
  console.log('PLUGIN_UI_TICKET_RELOAD_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

const pluginUIExpiredTicketInitialHarness = `const fs = require('fs');
const vm = require('vm');
const assert = require('assert');

const script = fs.readFileSync(__SHELL_SCRIPT_PATH__, 'utf8');
const run = async (sessionOk) => {
  const status = { textContent: '' };
  const location = { hash: '#ticket=expired', pathname: '/ui/demo/', href: 'http://127.0.0.1:7788/ui/demo/#ticket=expired' };
  let reloads = 0;
  const history = { replaceState(_state, _title, url) { location.pathname = String(url || '/'); location.hash = ''; location.href = 'http://127.0.0.1:7788' + location.pathname; } };
  location.reload = () => { reloads++; };
  const frame = { addEventListener() {}, contentWindow: { postMessage() {} }, src: '' };
  const document = { getElementById: (id) => id === 'status' ? status : (id === 'frame' ? frame : null) };
  const calls = [];
  const fetch = async (url, opts = {}) => {
    const method = opts.method || 'GET';
    const u = String(url);
    calls.push({ url: u, method });
    if (u.endsWith('/session') && method === 'POST') return { ok: false, status: 401, json: async () => ({ error: 'expired ticket' }) };
    if (u.endsWith('/session') && method === 'GET') {
      if (!sessionOk) return { ok: false, status: 401, json: async () => ({ error: '需要 UI 会话' }) };
      return { ok: true, status: 200, json: async () => ({ csrf: 'csrf-auto', asset: 'asset-auto' }) };
    }
    if (u.endsWith('/api/instances')) {
      if (!sessionOk) return { ok: false, status: 401, json: async () => ({ error: '需要 UI 会话' }) };
      return { ok: true, status: 200, json: async () => [] };
    }
    return { ok: false, status: 404, json: async () => ({}) };
  };
  const sandbox = {
    console, URLSearchParams, encodeURIComponent, decodeURIComponent, setTimeout, clearTimeout,
    location, history, document, fetch,
    addEventListener() {},
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(script, sandbox, { filename: 'shell.js' });
  await new Promise((r) => setTimeout(r, 40));
  return { status, location, frame, reloads, calls };
};

(async () => {
  // Initial page load with an expired #ticket in local no-auth mode: fall back to GET /session and continue.
  const local = await run(true);
  assert.strictEqual(local.status.textContent, '', 'local initial fallback must not show an error: ' + local.status.textContent);
  assert.ok(local.calls.some((c) => c.url === '/ui/demo/session' && c.method === 'POST'), 'expired ticket should be attempted first');
  assert.ok(local.calls.some((c) => c.url === '/ui/demo/session' && c.method === 'GET'), 'initial fallback must GET session');
  assert.ok(local.frame.src.startsWith('/ui/demo/assets/asset-auto/index.html?nonce='), 'fallback session asset must load the frame: ' + local.frame.src);
  assert.strictEqual(local.location.hash, '', 'initial fallback should clear the expired ticket hash');
  assert.strictEqual(local.reloads, 0, 'initial fallback should continue loading without reload');

  // Strict mode (GET /session 401) on initial expired #ticket: show the ticket error, do not load iframe.
  const strict = await run(false);
  assert.ok(strict.status.textContent.includes('ticket'), 'strict initial expired ticket must surface ticket error: ' + strict.status.textContent);
  assert.strictEqual(strict.frame.src, '', 'strict expired ticket must not load the iframe');
  assert.strictEqual(strict.reloads, 0, 'strict expired ticket must not reload');
  console.log('PLUGIN_UI_EXPIRED_TICKET_FALLBACK_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

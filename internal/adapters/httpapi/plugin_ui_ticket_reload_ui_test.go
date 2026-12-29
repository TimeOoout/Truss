// 本文件（plugin_ui_ticket_reload_ui_test.go）：插件 UI 壳页在同一标签收到新 #ticket=
// 时必须换票并整页重载（反馈：升级后 fragment 导航不会重载旧 JS/bundle）。
//
// truss: v2.7.5-alpha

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

func TestPluginUIShellReloadsOnNewTicketHash(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH; skipping JS runtime behavior test")
	}
	deps := PluginUIDeps{Info: func(p string) (PluginUIInfo, error) {
		return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html"}, nil
	}}
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/ui/demo/")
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
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "shell.js")
	if err := os.WriteFile(scriptPath, m[1], 0o644); err != nil {
		t.Fatal(err)
	}
	pathJSON, _ := json.Marshal(filepath.ToSlash(scriptPath))
	harness := strings.ReplaceAll(pluginUITicketReloadHarness, "__SHELL_SCRIPT_PATH__", string(pathJSON))
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, harnessPath)
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("plugin UI ticket hashchange JS test failed: %v\n%s", runErr, string(out))
	}
	if !strings.Contains(string(out), "PLUGIN_UI_TICKET_RELOAD_JS_TEST_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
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
const calls = [];
const fetch = async (url, opts = {}) => {
  const method = opts.method || 'GET';
  const u = String(url);
  calls.push({ url: u, method, body: String(opts.body || '') });
  if (u.endsWith('/session') && method === 'POST') {
    if (postStatus !== 200) return { ok: false, status: postStatus, json: async () => ({ error: 'bad ticket' }) };
    return { ok: true, status: 200, json: async () => ({ csrf: 'csrf-new', asset: 'asset-new' }) };
  }
  if (u.endsWith('/session')) return { ok: true, status: 200, json: async () => ({ csrf: 'csrf-old', asset: 'asset-old' }) };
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

  // Invalid/expired ticket must stay on the existing page and surface the error.
  postStatus = 401;
  location.hash = '#ticket=expired-ticket';
  await Promise.all(listeners.hashchange.map((fn) => fn()));
  assert.strictEqual(reloads, 1, 'invalid ticket must not reload');
  assert.ok(status.textContent.includes('ticket'), 'invalid ticket error must be visible: ' + status.textContent);
  console.log('PLUGIN_UI_TICKET_RELOAD_JS_TEST_OK');
})().catch((e) => { console.error(e && e.stack || e); process.exit(1); });
`

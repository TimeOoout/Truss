// 本文件（local_auth_test.go）：0117 app.Config.RequireLocalAuth 到 HTTP 层的透传回归。
//
// truss: v2.7.11-alpha
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func startLocalAuthTestApp(t *testing.T, requireLocalAuth bool) string {
	t.Helper()
	// 让 datadir.Ensure 新建目录（而不是复用带继承 ACL 的 t.TempDir 根目录），
	// 与 `truss serve -data <workspace>/.truss` 的真实路径一致。
	dataDir := filepath.Join(t.TempDir(), ".truss")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	ready := make(chan string, 1)
	go func() {
		done <- Run(ctx, Config{
			Addr:             "127.0.0.1:0",
			Version:          "v-test",
			DataDir:          dataDir,
			RequireLocalAuth: requireLocalAuth,
			OnReady: func(addr string) error {
				ready <- addr
				return nil
			},
		})
	}()
	var addr string
	select {
	case addr = <-ready:
	case err := <-done:
		cancel()
		t.Fatalf("app.Run exited before ready: %v", err)
	case <-time.After(15 * time.Second):
		cancel()
		t.Fatal("app.Run did not become ready")
	}
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("app.Run after cancel: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Errorf("app.Run did not stop")
		}
	})
	return addr
}

func TestAppRequireLocalAuthWiring(t *testing.T) {
	for _, require := range []bool{false, true} {
		t.Run(fmt.Sprintf("requireLocalAuth=%v", require), func(t *testing.T) {
			addr := startLocalAuthTestApp(t, require)
			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Get("http://" + addr + "/v1/workbench/me")
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if require {
				if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
					t.Fatalf("strict app must require login: %d cookies=%v body=%s", resp.StatusCode, resp.Cookies(), body)
				}
				return
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("default app must auto-login local /me: %d body=%s", resp.StatusCode, body)
			}
			var me struct {
				OK          bool   `json:"ok"`
				CSRF        string `json:"csrf"`
				LocalNoAuth bool   `json:"localNoAuth"`
			}
			if err := json.Unmarshal(body, &me); err != nil {
				t.Fatalf("decode /me: %v body=%s", err, body)
			}
			var wbCookie *http.Cookie
			for _, c := range resp.Cookies() {
				if c.Name == "truss_workbench" {
					wbCookie = c
				}
			}
			if !me.OK || me.CSRF == "" || !me.LocalNoAuth || wbCookie == nil || !wbCookie.HttpOnly {
				t.Fatalf("default app /me response/cookie wrong: body=%s cookie=%+v", body, wbCookie)
			}
			req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/v1/workbench/snapshot", nil)
			req.AddCookie(wbCookie)
			snapResp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			snapBody, _ := io.ReadAll(snapResp.Body)
			snapResp.Body.Close()
			if snapResp.StatusCode != http.StatusOK {
				t.Fatalf("auto-created session must authorize snapshot: %d %s", snapResp.StatusCode, snapBody)
			}
		})
	}
}

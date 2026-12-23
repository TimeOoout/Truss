// 本文件（sdk_event_depth_test.go）：CR-363 Python SDK 事件分支调用深度回归。
//
// truss: v2.5.9-alpha

package pysdk

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func usablePython3(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{os.Getenv("TRUSS_PYTHON"), "python3", "python"} {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		path, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		out, err := exec.Command(path, "-c", "import sys; print(sys.version_info[0])").Output()
		if err == nil && strings.TrimSpace(string(out)) == "3" {
			return path
		}
	}
	t.Skip("没有可用的 Python 3 解释器")
	return ""
}

func TestPythonSDKEventHandlerCarriesCallDepth(t *testing.T) {
	py := usablePython3(t)
	headerCh := make(chan string, 1)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/bus/publish" {
			select {
			case headerCh <- r.Header.Get("X-Truss-Call-Depth"):
			default:
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":null}`))
	}))
	defer host.Close()

	script := `
import truss_sdk as sdk

def on_event(data):
    sdk.publish("self-topic", data)

sdk._event_handlers["self-topic"] = [on_event]
sdk.serve(sdk.Plugin(name="depth-test", tools=[]))
`
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(py, "-c", script)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"TRUSS_HOST_ADDR="+strings.TrimPrefix(host.URL, "http://"),
		"TRUSS_HOST_TOKEN=test",
		"TRUSS_INSECURE=1",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	addrCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		sent := false
		for sc.Scan() {
			line := sc.Text()
			if !sent && strings.HasPrefix(line, "TRUSS_ADDR=") {
				addrCh <- strings.TrimPrefix(line, "TRUSS_ADDR=")
				sent = true
			}
		}
	}()
	var addr string
	select {
	case addr = <-addrCh:
	case <-time.After(10 * time.Second):
		t.Fatal("Python SDK 未输出 TRUSS_ADDR")
	}
	body, _ := json.Marshal(map[string]any{
		"method": "__truss_event",
		"data":   map[string]any{"topic": "self-topic", "data": map[string]any{"x": 1}},
	})
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/call", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Call-Depth", "2")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Python SDK event call status=%d", resp.StatusCode)
	}
	select {
	case got := <-headerCh:
		if got != "2" {
			t.Fatalf("event handler publish X-Truss-Call-Depth=%q want 2", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("event handler 未把 publish 发回宿主")
	}
}

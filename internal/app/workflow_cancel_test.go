// 本文件（workflow_cancel_test.go）：0101 Slice 1 runHost 取消回调与 root 级取消注册表接线。
//
// truss: v2.7.0-beta

package app

import (
	"testing"
)

func TestRunHostWiresCancelCallbacksThroughRootStack(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = t.TempDir()
	st.runsDir = t.TempDir()
	svc := st.runHost(false)
	if svc.RegisterCancel == nil || svc.UnregisterCancel == nil {
		t.Fatal("runHost must wire cancellation callbacks")
	}
	canceled := false
	svc.RegisterCancel("run-wire", func() { canceled = true })
	if err := st.cancelRun("run-wire"); err != nil || !canceled {
		t.Fatalf("cancelRun through host wiring: canceled=%v err=%v", canceled, err)
	}
	svc.UnregisterCancel("run-wire")
	if err := st.cancelRun("run-wire"); err == nil {
		t.Fatal("completed/unregistered run must not report cancellation success")
	}
}

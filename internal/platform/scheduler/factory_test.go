package scheduler

import (
	"context"
	"errors"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// TestFactoryFailureDoesNotPanic 验证构造阶段失败时不会 nil 解引用（CR-049 回归）。
func TestFactoryFailureDoesNotPanic(t *testing.T) {
	boom := errors.New("运行时创建失败")

	s, err := New([]*manifest.Manifest{mk("a"), mk("b")},
		func(m *manifest.Manifest) (runtime.Runtime, error) {
			if m.Declared.Name == "a" {
				return nil, boom
			}
			return &fake{id: m.Declared.Name}, nil
		},
		WithContinueOnError(),
	)
	if err != nil {
		t.Fatalf("continueOnErr 下 New 不应失败: %v", err)
	}

	err = s.Start(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Start 应返回构造失败的原因，实际: %v", err)
	}

	// 坏的那个标记为 failed，好的那个应当 running。
	states := map[string]State{}
	for _, st := range s.Status() {
		states[st.ID] = st.State
	}
	if states["a@1.0.0"] != StateFailed {
		t.Fatalf("a 应为 failed，实际 %v", states["a@1.0.0"])
	}
	if states["b@1.0.0"] != StateRunning {
		t.Fatalf("b 应正常启动，实际 %v", states["b@1.0.0"])
	}
	_ = s.Stop(context.Background())
}

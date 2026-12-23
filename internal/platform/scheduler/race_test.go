package scheduler

import (
	"context"
	"errors"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// TestStopDuringStart 验证停止之后，进行中的启动不会把实例重新置为 running（CR-029）。
func TestStopDuringStart(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	f := &fake{
		id: "a",
		onStart: func(ctx context.Context) error {
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}

	s, err := New([]*manifest.Manifest{mk("a")},
		func(m *manifest.Manifest) (runtime.Runtime, error) { return f, nil },
		WithStartTimeout(0),
	)
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- s.Start(context.Background()) }()

	<-entered // 启动已经进入，但还没返回
	if err := s.Stop(context.Background()); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}
	close(release) // 放行启动

	if err := <-errCh; !errors.Is(err, ErrStopped) {
		t.Fatalf("停止后启动应返回 ErrStopped，实际: %v", err)
	}
	for _, st := range s.Status() {
		if st.State == StateRunning {
			t.Fatalf("停止后实例不应是 running: %+v", st)
		}
	}
}

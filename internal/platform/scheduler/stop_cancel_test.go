package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// CR-198 回归：Stop 必须在拿 openMu 之前取消正在 Start 的插件，且不需要调用方放行。
func TestStopCancelsInFlightStartWithoutRelease(t *testing.T) {
	entered := make(chan struct{})
	f := &fake{
		id: "a",
		onStart: func(ctx context.Context) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		},
	}
	s, err := New([]*manifest.Manifest{mk("a")},
		func(*manifest.Manifest) (runtime.Runtime, error) { return f, nil },
		WithStartTimeout(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}
	startErr := make(chan error, 1)
	go func() { startErr <- s.Start(context.Background()) }()
	<-entered

	stopErr := make(chan error, 1)
	go func() { stopErr <- s.Stop(context.Background()) }()
	select {
	case err := <-stopErr:
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stop 被 Start 阻塞（CR-198 回归）")
	}
	select {
	case err := <-startErr:
		if !errors.Is(err, ErrStopped) {
			t.Fatalf("Start error = %v, want ErrStopped", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start 未被取消")
	}
}

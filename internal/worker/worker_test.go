package worker

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type fakeProcessor struct {
	count int64
	err   error
	calls int
}

func (f *fakeProcessor) ProcessPending(_ context.Context) (int64, error) {
	f.calls++
	return f.count, f.err
}

func TestNewDefaultsInterval(t *testing.T) {
	w := New(&fakeProcessor{}, 0, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	require.Equal(t, 5*time.Minute, w.interval)
}

func TestNewKeepsPositiveInterval(t *testing.T) {
	w := New(&fakeProcessor{}, 10*time.Second, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	require.Equal(t, 10*time.Second, w.interval)
}

func TestRunStopsOnContextCancel(t *testing.T) {
	p := &fakeProcessor{}
	w := New(p, time.Hour, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after context cancel")
	}
}

func TestRunCallsProcessorOnTick(t *testing.T) {
	p := &fakeProcessor{count: 2}
	w := New(p, 20*time.Millisecond, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	w.Run(ctx)
	require.GreaterOrEqual(t, p.calls, 1)
}

func TestRunLogsErrorFromProcessor(t *testing.T) {
	p := &fakeProcessor{err: errors.New("db down")}
	w := New(p, 20*time.Millisecond, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	// should not panic even when processor returns error
	w.Run(ctx)
	require.GreaterOrEqual(t, p.calls, 1)
}

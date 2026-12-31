package worker

import (
	"context"
	"log/slog"
	"time"
)

type Processor interface {
	ProcessPending(context.Context) (int64, error)
}
type Worker struct {
	processor Processor
	interval  time.Duration
	logger    *slog.Logger
}

func New(processor Processor, interval time.Duration, logger *slog.Logger) *Worker {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	return &Worker{processor: processor, interval: interval, logger: logger}
}
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.logger.Info("order worker stopped")
			return
		case <-ticker.C:
			w.runOnce(ctx)
		}
	}
}
func (w *Worker) runOnce(ctx context.Context) {
	count, err := w.processor.ProcessPending(ctx)
	if err != nil {
		w.logger.Error("failed to process pending orders", "error", err)
		return
	}
	w.logger.Info("pending orders processed", "count", count)
}

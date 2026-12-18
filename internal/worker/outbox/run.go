package outbox

import (
	"context"
	"fmt"
	"runtime/debug"
)

func (w *Worker) Run(ctx context.Context, ticker Ticker) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticker.C():
			if !ok {
				return
			}
			if ctx.Err() != nil {
				return
			}

			w.processSafely(ctx)
		}
	}
}

func (w *Worker) processSafely(ctx context.Context) {
	defer func() {
		if value := recover(); value != nil {
			w.logger.ErrorContext(ctx, "outbox worker panic recovered",
				"panic", fmt.Sprint(value),
				"stack", string(debug.Stack()),
			)
		}
	}()

	if err := w.ProcessBatch(ctx); err != nil && ctx.Err() == nil {
		w.logger.ErrorContext(ctx, "process outbox batch", "error", err)
	}
}

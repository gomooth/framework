package console

import (
	"log/slog"
	"os"

	"github.com/gomooth/framework/logger/internal/sampling"
	"github.com/gomooth/framework/logger/internal/trace"
	"github.com/gomooth/framework/logger/internal/types"
)

// New 创建控制台日志器。
func New(opts ...func(*types.Option)) *slog.Logger {
	cnf := types.DefaultOption()
	for _, opt := range opts {
		opt(cnf)
	}

	handlerOpts := &slog.HandlerOptions{Level: cnf.Level}
	var handler slog.Handler
	switch cnf.Format {
	case types.LogFormatJson:
		handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	default:
		handler = slog.NewTextHandler(os.Stdout, handlerOpts)
	}

	// 采样（在 trace.Injector 之前，避免对将被丢弃的日志注入 trace）
	if cnf.Sampling != nil && len(cnf.Sampling.LevelRates) > 0 {
		handler = sampling.New(handler, sampling.Config{
			LevelRates:      cnf.Sampling.LevelRates,
			BurstMultiplier: cnf.Sampling.BurstMultiplier,
			SummaryInterval: cnf.Sampling.SummaryInterval,
		})
	}

	// 注入 trace_id / span_id
	handler = &trace.Injector{Next: handler}

	return slog.New(handler)
}

package authn

import (
	"context"
	"log/slog"
)

// slogError logs at error level, preferring the logger carried by the context so
// the message keeps the request correlation attributes.
func slogError(ctx context.Context, msg string, args ...any) {
	logger := loggerFrom(ctx)
	logger.Error(msg, args...)
}

// slogWarn logs at warning level, preferring the logger carried by the context.
func slogWarn(ctx context.Context, msg string, args ...any) {
	logger := loggerFrom(ctx)
	logger.Warn(msg, args...)
}

// loggerFrom returns the logger stored in the context, or the default one when
// the context carries none.
func loggerFrom(ctx context.Context) *slog.Logger {
	if logger := LoggerFrom(ctx); logger != nil {
		return logger
	}
	return slog.Default()
}

// loggerKey types the context key holding the request logger, so it cannot
// collide with a key set by another package.
type loggerKey struct{}

// WithLogger returns a context carrying the given logger. A nil logger is
// ignored, so the context keeps whatever it already carried.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	if logger == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerKey{}, logger)
}

// LoggerFrom returns the logger carried by the context, or nil when there is none.
func LoggerFrom(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return nil
	}
	logger, _ := ctx.Value(loggerKey{}).(*slog.Logger)
	return logger
}

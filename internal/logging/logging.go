package logging

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	azlog "github.com/Azure/azure-sdk-for-go/sdk/azcore/log"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

// Setup installs the default logger: JSON to <dir>/ja-service-bus-ui.log (append) and
// text to stderr. It returns the log path. If the file cannot be opened, only
// stderr logging is used.
func Setup(dir string) string {
	defer forwardAzureAuthLogs()
	stderr := slog.NewTextHandler(os.Stderr, nil)
	path := filepath.Join(dir, "ja-service-bus-ui.log")

	if err := os.MkdirAll(dir, 0o700); err == nil {
		if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			slog.SetDefault(slog.New(fanout{slog.NewJSONHandler(f, nil), stderr}))
			return path
		}
	}
	slog.SetDefault(slog.New(stderr))
	slog.Warn("log file unavailable, logging to stderr only", "path", path)
	return ""
}

type fanout []slog.Handler

func (f fanout) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range f {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (f fanout) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, h := range f {
		if h.Enabled(ctx, r.Level) {
			errs = append(errs, h.Handle(ctx, r.Clone()))
		}
	}
	return errors.Join(errs...)
}

func (f fanout) WithAttrs(a []slog.Attr) slog.Handler {
	out := make(fanout, len(f))
	for i, h := range f {
		out[i] = h.WithAttrs(a)
	}
	return out
}

func (f fanout) WithGroup(n string) slog.Handler {
	out := make(fanout, len(f))
	for i, h := range f {
		out[i] = h.WithGroup(n)
	}
	return out
}

// forwardAzureAuthLogs surfaces azidentity's reasons for silent token failures,
// which its returned errors omit. These events carry no tokens.
func forwardAzureAuthLogs() {
	azlog.SetEvents(azidentity.EventAuthentication)
	azlog.SetListener(func(_ azlog.Event, msg string) {
		slog.Info("azidentity", "msg", msg)
	})
}

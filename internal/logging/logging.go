package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var logger *slog.Logger

// Init configures the global logger. If debug is true, logs are written as JSON
// lines to the specified logDir (or ~/.tfui/logs if empty). If debug is false,
// all logs are discarded.
func Init(debug bool, version, dir, binary, logDir string) {
	if !debug {
		logger = InitWithWriter(io.Discard, false, version, dir, binary)
		return
	}

	if logDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			logger = InitWithWriter(io.Discard, false, version, dir, binary)
			return
		}
		logDir = filepath.Join(home, ".tfui", "logs")
	}

	if err := os.MkdirAll(logDir, 0o700); err != nil {
		logger = InitWithWriter(io.Discard, false, version, dir, binary)
		return
	}

	logPath := filepath.Join(logDir, "session.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		err = emptyPrivately(f)
	}
	if err != nil {
		_ = f.Close()
		logger = InitWithWriter(io.Discard, false, version, dir, binary)
		return
	}

	logger = InitWithWriter(f, true, version, dir, binary)
}

func emptyPrivately(f *os.File) error {
	info, err := f.Stat()
	// A device or a pipe is not ours to chmod.
	if err == nil && info.Mode().IsRegular() {
		if err = f.Chmod(0o600); err == nil {
			err = f.Truncate(0)
		}
	}
	return err
}

// InitWithWriter creates a configured logger writing to the given writer.
// If debug is true, the handler is set to LevelDebug and session metadata is
// logged. Returns the configured logger without modifying global state.
func InitWithWriter(w io.Writer, debug bool, version, dir, binary string) *slog.Logger {
	opts := &slog.HandlerOptions{ReplaceAttr: firstLineOfError}
	if debug {
		opts.Level = slog.LevelDebug
	}

	handler := slog.NewJSONHandler(w, opts)
	l := slog.New(handler)

	if debug {
		l.Info("session.start",
			"version", version,
			"os", runtime.GOOS,
			"dir", dir,
			"binary", binary,
		)
	}

	return l
}

// firstLineOfError cuts an error at its first line break: terraform's output follows
// it, and can quote a variable's value.
func firstLineOfError(_ []string, attr slog.Attr) slog.Attr {
	if attr.Key == "error" && attr.Value.Kind() == slog.KindString {
		line, _, _ := strings.Cut(attr.Value.String(), "\n")
		attr.Value = slog.StringValue(line)
	}
	return attr
}

// Logger returns the global logger instance. If Init has not been called, it
// returns a discard logger to avoid nil panics.
func Logger() *slog.Logger {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return logger
}

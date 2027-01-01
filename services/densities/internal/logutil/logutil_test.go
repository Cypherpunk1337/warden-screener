package logutil

import (
	"log/slog"
	"testing"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want slog.Level
	}{
		{name: "default empty", raw: "", want: slog.LevelInfo},
		{name: "info", raw: "INFO", want: slog.LevelInfo},
		{name: "info lowercase", raw: "info", want: slog.LevelInfo},
		{name: "debug", raw: "DEBUG", want: slog.LevelDebug},
		{name: "warn", raw: "WARN", want: slog.LevelWarn},
		{name: "warning", raw: "warning", want: slog.LevelWarn},
		{name: "error", raw: "ERROR", want: slog.LevelError},
		{name: "invalid falls back to info", raw: "noise", want: slog.LevelInfo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseLevel(tt.raw); got != tt.want {
				t.Fatalf("ParseLevel(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

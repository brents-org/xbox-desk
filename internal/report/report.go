package report

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	errKey    = "err"
	tailBytes = 4 << 10
)

type Start func(command []string, stdin []byte) error

type Reporter struct {
	Command     []string
	RepeatAfter time.Duration
	App         string
	Version     string
	LogPath     string
	Now         func() time.Time
	Start       Start

	mu   sync.Mutex
	sent map[string]time.Time
}

func (r *Reporter) Report(summary string) bool {
	if r == nil || len(r.Command) == 0 || r.Start == nil {
		return false
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	at := now()

	r.mu.Lock()
	if last, ok := r.sent[summary]; ok && at.Sub(last) < r.RepeatAfter {
		r.mu.Unlock()
		return false
	}
	if r.sent == nil {
		r.sent = map[string]time.Time{}
	}
	r.sent[summary] = at
	r.mu.Unlock()

	return r.Start(r.Command, []byte(r.text(summary, at))) == nil
}

func (r *Reporter) text(summary string, at time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s logged an error at %s.\n\n%s\n", r.App, r.Version, at.Format(time.RFC3339), summary)
	if r.LogPath != "" {
		fmt.Fprintf(&b, "\nLog file: %s\n", r.LogPath)
		if tail := Tail(r.LogPath, tailBytes); tail != "" {
			fmt.Fprintf(&b, "Last lines:\n%s\n", tail)
		}
	}
	return b.String()
}

func Tail(path string, n int64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	start := max(info.Size()-n, 0)
	data, err := io.ReadAll(io.NewSectionReader(file, start, info.Size()-start))
	if err != nil {
		return ""
	}
	text := string(data)
	if start > 0 {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}
	return strings.TrimRight(text, "\n")
}

type Handler struct {
	slog.Handler
	Reporter *Reporter
	Skip     func(error) bool
	attrs    []slog.Attr
}

func (h Handler) Handle(ctx context.Context, record slog.Record) error {
	handleErr := h.Handler.Handle(ctx, record)
	if record.Level < slog.LevelWarn {
		return handleErr
	}

	var cause error
	parts := []string{record.Message}
	add := func(attr slog.Attr) bool {
		if e, ok := attr.Value.Any().(error); ok && attr.Key == errKey {
			cause = e
		}
		parts = append(parts, attr.String())
		return true
	}
	for _, attr := range h.attrs {
		add(attr)
	}
	record.Attrs(add)
	if cause != nil && (h.Skip == nil || !h.Skip(cause)) {
		h.Reporter.Report(strings.Join(parts, " "))
	}
	return handleErr
}

func (h Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.Handler = h.Handler.WithAttrs(attrs)
	h.attrs = append(h.attrs[:len(h.attrs):len(h.attrs)], attrs...)
	return h
}

func (h Handler) WithGroup(name string) slog.Handler {
	h.Handler = h.Handler.WithGroup(name)
	return h
}

func Is(targets ...error) func(error) bool {
	var skip func(error) bool
	skip = func(err error) bool {
		for _, target := range targets {
			if matches(err, target) {
				return true
			}
		}
		switch wrapped := err.(type) {
		case interface{ Unwrap() []error }:
			parts := wrapped.Unwrap()
			for _, part := range parts {
				if !skip(part) {
					return false
				}
			}
			return len(parts) > 0
		case interface{ Unwrap() error }:
			inner := wrapped.Unwrap()
			return inner != nil && skip(inner)
		}
		return false
	}
	return skip
}

func matches(err, target error) bool {
	if err == target {
		return true
	}
	custom, ok := err.(interface{ Is(error) bool })
	return ok && custom.Is(target)
}

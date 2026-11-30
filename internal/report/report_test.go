package report

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type recorder struct {
	commands [][]string
	inputs   []string
}

func (r *recorder) start(command []string, stdin []byte) error {
	r.commands = append(r.commands, command)
	r.inputs = append(r.inputs, string(stdin))
	return nil
}

func newReporter(rec *recorder, now *time.Time) *Reporter {
	return &Reporter{
		Command:     []string{"hook.exe", "--app"},
		RepeatAfter: time.Hour,
		App:         "xbox-desk",
		Version:     "1.2.3",
		Now:         func() time.Time { return *now },
		Start:       rec.start,
	}
}

func TestReportSendsEachSummaryOncePerWindow(t *testing.T) {
	rec := &recorder{}
	now := time.Date(2026, 11, 28, 21, 0, 0, 0, time.UTC)
	r := newReporter(rec, &now)

	if !r.Report("update err=boom") {
		t.Fatal("first report not sent")
	}
	if r.Report("update err=boom") {
		t.Fatal("repeat inside the window was sent")
	}
	if !r.Report("switch err=other") {
		t.Fatal("a different summary was held back")
	}
	now = now.Add(time.Hour)
	if !r.Report("update err=boom") {
		t.Fatal("repeat after the window was held back")
	}

	if len(rec.commands) != 3 || rec.commands[0][0] != "hook.exe" {
		t.Fatalf("commands %v", rec.commands)
	}
	if !strings.HasPrefix(rec.inputs[0], "xbox-desk 1.2.3 logged an error at 2026-11-28T21:00:00Z.\n\nupdate err=boom\n") {
		t.Fatalf("input %q", rec.inputs[0])
	}
}

func TestReportWithoutCommandDoesNothing(t *testing.T) {
	rec := &recorder{}
	now := time.Now()
	r := newReporter(rec, &now)
	r.Command = nil
	if r.Report("x") || len(rec.commands) != 0 {
		t.Fatal("reported without a command")
	}
	var unset *Reporter
	if unset.Report("x") {
		t.Fatal("nil reporter reported")
	}
}

func TestReportIncludesTheLogTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	body := strings.Repeat("filler line\n", 1000) + "level=WARN msg=update err=boom\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	now := time.Now()
	r := newReporter(rec, &now)
	r.LogPath = path

	r.Report("update err=boom")

	input := rec.inputs[0]
	if !strings.Contains(input, "Log file: "+path) || !strings.HasSuffix(input, "level=WARN msg=update err=boom\n") {
		t.Fatalf("input %q", input)
	}
	if !strings.Contains(input, "Last lines:\nfiller line\n") {
		t.Fatal("tail does not start at a line boundary")
	}
}

func TestTailOfAShortOrMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "short.log")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Tail(path, 1024); got != "one\ntwo" {
		t.Fatalf("got %q", got)
	}
	if got := Tail(filepath.Join(t.TempDir(), "absent"), 1024); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestHandlerReportsWarningsWithAnError(t *testing.T) {
	skipped := errors.New("not signed in")
	rec := &recorder{}
	now := time.Now()
	var out bytes.Buffer
	logger := slog.New(Handler{
		Handler:  slog.NewTextHandler(&out, nil),
		Reporter: newReporter(rec, &now),
		Skip:     Is(skipped),
	})

	logger.Info("started", "err", errors.New("info is ignored"))
	logger.Warn("hotkey", "chord", "Ctrl+Alt+F9")
	logger.Warn("switch", "err", skipped)
	logger.With("mode", "Xbox").Warn("switch", "err", errors.New("ddc failed"))
	logger.Error("update", "err", errors.New("404"))

	if len(rec.inputs) != 2 {
		t.Fatalf("reports %q", rec.inputs)
	}
	if !strings.Contains(rec.inputs[0], "\nswitch mode=Xbox err=ddc failed\n") || !strings.Contains(rec.inputs[1], "\nupdate err=404\n") {
		t.Fatalf("reports %q", rec.inputs)
	}
	if strings.Count(out.String(), "\n") != 5 {
		t.Fatalf("not every record reached the wrapped handler:\n%s", out.String())
	}
}

func TestIsSkipsAJoinedErrorOnlyWhenEveryPartIsSkipped(t *testing.T) {
	signedOut := errors.New("not signed in")
	unreachable := errors.New("push channel is stale")
	skip := Is(signedOut, unreachable)

	console := fmt.Errorf("xbox WakeUp: %w", fmt.Errorf("ErrorCallingWNS: %w", unreachable))
	monitor := fmt.Errorf("monitor: %w", errors.New("ddc failed"))

	if !skip(errors.Join(console)) || !skip(errors.Join(console, signedOut)) {
		t.Fatal("an error made only of skipped causes was reported")
	}
	if skip(errors.Join(monitor, console)) || skip(fmt.Errorf("switch: %w", errors.Join(console, monitor))) {
		t.Fatal("a skipped cause hid the monitor failure joined to it")
	}
	if skip(errors.New("ddc failed")) || skip(errors.Join()) {
		t.Fatal("an unrelated error was skipped")
	}
}

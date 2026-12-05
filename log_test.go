package timber

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/muesli/termenv"
)

func TestFormat(t *testing.T) {
	// Use a fixed time format (ISO 8601) without spaces to simplify parsing.
	const layout = "2006-01-02T15:04:05Z07:00"

	// Update the global logger's time configuration.
	globalLogger.mutex.Lock()
	globalLogger.timeFormat = layout
	globalLogger.timezone = time.UTC
	globalLogger.mutex.Unlock()

	level := Level{renderedMsg: "TEST"}
	args := []any{"hello", "world"}
	output := formatLog(level, args...)

	parts := strings.SplitN(output.String(), " ", 3)
	if len(parts) != 3 {
		t.Fatalf("expected output to have 3 parts, got %d: %q", len(parts), output)
	}

	// Validate timestamp.
	if _, err := time.Parse(layout, parts[0]); err != nil {
		t.Errorf("timestamp %q is not valid: %v", parts[0], err)
	}

	// Validate level and message.
	if parts[1] != "TEST" {
		t.Errorf("expected log level to be %q, got %q", "TEST", parts[1])
	}
	if parts[2] != "hello world" {
		t.Errorf("expected message to be %q, got %q", "hello world", parts[2])
	}
}

func TestStackTraceLogging(t *testing.T) {
	// Capture err logger output and force stack printing.
	var buf bytes.Buffer

	globalLogger.mutex.Lock()
	oldShowStack := globalLogger.showErrorStack
	globalLogger.showErrorStack = true
	globalLogger.mutex.Unlock()
	ErrOut(&buf)

	// Emit a non-fatal log so the process keeps running.
	ErrorMsg("unit-test")

	// Restore globals.
	globalLogger.mutex.Lock()
	globalLogger.showErrorStack = oldShowStack
	globalLogger.mutex.Unlock()
	ErrOut(os.Stderr)

	out := buf.String()
	parts := strings.SplitN(out, "\n", 2)
	if len(parts) < 2 {
		t.Fatalf("expected a newline then stack trace, got:\n%s", out)
	}
	trace := strings.TrimRight(parts[1], "\n")
	if trace == "" {
		t.Fatalf("expected non-empty stack trace, got empty")
	}

	lines := strings.Split(trace, "\n")
	if len(lines) == 0 {
		t.Fatalf("expected at least one stack frame, got none")
	}

	// Formats:
	// - Non-last lines: "<n>. <func>() [<file>:<line>]"
	// - Last line:      "<n>. <func>()"
	withSite := regexp.MustCompile(`^\d+\. .+\(\) \[(.+):(\d+)\]$`)
	noSite := regexp.MustCompile(`^\d+\. .+\(\)$`)

	// Check numbering + per-line format
	for i, ln := range lines {
		want := strconv.Itoa(i+1) + ". "
		if !strings.HasPrefix(ln, want) {
			t.Fatalf("expected frame %d to start with %q, got %q", i+1, want, ln)
		}

		if i < len(lines)-1 {
			m := withSite.FindStringSubmatch(ln)
			if m == nil {
				t.Fatalf("expected frame %d to include file:line, got %q", i+1, ln)
			}
			// Optional sanity: file should look like a Go file
			if !strings.HasSuffix(m[1], ".go") && !strings.Contains(m[1], ".go/") &&
				!strings.Contains(m[1], ".go:") {
				t.Fatalf("expected a .go file path in frame %d, got %q", i+1, m[1])
			}
		} else {
			if !noSite.MatchString(ln) {
				t.Fatalf("expected last frame to omit [file:line], got %q", ln)
			}
		}
	}

	foundTestCaller := false
	maxCheck := len(lines) - 1 // exclude the last frame (no [file:line])
	for i := range maxCheck {
		if strings.Contains(lines[i], "_test.go:") {
			foundTestCaller = true
			break
		}
	}
	if !foundTestCaller {
		t.Fatalf("expected at least one frame to reference a _test.go call site, got:\n%s", trace)
	}

	// The last two runtime frames should have been trimmed.
	if strings.Contains(trace, "runtime.goexit") {
		t.Fatalf("expected runtime.goexit to be trimmed from the trace:\n%s", trace)
	}
	if strings.Contains(trace, "runtime.main") {
		t.Fatalf("expected runtime.main to be trimmed from the trace:\n%s", trace)
	}
}

func TestOutRedirects(t *testing.T) {
	var normal, errs bytes.Buffer
	Out(&normal)
	ErrOut(&errs)
	t.Cleanup(func() {
		Out(os.Stdout)
		ErrOut(os.Stderr)
	})

	Done("to-normal")
	ErrorMsg("to-err")

	if !strings.Contains(normal.String(), "to-normal") {
		t.Errorf("expected Out writer to receive normal log, got %q", normal.String())
	}
	if !strings.Contains(errs.String(), "to-err") {
		t.Errorf("expected ErrOut writer to receive error log, got %q", errs.String())
	}
	if strings.Contains(normal.String(), "to-err") || strings.Contains(errs.String(), "to-normal") {
		t.Errorf("logs went to the wrong writer: normal=%q err=%q", normal.String(), errs.String())
	}
}

func TestColorsFollowOutput(t *testing.T) {
	forceColor := func() {
		globalLogger.mutex.Lock()
		globalLogger.normalOutput.renderer.SetColorProfile(termenv.TrueColor)
		globalLogger.errOutput.renderer.SetColorProfile(termenv.TrueColor)
		globalLogger.mutex.Unlock()
		SetLevels(GetLevels())
	}
	const escape = "\x1b["

	forceColor()
	var normal, errs bytes.Buffer
	Out(&normal)
	ErrOut(&errs)
	t.Cleanup(func() {
		Out(os.Stdout)
		ErrOut(os.Stderr)
	})

	Done("plain")
	ErrorMsg("plain")
	if strings.Contains(normal.String(), escape) {
		t.Errorf("expected no color codes for a non-terminal Out writer, got %q", normal.String())
	}
	if strings.Contains(errs.String(), escape) {
		t.Errorf("expected no color codes for a non-terminal ErrOut writer, got %q", errs.String())
	}

	normal.Reset()
	errs.Reset()
	forceColor()

	Done("colored")
	ErrorMsg("colored")
	if !strings.Contains(normal.String(), escape) {
		t.Errorf("expected color codes when the Out writer supports color, got %q", normal.String())
	}
	if !strings.Contains(errs.String(), escape) {
		t.Errorf("expected color codes when the ErrOut writer supports color, got %q", errs.String())
	}
}

func TestSinceUsesOwnLevel(t *testing.T) {
	var buf bytes.Buffer
	Out(&buf)
	t.Cleanup(func() { Out(os.Stdout) })

	levels := GetLevels()
	tests := []struct {
		name  string
		log   func(time.Time, ...any)
		level Level
	}{
		{"DebugSince", DebugSince, levels.Debug},
		{"InfoSince", InfoSince, levels.Info},
		{"DoneSince", DoneSince, levels.Done},
		{"WarningSince", WarningSince, levels.Warning},
	}

	for _, tt := range tests {
		buf.Reset()
		tt.log(time.Now(), "msg")
		if !strings.Contains(buf.String(), tt.level.Message) {
			t.Errorf("%s: expected level %q in output, got %q", tt.name, tt.level.Message, buf.String())
		}
	}
}

func TestFatalSinceExits(t *testing.T) {
	const exitCode = 3
	tests := map[string]func(){
		"FatalSince":    func() { FatalSince(errors.New("boom"), time.Now(), "msg") },
		"FatalMsgSince": func() { FatalMsgSince(time.Now(), "msg") },
	}

	if name := os.Getenv("TIMBER_FATAL_TEST"); name != "" {
		FatalExitCode(exitCode)
		ShowErrorStack(true)
		ShowFatalStack(false)
		tests[name]()
		return
	}

	for name := range tests {
		t.Run(name, func(t *testing.T) {
			var stderr bytes.Buffer
			cmd := exec.Command(os.Args[0], "-test.run=^TestFatalSinceExits$")
			cmd.Env = append(os.Environ(), "TIMBER_FATAL_TEST="+name)
			cmd.Stderr = &stderr
			err := cmd.Run()

			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != exitCode {
				t.Fatalf("expected exit code %d, got %v", exitCode, err)
			}
			if !strings.Contains(stderr.String(), "FATAL") {
				t.Errorf("expected a FATAL log, got %q", stderr.String())
			}
			if strings.Contains(stderr.String(), ".go:") {
				t.Errorf("expected no stack trace with ShowFatalStack(false), got %q", stderr.String())
			}
		})
	}
}

func TestStackStartsAtPublicFunction(t *testing.T) {
	var buf bytes.Buffer
	ErrOut(&buf)
	ShowErrorStack(true)
	t.Cleanup(func() { ErrOut(os.Stderr) })

	err := errors.New("boom")
	tests := []struct {
		name string
		log  func()
	}{
		{"Error", func() { Error(err, "msg") }},
		{"ErrorMsg", func() { ErrorMsg("msg") }},
		{"Errorf", func() { Errorf(err, "msg %d", 1) }},
		{"ErrorMsgf", func() { ErrorMsgf("msg %d", 1) }},
		{"ErrorSince", func() { ErrorSince(err, time.Now(), "msg") }},
		{"ErrorMsgSince", func() { ErrorMsgSince(time.Now(), "msg") }},
	}

	for _, tt := range tests {
		buf.Reset()
		tt.log()
		want := "1. go.mattglei.ch/timber." + tt.name + "() "
		if !strings.Contains(buf.String(), want) {
			t.Errorf("%s: expected stack trace to start with %q, got:\n%s", tt.name, want, buf.String())
		}
	}
}

func TestSinceDoesNotModifyArgs(t *testing.T) {
	var buf bytes.Buffer
	Out(&buf)
	ErrOut(&buf)
	t.Cleanup(func() {
		Out(os.Stdout)
		ErrOut(os.Stderr)
	})

	tests := []struct {
		name string
		log  func(...any)
	}{
		{"DoneSince", func(v ...any) { DoneSince(time.Now(), v...) }},
		{"ErrorSince", func(v ...any) { ErrorSince(errors.New("boom"), time.Now(), v...) }},
	}

	for _, tt := range tests {
		backing := []any{"msg", "untouched"}
		tt.log(backing[:1]...)
		if backing[1] != "untouched" {
			t.Errorf("%s: overwrote the caller's slice, got %q", tt.name, backing[1])
		}
	}
}

func TestGetLevelsConcurrent(t *testing.T) {
	levels := GetLevels()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 100 {
			SetLevels(levels)
		}
	}()
	go func() {
		defer wg.Done()
		for range 100 {
			GetLevels()
		}
	}()
	wg.Wait()
}

package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestRun_ErrorExit_ReturnsCombinedOutput(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	result := runScript(t, runner, "printf out; printf err >&2; exit 7")
	if result.State != jobs.Failed || result.ExitCode != 7 || result.Output != "outerr" {
		t.Fatal("invalid failure result")
	}
}

func TestRun_NoExecutable_ReturnsFailure(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	result := runScript(t, runner, "/nonexistent/async-tasks-test")
	if result.State != jobs.Failed || result.ExitCode != 127 {
		t.Fatal("missing command did not fail")
	}
}

func TestRun_LargeOutput_LimitsCapture(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	result := runScript(t, runner, "printf '%20000s' x")
	if result.State != jobs.Finished || len(result.Output) != 16384 || !result.Truncated {
		t.Fatal("invalid capture limit")
	}
}

func TestRun_ExceededDeadline_StopsCommand(t *testing.T) {
	runner := Runner{Timeout: 50 * time.Millisecond}
	result := runScript(t, runner, "/usr/bin/yes")
	if result.State != jobs.TimedOut || result.ExitCode != -1 {
		t.Fatal("command did not time out")
	}
}

func TestRun_CanceledBeforeStart_SkipsLaunchingCommand(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	directory := t.TempDir()
	task := jobs.Command{Directory: directory, Script: `printf started >started`}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	log := &memoryLog{}
	result := runner.Run(ctx, task, log)
	if result.State != jobs.Canceled || result.ExitCode != -1 {
		t.Fatal("unexpected result for canceled command")
	}
	if text, _, err := log.Tail(); err != nil || text != "" {
		t.Fatal("unexpected output for canceled command")
	}
	if _, err := os.Stat(filepath.Join(directory, "started")); !os.IsNotExist(err) {
		t.Fatal("launched command after cancellation")
	}
}

func TestRun_ParentDeadline_ReturnsCanceled(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	runner := Runner{Timeout: time.Minute}
	task := jobs.Command{Directory: t.TempDir(), Script: `printf unexpected`}
	result := runner.Run(ctx, task, &memoryLog{})
	if result.State != jobs.Canceled || result.ExitCode != -1 {
		t.Fatal("treated the parent deadline as a command timeout")
	}
}

func TestRun_CancellationWhileRunning_StopsCommandAndKeepsLiveOutput(t *testing.T) {
	t.Setenv("DEMO_TOKEN", "sensitive-value")
	const expected = "outerr[REDACTED]"
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	task := jobs.Command{Directory: t.TempDir(), Script: `head -c 1 gate & printf out; printf errsensitive- >&2; wait`}
	if err := syscall.Mkfifo(task.Directory+"/gate", 0600); err != nil {
		t.Fatal(err)
	}
	log := &memoryLog{}
	finished := make(chan jobs.Result, 1)
	go func() {
		runner := Runner{Timeout: time.Minute}
		finished <- runner.Run(ctx, task, log)
	}()
	awaitOutput(t, ctx, log, expected)
	cancel()

	checkCanceledOutput(t, finished, log, expected)
}

func checkCanceledOutput(t *testing.T, finished <-chan jobs.Result, log *memoryLog, expected string) {
	t.Helper()
	select {
	case result := <-finished:
		if result.State != jobs.Canceled || result.ExitCode != -1 || result.Output != expected {
			t.Fatal("invalid result after active cancellation")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("canceled command kept running")
	}
	if log.stable.String() != expected || log.preview != "" {
		t.Fatal("log did not persist the masked output after cancellation")
	}
}

func awaitOutput(t *testing.T, ctx context.Context, log *memoryLog, expected string) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for text, _, err := log.Tail(); text != expected || err != nil; text, _, err = log.Tail() {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal("expected live output did not arrive")
		}
	}
}

func TestRun_CompletedCommand_LogsEntireOutputAndReturnsFirst16KiB(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	task := jobs.Command{Directory: t.TempDir(), Script: `printf head; printf '%65536s' tail >&2`}
	log := &memoryLog{}
	result := runner.Run(t.Context(), task, log)
	if result.State != jobs.Finished || result.Output != "head"+strings.Repeat(" ", outputLimit-4) || !result.Truncated {
		t.Fatal("invalid first 16 KiB of output")
	}
	if log.stable.String() != "head"+strings.Repeat(" ", 65532)+"tail" || log.preview != "" || log.closed {
		t.Fatal("full output was lost, uncommitted or log closed by the runner")
	}
}

func TestRun_LogWriteFails_ReturnsFailedWithLogError(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	task := jobs.Command{Directory: t.TempDir(), Script: `printf out`}
	log := &memoryLog{failAt: 1}
	result := runner.Run(t.Context(), task, log)
	if result.State != jobs.Failed || !result.LogError || log.closed {
		t.Fatal("log write failure did not fail the job")
	}
}

func TestRun_LogFinalWriteFails_ReturnsFailedWithLogError(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	task := jobs.Command{Directory: t.TempDir(), Script: `:`}
	log := &memoryLog{failAt: 1}
	result := runner.Run(t.Context(), task, log)
	if result.State != jobs.Failed || !result.LogError || log.closed {
		t.Fatal("log finalization failure did not fail the job")
	}
}

func TestRun_BashCommand_InheritsServiceEnvironment(t *testing.T) {
	t.Setenv("ASYNC_TASKS_VALUE", "a b $HOME")
	runner := Runner{Timeout: time.Minute}
	script := `values=("$ASYNC_TASKS_VALUE" end)
printf '%s' "${values[0]}" | tr 'a-z' 'A-Z'`
	result := runScript(t, runner, script)
	if result.ExitCode != 0 || result.Output != "A B $HOME" {
		t.Fatal("Bash lost quoting, expansion or inherited environment")
	}
}

func TestRun_OversizedCommand_ReportsSystemLimit(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	result := runScript(t, runner, strings.Repeat("x", 4<<20))
	if result.State != jobs.Failed || result.ExitCode != -1 || !strings.HasPrefix(result.Output, "E2BIG:") {
		t.Fatal("missing argument size diagnostic")
	}
}

func runScript(t *testing.T, runner Runner, script string) jobs.Result {
	t.Helper()
	return runner.Run(t.Context(), jobs.Command{Script: script, Directory: t.TempDir()}, &memoryLog{})
}

func TestRun_MissingDirectory_FailsWithoutFallback(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	task := jobs.Command{Directory: t.TempDir() + "/missing", Script: "printf unexpected"}
	result := runner.Run(t.Context(), task, &memoryLog{})
	if result.State != jobs.Failed || result.ExitCode != -1 || result.Output != "" {
		t.Fatal("used fallback directory")
	}
}

func TestRun_ThreadDirectory_SetsWorkingDirectoryAndPWD(t *testing.T) {
	runner := Runner{Timeout: time.Minute}
	directory := t.TempDir()
	task := jobs.Command{Directory: directory, Script: `[[ "$PWD" -ef . ]] && printf '%s' "$PWD"`}
	result := runner.Run(t.Context(), task, &memoryLog{})
	if result.ExitCode != 0 || result.Output != directory {
		t.Fatal("expected thread working directory and PWD")
	}
}

func TestRun_ExitErrorWithOpenPipe_MasksInterruptedSuffix(t *testing.T) {
	t.Setenv("DEMO_TOKEN", "sensitive-value")
	directory := t.TempDir()
	if err := syscall.Mkfifo(directory+"/gate", 0600); err != nil {
		t.Fatal(err)
	}
	gate, err := os.OpenFile(directory+"/gate", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gate.Close() }()
	script := `head -c 1 gate & printf sensitive-; exit 7`
	log := &memoryLog{}
	runner := Runner{Timeout: time.Minute}
	result := runner.Run(t.Context(), jobs.Command{Script: script, Directory: directory}, log)
	if result.ExitCode != 7 || result.Output != "[REDACTED]" || log.stable.String() != "[REDACTED]" {
		t.Fatal("exit error hid interrupted output")
	}
}

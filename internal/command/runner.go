package command

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

type Runner struct {
	Timeout time.Duration
}

var errRunDeadline = errors.New("command run deadline exceeded")

func (r Runner) Run(parent context.Context, task jobs.Command, log jobs.LogFile) jobs.Result {
	ctx, cancel := context.WithTimeoutCause(parent, r.Timeout, errRunDeadline)
	defer cancel()

	command := buildCommand(ctx, task)
	capture := newOutput(command.Env, log)
	command.Stdout, command.Stderr = capture, capture

	err, cause := runCommand(ctx, command)
	end := streamEOF
	if cause != nil || errors.Is(err, exec.ErrWaitDelay) || capture.interrupted || capture.logError {
		end = streamInterrupted
	}
	finishError := capture.finish(end)
	result := buildResult(command.ProcessState, errors.Join(err, finishError), cause)
	result.LogError = capture.logError
	result.Output, result.Truncated = capture.sanitized(end)
	if errors.Is(err, syscall.E2BIG) {
		result.Output = "E2BIG: command or environment exceeds the system limit"
	}
	return result
}

func buildCommand(ctx context.Context, task jobs.Command) *exec.Cmd {
	command := exec.CommandContext(ctx, "/bin/bash", "-c", "--", task.Script)
	command.Dir = task.Directory
	command.Env = command.Environ()
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.WaitDelay = time.Second
	return command
}

func runCommand(ctx context.Context, command *exec.Cmd) (error, error) {
	var interruption error
	command.Cancel = func() error {
		err := killGroup(command.Process)
		if err == nil {
			interruption = context.Cause(ctx)
		}
		return err
	}
	err := command.Run()
	return err, runInterruption(ctx, command.ProcessState, err, interruption)
}

func runInterruption(ctx context.Context, process *os.ProcessState, err error, killedGroup error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return context.Cause(ctx)
	}
	if killedGroup != nil && process != nil && process.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL {
		return killedGroup
	}
	return nil
}

func buildResult(process *os.ProcessState, err, cause error) jobs.Result {
	result := jobs.Result{State: jobs.Finished, ExitCode: process.ExitCode()}
	switch {
	case errors.Is(cause, errRunDeadline):
		result.State, result.ExitCode = jobs.TimedOut, -1
	case cause != nil:
		result.State, result.ExitCode = jobs.Canceled, -1
	case err != nil:
		result.State = jobs.Failed
	}
	return result
}

func killGroup(process *os.Process) error {
	// The leader may already have exited when the context expires.
	if err := process.Signal(syscall.Signal(0)); err != nil {
		return err
	}
	err := syscall.Kill(-process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

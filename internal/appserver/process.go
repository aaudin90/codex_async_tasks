package appserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func NewServer(ctx context.Context) *exec.Cmd {
	executable := os.Getenv("CODEX_ASYNC_TASKS_CLI")
	if executable == "" {
		executable = "codex"
	}
	cmd := exec.CommandContext(ctx, executable, "app-server", "--stdio")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return cmd
}

func runSession(cmd *exec.Cmd, action func(*session) error) error {
	input, err := cmd.StdinPipe()
	if err != nil {
		return errors.New("cannot open app server input")
	}

	output, err := cmd.StdoutPipe()
	if err != nil {
		_ = input.Close()
		return errors.New("cannot open app server output")
	}

	if err := cmd.Start(); err != nil {
		_ = input.Close()
		_ = output.Close()
		return errors.New("cannot start app server")
	}

	scanner := bufio.NewScanner(output)
	scanner.Buffer(nil, 4<<20)
	s := &session{input: json.NewEncoder(input), output: scanner}
	err = s.initialize()
	if err == nil {
		err = action(s)
	}
	_ = input.Close()
	// A valid receipt remains authoritative even if the helper exits with a shutdown error.
	_ = cmd.Wait()
	return err
}

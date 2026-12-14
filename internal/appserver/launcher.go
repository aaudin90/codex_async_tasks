package appserver

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
)

type Launcher struct {
	function string
}

var functionName = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_-]*$")

func (l *Launcher) SetZshFunction(name string) error {
	if !functionName.MatchString(name) || l.function != "" {
		return errors.New("expected one zsh function name")
	}
	l.function = name
	return nil
}

func (l Launcher) NewServer(ctx context.Context) *exec.Cmd {
	if l.function != "" {
		const script = `(( $+functions[$1] )) || exit 127; "$@"`
		return serverCommand(ctx, "/bin/zsh", "-c", script, "--", l.function)
	}

	executable := os.Getenv("CODEX_ASYNC_TASKS_CLI")
	if executable == "" {
		executable = "codex"
	}
	return serverCommand(ctx, executable)
}

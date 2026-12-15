package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/appserver"
	"github.com/aaudin90/codex_async_tasks/internal/command"
	"github.com/aaudin90/codex_async_tasks/internal/endpoint"
	"github.com/aaudin90/codex_async_tasks/internal/entropy"
	"github.com/aaudin90/codex_async_tasks/internal/jobs"
	"github.com/aaudin90/codex_async_tasks/internal/logfiles"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if err := runServer(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runServer() error {
	var launcher appserver.Launcher
	flag.Func("codex-zsh-function", "use this zsh function to launch Codex", launcher.SetZshFunction)
	timeout := flag.Duration("timeout", time.Hour, "command time limit")
	flag.Parse()
	if flag.NArg() != 0 || *timeout <= 0 {
		return errors.New("usage: codex-async-tasks [-timeout 1h] [--codex-zsh-function NAME]")
	}

	logs, err := openJobLogs()
	if err != nil {
		return errors.New("could not open Codex output-logs directory")
	}
	return serveJobs(launcher, *timeout, logs)
}

func serveJobs(launcher appserver.Launcher, timeout time.Duration, logs *logfiles.Store) error {
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	runner := command.Runner{Timeout: timeout}
	sources := jobs.JobSources{Logs: logs, Now: time.Now, DrawID: entropy.DrawJobID}
	useCase := jobs.NewJobUseCase(ctx, runner, &appserver.Client{NewServer: launcher.NewServer}, sources)
	controller := endpoint.Controller{JobUseCase: useCase}
	err := controller.Server().Run(signals, &mcp.StdioTransport{})
	checkpointErr := useCase.Checkpoint()
	cancel()
	useCase.Close()
	if checkpointErr != nil {
		return errors.New("could not save active jobs")
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		return errors.New("MCP transport failed")
	}
	return nil
}

func openJobLogs() (*logfiles.Store, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		home = filepath.Join(userHome, ".codex")
	}
	if !filepath.IsAbs(home) {
		return nil, errors.New("expected absolute Codex home")
	}
	return logfiles.Open(filepath.Join(home, "output-logs"))
}

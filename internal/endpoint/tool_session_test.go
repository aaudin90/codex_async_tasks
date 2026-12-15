package endpoint

import (
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/command"
	"github.com/aaudin90/codex_async_tasks/internal/entropy"
	"github.com/aaudin90/codex_async_tasks/internal/jobs"
	"github.com/aaudin90/codex_async_tasks/internal/logfiles"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolSession struct {
	ctx       context.Context
	client    *mcp.ClientSession
	thread    string
	directory string
	completed chan jobs.Job
	useCase   *jobs.JobUseCase
	cancel    context.CancelFunc
}

func newToolSession(t *testing.T) *toolSession {
	t.Helper()
	return connectTools(t, t.TempDir()+"/output-logs", entropy.DrawJobID)
}

func connectTools(t *testing.T, directory string, drawID func() uint32) *toolSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	session := &toolSession{
		ctx: ctx, thread: uuid.NewString(), directory: t.TempDir(), completed: make(chan jobs.Job, 4),
	}
	if err := syscall.Mkfifo(session.directory+"/gate", 0600); err != nil {
		t.Fatal(err)
	}

	logs, err := logfiles.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	sources := jobs.JobSources{Logs: logs, Now: time.Now, DrawID: drawID}
	useCase := jobs.NewJobUseCase(ctx, command.Runner{Timeout: time.Minute}, session, sources)
	session.useCase, session.cancel = useCase, cancel
	t.Cleanup(func() { cancel(); useCase.Close() })
	session.client = connectClient(t, ctx, Controller{JobUseCase: useCase}.Server())
	return session
}

func connectClient(t *testing.T, ctx context.Context, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	left, right := mcp.NewInMemoryTransports()
	connection, err := server.Connect(ctx, left, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	connectionToServer, err := client.Connect(ctx, right, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connectionToServer.Close() })
	return connectionToServer
}

func (s *toolSession) ReadDirectory(context.Context, string) (string, error) { return s.directory, nil }

func (s *toolSession) EnqueueResult(ctx context.Context, _ string, job jobs.Job) error {
	select {
	case s.completed <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *toolSession) call(t *testing.T, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	result, err := s.client.CallTool(s.ctx, &mcp.CallToolParams{
		Meta: mcp.Meta{"threadId": s.thread}, Name: name, Arguments: args,
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (s *toolSession) readResult(t *testing.T, name string, args map[string]any) map[string]any {
	t.Helper()
	result := s.call(t, name, args)
	content, ok := result.StructuredContent.(map[string]any)
	if result.IsError || !ok {
		t.Fatalf("missing structured result for %s", name)
	}
	return content
}

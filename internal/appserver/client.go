package appserver

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"

	"github.com/google/uuid"
)

type Client struct {
	NewServer func(context.Context) *exec.Cmd
	queues    sync.Map
}

func (c *Client) ReadDirectory(ctx context.Context, thread string) (string, error) {
	var directory string
	err := c.withSession(ctx, func(s *session) error {
		info, err := s.readThread(thread)
		directory = info.Directory
		return err
	})
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(directory) {
		return "", errors.New("missing absolute thread working directory")
	}
	entry, err := os.Stat(directory)
	if err != nil || !entry.IsDir() {
		return "", errors.New("thread working directory unavailable")
	}
	return directory, nil
}

func (c *Client) EnqueueResult(ctx context.Context, thread string, job jobs.Job) error {
	value, _ := c.queues.LoadOrStore(thread, &threadQueue{})
	queue := value.(*threadQueue)
	queue.mutex.Lock()
	defer queue.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	return c.withSession(ctx, func(s *session) error {
		return queue.notify(s, thread, job, uuid.NewString())
	})
}

func (c *Client) withSession(parent context.Context, action func(*session) error) error {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	return runSession(c.NewServer(ctx), action)
}

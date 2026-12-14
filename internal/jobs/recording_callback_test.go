package jobs

import (
	"context"
	"errors"
)

type recordingCallback struct {
	threads chan string
	failure error
}

func (c recordingCallback) ReadDirectory(_ context.Context, thread string) (string, error) {
	if thread == "unloaded" {
		return "", errors.New("thread unavailable")
	}
	return "/tmp", nil
}

func (c recordingCallback) EnqueueResult(_ context.Context, thread string, _ Job) error {
	c.threads <- thread
	return c.failure
}

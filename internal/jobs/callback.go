package jobs

import "context"

type Callback interface {
	ReadDirectory(context.Context, string) (string, error)
	EnqueueResult(context.Context, string, Job) error
}

package jobs

import "context"

type blockedRunner chan struct{}

func (r blockedRunner) Run(ctx context.Context, _ Command, _ LogFile) Result {
	select {
	case <-ctx.Done():
		return Result{State: Canceled, ExitCode: -1}
	case <-r:
		return Result{State: Finished, Output: "private"}
	}
}

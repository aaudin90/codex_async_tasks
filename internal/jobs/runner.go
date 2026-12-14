package jobs

import "context"

type Runner interface {
	Run(context.Context, Command, LogFile) Result
}

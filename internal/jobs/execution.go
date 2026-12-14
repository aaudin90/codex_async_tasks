package jobs

import (
	"context"
	"errors"
	"time"
)

type execution struct {
	thread      string
	job         Job
	stop        context.CancelFunc
	log         LogFile
	completedAt time.Time
}

func (e *execution) cancel() (JobStatus, error) {
	switch e.job.Result.State {
	case Running:
		e.job.Result.State = Canceling
		e.stop()
	case Canceling, Canceled:
	default:
		return JobStatus{}, errors.New("job has already ended")
	}
	return JobStatus{JobID: e.job.ID, State: e.job.Result.State}, nil
}

func (e *execution) finish(result Result, completedAt time.Time) Job {
	e.stop()
	e.stop = nil
	e.completedAt = completedAt
	e.job.Result = result
	return e.job
}

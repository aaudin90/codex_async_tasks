package jobs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

type JobUseCase struct {
	lifetime context.Context
	runner   Runner
	callback Callback
	mutex    sync.Mutex
	workers  sync.WaitGroup
	closed   bool
	registry jobRegistry
	now      func() time.Time
	logs     LogStore
}

func NewJobUseCase(
	lifetime context.Context, runner Runner, callback Callback, sources JobSources,
) *JobUseCase {
	return &JobUseCase{
		lifetime: lifetime, runner: runner, callback: callback, now: sources.Now, logs: sources.Logs,
		registry: newJobRegistry(sources.DrawID),
	}
}

func (u *JobUseCase) Start(ctx context.Context, thread, command string) (Job, error) {
	directory, err := u.callback.ReadDirectory(ctx, thread)
	if err != nil {
		return Job{}, err
	}

	if err := ctx.Err(); err != nil {
		return Job{}, err
	}
	if err := u.logs.Prune(u.now().Add(-logRetention)); err != nil {
		return Job{}, errors.New("could not prune job logs")
	}
	return u.startCommand(ctx, thread, Command{Script: command, Directory: directory})
}

func (u *JobUseCase) startCommand(ctx context.Context, thread string, task Command) (Job, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if u.closed || u.lifetime.Err() != nil {
		return Job{}, errors.New("service stopping")
	}
	if err := ctx.Err(); err != nil {
		return Job{}, err
	}

	job := Job{Result: Result{State: Running, ExitCode: -1}, Delivery: Pending}
	lifetime, stop := context.WithCancel(u.lifetime)
	entry := &execution{thread: thread, job: job, stop: stop}
	if err := u.registry.register(ctx, entry, u.now(), u.logs); err != nil {
		stop()
		return Job{}, err
	}
	u.workers.Go(func() { u.completeJob(lifetime, task, entry) })
	return entry.job, nil
}

func (u *JobUseCase) completeJob(ctx context.Context, command Command, entry *execution) {
	result := u.runner.Run(ctx, command, entry.log)
	if err := entry.log.Close(); err != nil {
		result.LogError = true
		if result.State == Finished {
			result.State = Failed
		}
	}
	u.mutex.Lock()
	job := entry.finish(result, u.now())
	u.mutex.Unlock()

	// Canceling Bash must not cancel the final notification.
	delivery := Unconfirmed
	if u.lifetime.Err() == nil && u.callback.EnqueueResult(u.lifetime, entry.thread, job) == nil {
		delivery = Accepted
	}
	u.mutex.Lock()
	entry.job.Delivery = delivery
	u.mutex.Unlock()
}

func (u *JobUseCase) Latest(thread string) (Job, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	entry, found := u.registry.latest[thread]
	if !found {
		return Job{}, errors.New("no job in this thread")
	}
	return entry.job, nil
}

func (u *JobUseCase) Get(thread, id string) (Job, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	entry, err := u.registry.find(thread, id)
	if err != nil {
		return Job{}, err
	}
	return entry.job, nil
}

func (u *JobUseCase) Active(thread string) []JobStatus {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	active := make([]JobStatus, 0)
	for id, entry := range u.registry.byID {
		if entry.thread == thread && entry.completedAt.IsZero() {
			active = append(active, JobStatus{JobID: id, State: entry.job.Result.State})
		}
	}
	slices.SortFunc(active, func(a, b JobStatus) int { return strings.Compare(a.JobID, b.JobID) })
	return active
}

func (u *JobUseCase) Cancel(thread, id string) (JobStatus, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	entry, err := u.registry.find(thread, id)
	if err != nil {
		return JobStatus{}, err
	}
	return entry.cancel()
}

func (u *JobUseCase) Logs(thread, id string, limit LogLimit) (LogSnapshot, error) {
	u.mutex.Lock()
	entry, err := u.registry.find(thread, id)
	if err != nil {
		u.mutex.Unlock()
		return LogSnapshot{}, err
	}
	log, state := entry.log, entry.job.Result.State
	u.mutex.Unlock()

	text, truncated, err := log.Tail()
	if err != nil {
		return LogSnapshot{}, errors.New("could not read job log")
	}
	tail := limit.tail(text)
	return LogSnapshot{JobID: id, State: state, Output: tail, Truncated: truncated || len(tail) < len(text)}, nil
}

func (u *JobUseCase) Close() {
	u.mutex.Lock()
	u.closed = true
	u.mutex.Unlock()
	u.workers.Wait()
}

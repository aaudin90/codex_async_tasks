package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const logRetention = 72 * time.Hour

// The use case serializes registry changes with worker admission and shutdown.
type jobRegistry struct {
	drawID func() uint32
	latest map[string]*execution
	byID   map[string]*execution
}

func newJobRegistry(drawID func() uint32) jobRegistry {
	return jobRegistry{drawID: drawID, latest: make(map[string]*execution), byID: make(map[string]*execution)}
}

func (r jobRegistry) register(ctx context.Context, entry *execution, now time.Time, logs LogStore) error {
	r.prune(now.Add(-logRetention))
	id, log, err := r.allocateID(logs)
	if err != nil {
		return err
	}
	reservation := Job{ID: id, Delivery: Unconfirmed, Result: Result{State: Unknown, ExitCode: -1}}
	if err := log.Save(entry.thread, reservation); err != nil {
		_ = log.Close()
		return errors.New("could not bind job log to thread")
	}
	if err := ctx.Err(); err != nil {
		if closeErr := log.Close(); closeErr != nil {
			return errors.New("failed to close canceled reservation")
		}
		return err
	}
	entry.job.ID = id
	entry.log = log
	r.latest[entry.thread] = entry
	r.byID[entry.job.ID] = entry
	return nil
}

func (r jobRegistry) prune(cutoff time.Time) {
	for id, entry := range r.byID {
		if entry.job.Delivery == Pending || entry.completedAt.IsZero() || !entry.completedAt.Before(cutoff) {
			continue
		}
		delete(r.byID, id)
		if r.latest[entry.thread] == entry {
			delete(r.latest, entry.thread)
		}
	}
}

func (r jobRegistry) allocateID(logs LogStore) (string, JobLog, error) {
	// Bound retries because registration holds the lock shared by all threads.
	for range 32 {
		id := fmt.Sprintf("%08x", r.drawID())
		if _, occupied := r.byID[id]; occupied {
			continue
		}
		log, err := logs.Create(id)
		if errors.Is(err, ErrIDOccupied) {
			continue
		}
		if err != nil {
			return "", nil, errors.New("could not create job log")
		}
		return id, log, nil
	}
	return "", nil, errors.New("could not allocate a free job ID")
}

func (r jobRegistry) find(thread, id string) (*execution, error) {
	entry := r.byID[id]
	if entry == nil || entry.thread != thread {
		return nil, errors.New("job not found in this thread")
	}
	return entry, nil
}

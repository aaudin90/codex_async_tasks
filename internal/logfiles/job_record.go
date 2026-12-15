package logfiles

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
	"golang.org/x/sys/unix"
)

// The versioned attribute follows the log inode through pruning and ID reuse.
const recordAttribute = "user.codex_async_tasks.v1"

type jobRecord struct {
	Owner [32]byte
	Job   jobs.Job
}

func (file *logFile) Save(thread string, job jobs.Job) error {
	file.mutex.Lock()
	defer file.mutex.Unlock()

	if file.owner != nil {
		if err := file.flushRemainder(); err != nil {
			return err
		}
		return saveRecord(file.owner, thread, job)
	}
	if file.closedInfo == nil {
		return os.ErrClosed
	}
	reader, err := file.store.openLockedLog(file.name, file.closedInfo)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	return saveRecord(reader, thread, job)
}

func saveRecord(file *os.File, thread string, job jobs.Job) error {
	job.Result.Output = ""
	record := jobRecord{Owner: sha256.Sum256([]byte(thread)), Job: job}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := unix.Fsetxattr(int(file.Fd()), recordAttribute, encoded, 0); err != nil {
		return err
	}
	return file.Sync()
}

func readRecord(file *os.File, thread, id string) (jobs.Job, error) {
	var buffer [1024]byte
	count, err := unix.Fgetxattr(int(file.Fd()), recordAttribute, buffer[:])
	if errors.Is(err, missingAttribute) {
		return jobs.Job{ID: id, Delivery: jobs.Unconfirmed, Result: jobs.Result{State: jobs.Unknown, ExitCode: -1}}, nil
	}
	if err != nil {
		return jobs.Job{}, err
	}
	var record jobRecord
	if err := json.Unmarshal(buffer[:count], &record); err != nil {
		return jobs.Job{}, err
	}
	if record.Owner != sha256.Sum256([]byte(thread)) || record.Job.ID != id {
		return jobs.Job{}, os.ErrNotExist
	}
	if record.Job.Delivery != jobs.Accepted && record.Job.Delivery != jobs.Unconfirmed {
		return jobs.Job{}, errors.New("invalid delivery")
	}
	switch record.Job.Result.State {
	case jobs.Unknown, jobs.Finished, jobs.Failed, jobs.Canceled, jobs.TimedOut:
		return record.Job, nil
	default:
		return jobs.Job{}, errors.New("invalid job state")
	}
}

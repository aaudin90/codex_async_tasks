package logfiles

import (
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func (store *Store) Restore(thread, id string) (jobs.Job, jobs.LogFile, error) {
	if !jobIDPattern.MatchString(id) || thread == "" {
		return jobs.Job{}, nil, os.ErrNotExist
	}
	reader, err := store.openLockedLog(id+".log", nil)
	if err != nil {
		return jobs.Job{}, nil, err
	}
	defer func() { _ = reader.Close() }()

	job, err := readRecord(reader, thread, id)
	if err != nil {
		return jobs.Job{}, nil, err
	}
	info, err := reader.Stat()
	if err != nil {
		return jobs.Job{}, nil, err
	}
	if err := readInitialOutput(reader, &job.Result); err != nil {
		return jobs.Job{}, nil, err
	}
	return job, &logFile{store: store, name: reader.Name(), closedInfo: info}, nil
}

func readInitialOutput(reader io.Reader, result *jobs.Result) error {
	const limit = jobs.OutputLimit
	prefix, err := io.ReadAll(io.LimitReader(reader, limit+utf8.UTFMax))
	if err != nil {
		return err
	}
	result.Truncated = result.Truncated || len(prefix) > limit
	text := strings.ToValidUTF8(string(prefix), "�")
	if len(text) > limit {
		result.Truncated = true
		text = text[:limit]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	result.Output = text
	return nil
}

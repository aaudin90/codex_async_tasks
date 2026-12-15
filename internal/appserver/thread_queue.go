package appserver

import (
	"errors"
	"sync"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

// Only the process that received the original receipt may edit the notification.
type threadQueue struct {
	mutex   sync.Mutex
	receipt queueReceipt
	results []jobs.Job
}

func (q *threadQueue) notify(s *session, thread string, job jobs.Job, messageID string) error {
	job.Result.Output = ""
	if err := q.updatePending(s, thread, job); !errors.Is(err, errSubmissionGone) {
		return err
	}
	q.results = nil
	q.receipt = queueReceipt{}
	results := []jobs.Job{job}
	receipt, err := s.enqueueResults(thread, results, messageID)
	if err != nil {
		return err
	}
	q.receipt = receipt
	q.results = results
	return nil
}

func (q *threadQueue) updatePending(s *session, thread string, job jobs.Job) error {
	if q.receipt.ID == "" {
		return errSubmissionGone
	}
	pending, err := s.pendingMessage(thread, q.receipt, completionMessage(q.results))
	if err != nil {
		return err
	}
	if !pending {
		return errSubmissionGone
	}

	results := append(q.results, job)
	if err := s.replaceMessage(thread, q.receipt, completionMessage(results)); err != nil {
		return err
	}
	q.results = results
	return nil
}

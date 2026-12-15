package appserver

import (
	"context"
	"encoding/json"
	"errors"

	"strings"
	"sync"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
	"github.com/google/uuid"
)

func TestQueueUpdate_BusyThread_ReplacesPendingMessage(t *testing.T) {
	first := jobs.Job{ID: "11111111", Result: jobs.Result{State: jobs.Finished}}
	second := jobs.Job{ID: "22222222", Result: jobs.Result{State: jobs.Failed, ExitCode: 7}}
	text := completionMessage([]jobs.Job{first, second})
	var original queueReceipt
	withBusyThread(t, func(ctx context.Context, owner *session, thread, _ string) error {
		client := Client{NewServer: testLauncher(t).NewServer}
		if err := client.EnqueueResult(ctx, thread, first); err != nil {
			return err
		}
		var err error
		original, err = owner.onlyMessage(thread)
		if err != nil {
			return err
		}
		if err := client.EnqueueResult(ctx, thread, second); err != nil {
			return err
		}
		updated, err := owner.onlyMessage(thread)
		if err != nil {
			return err
		}
		if !updated.matches(original, text) {
			return errors.New("expected a single merged notification")
		}
		return nil
	}, func(owner *session, thread string) error {
		if err := owner.expectQueuedText(thread, text); err != nil {
			return err
		}
		err := owner.replaceMessage(thread, original, "late")
		if !errors.Is(err, errSubmissionGone) {
			return errors.New("expected rejection after dispatch")
		}
		return nil
	})
}

func (s *session) expectQueuedText(thread, expected string) error {
	if err := s.expectTurn(thread); err != nil {
		return err
	}
	for {
		var event map[string]json.RawMessage
		if err := s.readMessage(&event); err != nil {
			return err
		}
		if string(event["method"]) == `"turn/completed"` {
			return errors.New("missing updated input")
		}
		if string(event["method"]) != `"item/completed"` {
			continue
		}
		var params map[string]any
		if err := json.Unmarshal(event["params"], &params); err != nil {
			return err
		}
		item, _ := params["item"].(map[string]any)
		if item["type"] != "userMessage" {
			continue
		}
		return checkQueuedInput(item, expected)
	}
}

func checkQueuedInput(item map[string]any, expected string) error {
	content, _ := item["content"].([]any)
	if len(content) != 1 {
		return errors.New("expected one text input")
	}
	part, _ := content[0].(map[string]any)
	if part["text"] != expected {
		return errors.New("turn received stale text")
	}
	return nil
}

func TestQueueUpdate_StaleWriter_OverwritesPriorEdit(t *testing.T) {
	withBusyThread(t, func(ctx context.Context, owner *session, thread, _ string) error {
		first := jobs.Job{ID: "11111111", Result: jobs.Result{State: jobs.Finished}}
		if _, err := owner.enqueueResults(thread, []jobs.Job{first}, uuid.NewString()); err != nil {
			return err
		}
		original, err := owner.onlyMessage(thread)
		if err != nil {
			return err
		}
		return runSession(testLauncher(t).NewServer(ctx), func(peer *session) error {
			stale, err := peer.onlyMessage(thread)
			if err != nil {
				return err
			}
			if err := owner.replaceMessage(thread, original, "11111111 22222222"); err != nil {
				return err
			}
			if err := peer.replaceMessage(thread, stale, "11111111 33333333"); err != nil {
				return err
			}
			final, err := owner.onlyMessage(thread)
			if err != nil {
				return err
			}
			if !final.matches(original, "11111111 33333333") {
				return errors.New("unexpected stale write result")
			}
			return nil
		})
	}, (*session).expectTurn)
}

func TestEnqueueResult_ConcurrentCompletions_PreservesEveryID(t *testing.T) {
	withBusyThread(t, func(ctx context.Context, owner *session, thread, _ string) error {
		client := Client{NewServer: testLauncher(t).NewServer}
		ids := []string{"11111111", "22222222", "33333333", "44444444"}
		var workers sync.WaitGroup
		failures := make(chan error, len(ids))
		for _, id := range ids {
			workers.Go(func() {
				job := jobs.Job{ID: id, Result: jobs.Result{State: jobs.Finished, Output: "private"}}
				failures <- client.EnqueueResult(ctx, thread, job)
			})
		}
		workers.Wait()
		close(failures)
		for err := range failures {
			if err != nil {
				return err
			}
		}
		message, err := owner.onlyMessage(thread)
		if err != nil {
			return err
		}
		return checkMergedIDs(message, ids)
	}, (*session).expectTurn)
}

func checkMergedIDs(message queueReceipt, ids []string) error {
	text, _ := message.Input[0]["text"].(string)
	if strings.Contains(text, "private") {
		return errors.New("unexpected job output in notification")
	}
	for _, id := range ids {
		if strings.Count(text, id) != 1 {
			return errors.New("missing or duplicate job ID")
		}
	}
	return nil
}

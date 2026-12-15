package appserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestNotify_ChangedOrMissingMessage_AddsOnlyNewResult(t *testing.T) {
	for _, kind := range []string{"edited", "consumed", "other client", "similar text"} {
		t.Run(kind, func(t *testing.T) {
			queue, item := pendingFixture()
			items := []queueReceipt{item}
			switch kind {
			case "edited":
				items[0].Input[0]["text"] = "user edit 11111111"
			case "consumed":
				items = nil
			case "other client":
				items[0].MessageID = "other"
			case "similar text":
				items[0].ID = "another"
			}
			replies := queueListReply(t, items...) + addReceipt(2)
			server, requests := testSession(replies)
			if err := queue.notify(server, "origin", nextResult(), "next"); err != nil {
				t.Fatal(err)
			}
			checkNewNotification(t, requests.String())
		})
	}
}

func pendingFixture() (*threadQueue, queueReceipt) {
	first := jobs.Job{ID: "11111111", Result: jobs.Result{State: jobs.Finished}}
	receipt := queueReceipt{ID: "pending", MessageID: "original"}
	queue := &threadQueue{receipt: receipt, results: []jobs.Job{first}}
	receipt.Input = []map[string]any{{"type": "text", "text": completionMessage(queue.results)}}
	return queue, receipt
}

func queueListReply(t *testing.T, items ...queueReceipt) string {
	t.Helper()
	if items == nil {
		items = []queueReceipt{}
	}
	reply, err := json.Marshal(map[string]any{"id": 1, "result": map[string]any{"data": items}})
	if err != nil {
		t.Fatal(err)
	}
	return string(reply) + "\n"
}

func addReceipt(sequence int) string {
	return fmt.Sprintf(`{"id":%d,"result":{"queuedSubmission":{"id":"new","clientUserMessageId":"next"}}}`, sequence)
}

func nextResult() jobs.Job {
	return jobs.Job{ID: "22222222", Result: jobs.Result{State: jobs.Failed, ExitCode: 7, Output: "private"}}
}

func checkNewNotification(t *testing.T, requests string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(requests), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, "thread/queue/add") || !strings.Contains(last, "22222222") ||
		strings.Contains(last, "11111111") || strings.Contains(last, "private") {
		t.Fatal("expected a fresh notification for only the new job")
	}
}

func TestNotify_DispatchedDuringUpdate_AddsOnlyNewResult(t *testing.T) {
	queue, item := pendingFixture()
	missing := `{"id":2,"error":{"code":-32600,"message":"queued submission not found: pending"}}`
	server, requests := testSession(queueListReply(t, item) + missing + "\n" + addReceipt(3))
	if err := queue.notify(server, "origin", nextResult(), "next"); err != nil {
		t.Fatal(err)
	}
	if strings.Count(requests.String(), "thread/queue/update") != 1 {
		t.Fatal("expected one update")
	}
	checkNewNotification(t, requests.String())
}

func TestNotify_UncertainUpdate_DoesNotRepeatWrite(t *testing.T) {
	for _, reply := range []string{
		"",
		`{"id":2,"error":{"code":-32600,"message":"queued submission not found: other"}}`,
		`{"id":2,"result":{"queuedSubmission":{"id":"unexpected"}}}`,
	} {
		queue, item := pendingFixture()
		server, requests := testSession(queueListReply(t, item) + reply)
		if err := queue.notify(server, "origin", nextResult(), "next"); err == nil {
			t.Fatal("expected unconfirmed delivery")
		}
		if bytes.Count(requests.Bytes(), []byte("\n")) != 2 || strings.Contains(requests.String(), "thread/queue/add") {
			t.Fatal("unexpected repeated write")
		}
	}
}

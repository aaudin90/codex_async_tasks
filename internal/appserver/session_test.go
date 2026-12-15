package appserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestEnqueueResults_ValidReceipt_SendsOnlyStatusToOrigin(t *testing.T) {
	response := `{"id":1,"result":{"queuedSubmission":{"id":"queue-id","clientUserMessageId":"job-id"}}}`
	server, requests := testSession(response)
	job := jobs.Job{ID: "00001abc", Result: jobs.Result{State: jobs.Failed, ExitCode: 7, Output: "private-output"}}
	if _, err := server.enqueueResults("origin", []jobs.Job{job}, "job-id"); err != nil {
		t.Fatal(err)
	}
	var message map[string]any
	if err := json.Unmarshal(requests.Bytes(), &message); err != nil {
		t.Fatal(err)
	}
	params, _ := message["params"].(map[string]any)
	if message["method"] != "thread/queue/add" || params["threadId"] != "origin" ||
		params["clientUserMessageId"] != "job-id" || !strings.Contains(requests.String(), job.ID) {
		t.Fatal("incorrect submission destination or ID")
	}
	if strings.Contains(requests.String(), job.Result.Output) {
		t.Fatal("command output included in queue message")
	}
}

func TestEnqueueResults_UnconfirmedReceipt_FailsWithoutRetry(t *testing.T) {
	for _, reply := range []string{
		`{"id":1,"error":{"code":-1}}`,
		`{"id":1,"result":{"queuedSubmission":{"id":"queue-id","clientUserMessageId":"another"}}}`,
		`{"id":1,"result":{"queuedSubmission":{"clientUserMessageId":"job-id"}}}`,
		"",
	} {
		server, requests := testSession(reply)
		if _, err := server.enqueueResults("origin", []jobs.Job{{ID: "00001abc"}}, "job-id"); err == nil {
			t.Fatal("accepted invalid receipt")
		}
		if bytes.Count(requests.Bytes(), []byte("\n")) != 1 {
			t.Fatal("unexpected retry")
		}
	}
}

func TestReadThread_InvalidOrigin_RejectsBeforeQueueAccess(t *testing.T) {
	for _, thread := range []string{
		`{"id":"other"}`,
		`{"id":"origin","ephemeral":true}`,
		`{"id":"origin","source":{"subAgent":{"thread_spawn":{}}}}`,
		`{"id":"origin","parentThreadId":"parent"}`,
	} {
		server, requests := testSession(`{"id":1,"result":{"thread":` + thread + `}}`)
		if _, err := server.readThread("origin"); err == nil {
			t.Fatal("invalid origin accepted")
		}
		if bytes.Count(requests.Bytes(), []byte("\n")) != 1 {
			t.Fatal("unexpected queue request")
		}
	}
}

func testSession(response string) (*session, *bytes.Buffer) {
	requests := new(bytes.Buffer)
	return &session{input: json.NewEncoder(requests), output: bufio.NewScanner(strings.NewReader(response))}, requests
}

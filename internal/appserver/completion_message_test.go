package appserver

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestEnqueueResults_MultipleJobs_SendsOneRequestWithoutOutput(t *testing.T) {
	response := `{"id":1,"result":{"queuedSubmission":{"id":"queue-id","clientUserMessageId":"batch-id"}}}`
	server, requests := testSession(response)
	results := []jobs.Job{
		{ID: "00000001", Result: jobs.Result{State: jobs.Finished, Output: "private"}},
		{ID: "00000002", Result: jobs.Result{State: jobs.Failed, ExitCode: 7, Output: "private"}},
	}
	if _, err := server.enqueueResults("origin", results, "batch-id"); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(requests.Bytes(), []byte("\n")) != 1 || strings.Contains(requests.String(), "private") {
		t.Fatal("duplicate request or leaked output")
	}
	for _, part := range []string{
		"00000001 finished. State finished, exit code 0",
		"00000002 finished. State failed, exit code 7",
	} {
		if strings.Count(requests.String(), part) != 1 {
			t.Fatal("incorrect completion status")
		}
	}
}

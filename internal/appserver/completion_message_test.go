package appserver

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestCompletionMessage_SingleFailure_ExplainsRecovery(t *testing.T) {
	job := jobs.Job{ID: "00000002", Result: jobs.Result{State: jobs.Failed, ExitCode: 7}}
	want := "Background job 00000002 finished. State failed, exit code 7.\n\n" +
		"Call get_job to inspect the result and report it to the user.\n" +
		"Continue working on the original task. If the job failed, investigate the cause, " +
		"fix the problem and retry when appropriate.\n" +
		"Do not repeat a command solely because this notification arrived."

	if completionMessage([]jobs.Job{job}) != want {
		t.Error("unexpected single-job notification")
	}
}

func TestCompletionMessage_MixedResults_ExplainsSelectiveRetry(t *testing.T) {
	want := "Background job 00000001 finished. State finished, exit code 0.\n" +
		"Background job 00000002 finished. State failed, exit code 7.\n\n" +
		"Call get_job for each ID and report the results together.\n" +
		"Continue working on the original task. Investigate failures, fix problems " +
		"and retry affected commands when appropriate.\n" +
		"Do not repeat commands solely because this notification arrived."

	if completionMessage(mixedResults()) != want {
		t.Error("unexpected multi-job notification")
	}
}

func TestEnqueueResults_MultipleJobs_SendsOneRequestWithoutOutput(t *testing.T) {
	response := `{"id":1,"result":{"queuedSubmission":{"id":"queue-id","clientUserMessageId":"batch-id"}}}`
	server, requests := testSession(response)

	if _, err := server.enqueueResults("origin", mixedResults(), "batch-id"); err != nil {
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

func mixedResults() []jobs.Job {
	return []jobs.Job{
		{ID: "00000001", Result: jobs.Result{State: jobs.Finished, Output: "private"}},
		{ID: "00000002", Result: jobs.Result{State: jobs.Failed, ExitCode: 7, Output: "private"}},
	}
}

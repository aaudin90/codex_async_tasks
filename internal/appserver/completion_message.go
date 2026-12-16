package appserver

import (
	"fmt"
	"strings"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func completionMessage(results []jobs.Job) string {
	var message strings.Builder
	for _, job := range results {
		fmt.Fprintf(&message, "Background job %s finished. State %s, exit code %d.\n",
			job.ID, job.Result.State, job.Result.ExitCode)
	}

	message.WriteByte('\n')
	if len(results) == 1 {
		message.WriteString("Call get_job to inspect the result and report it to the user.\n" +
			"Continue working on the original task. If the job failed, " +
			"investigate the cause, fix the problem and retry when appropriate.\n" +
			"Do not repeat a command solely because this notification arrived.")
	} else {
		message.WriteString("Call get_job for each ID and report the results together.\n" +
			"Continue working on the original task. Investigate failures, " +
			"fix problems and retry affected commands when appropriate.\n" +
			"Do not repeat commands solely because this notification arrived.")
	}

	return message.String()
}

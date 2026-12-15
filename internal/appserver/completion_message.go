package appserver

import (
	"fmt"
	"strings"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func completionMessage(results []jobs.Job) string {
	var message strings.Builder
	for _, job := range results {
		fmt.Fprintf(&message, "Background job %s finished. State %s, exit code %d. ",
			job.ID, job.Result.State, job.Result.ExitCode)
	}
	if len(results) == 1 {
		message.WriteString("Report the result to the user. Do not run the job again.")
	} else {
		message.WriteString("Call get_job for each ID and report the results together. Do not run the jobs again.")
	}
	return message.String()
}

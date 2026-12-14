package endpoint

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"

	"github.com/google/uuid"
)

func TestJobTools_RunningCommand_ReadsTailAndCancels(t *testing.T) {
	session := newToolSession(t)
	script := "printf 'x\\n%.0s' {1..51}; printf 'café🙂' >&2; head -c 1 gate"
	id, _ := session.readResult(t, "start_job", map[string]any{"command": script})["id"].(string)
	if !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(id) {
		t.Fatal("expected a short job ID")
	}
	args := map[string]any{"job_id": id}
	awaitLiveTail(t, session, args)
	lines := session.readResult(t, "get_job_logs", map[string]any{"job_id": id, "lines": 1})
	if lines["output"] != "café🙂" || lines["truncated"] != true {
		t.Fatal("wrong last line")
	}
	result := session.readResult(t, "cancel_job", args)
	if result["state"] != "canceling" {
		t.Fatal("missing cancellation")
	}

	checkCancellation(t, session, id)
	tail := session.readResult(t, "get_job_logs", map[string]any{"job_id": id, "chars": 2})
	if tail["output"] != "é🙂" || tail["state"] != "canceled" {
		t.Fatal("wrong canceled tail")
	}
}

func checkCancellation(t *testing.T, session *toolSession, id string) {
	t.Helper()
	select {
	case job := <-session.completed:
		if job.ID != id || job.Result.State != jobs.Canceled || job.Result.ExitCode != -1 {
			t.Fatal("wrong callback")
		}
	case <-session.ctx.Done():
		t.Fatal("missing callback")
	}
}

func awaitLiveTail(t *testing.T, session *toolSession, args map[string]any) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		snapshot := session.readResult(t, "get_job_logs", args)
		if snapshot["output"] == strings.Repeat("x\n", 49)+"café🙂" && snapshot["state"] == "running" {
			return
		}
		select {
		case <-ticker.C:
		case <-session.ctx.Done():
			t.Fatal("missing default 50-line tail")
		}
	}
}

func TestJobTools_InvalidArgumentsAndForeignThread_RejectsRequests(t *testing.T) {
	session := newToolSession(t)
	id := session.readResult(t, "start_job", map[string]any{"command": "head -c 1 gate"})["id"]
	for _, args := range []map[string]any{
		{"job_id": id, "lines": 0}, {"job_id": id, "chars": -1}, {"job_id": id, "lines": 1, "chars": 1},
	} {
		if !session.call(t, "get_job_logs", args).IsError {
			t.Fatal("invalid limit accepted")
		}
	}
	session.thread = uuid.NewString()
	for _, name := range []string{"cancel_job", "get_job_logs", "get_job"} {
		for _, invalid := range []any{id, "invalid"} {
			if !session.call(t, name, map[string]any{"job_id": invalid}).IsError {
				t.Fatal("invalid job accepted")
			}
		}
	}
}

package endpoint

import (
	"os"
	"strings"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestGetJob_NewServer_RestoresOnlyOriginThread(t *testing.T) {
	directory := t.TempDir() + "/logs"
	first := connectTools(t, directory, incrementingIDs())
	script := "printf '%16383s' x; printf '€tail'; exit 7"
	first.readResult(t, "start_job", map[string]any{"command": script})
	first.useCase.Close()
	first.cancel()

	next := connectTools(t, directory, incrementingIDs())
	args := map[string]any{"job_id": "00000001"}
	for _, tool := range []string{"get_job", "get_job_logs"} {
		if !next.call(t, tool, args).IsError {
			t.Fatal("foreign thread read a stored job")
		}
	}
	next.thread = first.thread
	job := next.readResult(t, "get_job", args)
	result := job["result"].(map[string]any)
	if job["delivery"] != "accepted" || result["state"] != "failed" || result["exitCode"] != float64(7) {
		t.Fatal("missing final status")
	}
	if result["output"] != strings.Repeat(" ", jobs.OutputLimit-2)+"x" || result["truncated"] != true {
		t.Fatal("invalid recovered prefix")
	}
	args["chars"] = 5
	if next.readResult(t, "get_job_logs", args)["output"] != "€tail" {
		t.Fatal("wrong tail")
	}
}

func TestGetJob_LegacyLog_ReportsUnknownStatus(t *testing.T) {
	directory := t.TempDir() + "/logs"
	session := connectTools(t, directory, incrementingIDs())
	if err := os.WriteFile(directory+"/0000beef.log", []byte("first\nlast"), 0600); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"job_id": "0000beef"}
	job := session.readResult(t, "get_job", args)
	result := job["result"].(map[string]any)
	if result["state"] != "unknown" || result["exitCode"] != float64(-1) || result["output"] != "first\nlast" {
		t.Fatal("invented status or missing legacy output")
	}
	args["lines"] = 1
	if session.readResult(t, "get_job_logs", args)["output"] != "last" {
		t.Fatal("wrong legacy tail")
	}
}

func TestCheckpoint_ActiveJob_RestoresCanceledOutput(t *testing.T) {
	directory := t.TempDir() + "/logs"
	first := connectTools(t, directory, incrementingIDs())
	script := "printf 'x\n%.0s' {1..51}; printf 'café🙂'; head -c 1 gate"
	first.readResult(t, "start_job", map[string]any{"command": script})
	args := map[string]any{"job_id": "00000001"}
	awaitLiveTail(t, first, args)
	if err := first.useCase.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	first.cancel()
	first.useCase.Close()

	next := connectTools(t, directory, incrementingIDs())
	next.thread = first.thread
	job := next.readResult(t, "get_job", args)
	result := job["result"].(map[string]any)
	if result["state"] != "canceled" || job["delivery"] != "unconfirmed" || result["exitCode"] != float64(-1) {
		t.Fatal("missing shutdown status")
	}
	if result["output"] != strings.Repeat("x\n", 51)+"café🙂" || len(activeIDs(t, next)) != 0 {
		t.Fatal("lost output or resumed a canceled job")
	}
}

package endpoint

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestJobTools_TwoActiveJobs_ReadsAndCancelsByID(t *testing.T) {
	directory := t.TempDir() + "/output-logs"
	session := connectTools(t, directory, incrementingIDs())
	script := "printf 'x\\n%.0s' {1..51}; printf 'café🙂'; head -c 1 gate"
	first := session.readResult(t, "start_job", map[string]any{"command": script})
	second := session.readResult(t, "start_job", map[string]any{"command": "head -c 1 gate"})
	if len(activeIDs(t, session)) != 2 {
		t.Fatal("missing active jobs")
	}

	args := map[string]any{"job_id": first["id"]}
	awaitLiveTail(t, session, args)
	checkFlushedLog(t, directory, first["id"].(string))
	session.readResult(t, "cancel_job", args)
	checkCancellation(t, session, first["id"].(string))
	result := session.readResult(t, "get_job", args)
	if result["result"].(map[string]any)["state"] != "canceled" {
		t.Fatal("missing earlier result")
	}
	if ids := activeIDs(t, session); len(ids) != 1 || ids[0] != second["id"] {
		t.Fatal("wrong job remained active")
	}
	session.readResult(t, "cancel_job", map[string]any{"job_id": second["id"]})
	checkCancellation(t, session, second["id"].(string))
	if len(activeIDs(t, session)) != 0 {
		t.Fatal("finished jobs still active")
	}
}

func activeIDs(t *testing.T, session *toolSession) []string {
	t.Helper()
	result := session.readResult(t, "list_active_jobs", map[string]any{})
	var ids []string
	for _, item := range result["jobs"].([]any) {
		status := item.(map[string]any)
		if len(status) != 2 || status["state"] != "running" {
			t.Fatal("unexpected active job fields")
		}
		ids = append(ids, status["job_id"].(string))
	}
	return ids
}

func incrementingIDs() func() uint32 {
	var value uint32
	return func() uint32 {
		value++
		return value
	}
}

func TestJobTools_SecondProcess_RetriesOccupiedFile(t *testing.T) {
	const variable = "ASYNC_TASKS_TEST_SHARED_DIRECTORY"
	if path := os.Getenv(variable); path != "" {
		session := connectTools(t, path, incrementingIDs())
		checkReservedJob(t, session, "00000002")
		return
	}

	directory := t.TempDir() + "/output-logs"
	session := connectTools(t, directory, incrementingIDs())
	checkReservedJob(t, session, "00000001")
	child := exec.CommandContext(session.ctx, os.Args[0], "-test.run=^TestJobTools_SecondProcess_RetriesOccupiedFile$")
	child.Env = append(os.Environ(), variable+"="+directory)
	if err := child.Run(); err != nil {
		t.Fatalf("second process failed to skip occupied ID: %v", err)
	}
	checkReservedJob(t, session, "00000003")
}

func checkReservedJob(t *testing.T, session *toolSession, expected string) {
	t.Helper()
	result := session.readResult(t, "start_job", map[string]any{"command": "head -c 1 gate"})
	if result["id"] != expected {
		t.Fatal("unexpected job ID in shared directory")
	}
}

func checkFlushedLog(t *testing.T, directory, id string) {
	t.Helper()
	output, err := os.ReadFile(filepath.Join(directory, id+".log"))
	if err != nil || string(output) != strings.Repeat("x\n", 51)+"café🙂" {
		t.Fatal("tail did not flush partial block")
	}
}

func TestJobTools_LongOutput_RetainsFullMaskedFileAndBoundedResponse(t *testing.T) {
	t.Setenv("ASYNC_TASKS_TEST_TOKEN", "secret-for-fixture")
	directory := t.TempDir() + "/output-logs"
	session := connectTools(t, directory, incrementingIDs())
	script := `printf '%4090s' x; printf '%s' "$ASYNC_TASKS_TEST_TOKEN"; printf '%70000s' end >&2`
	result := session.readResult(t, "start_job", map[string]any{"command": script})
	id := result["id"].(string)
	select {
	case job := <-session.completed:
		if job.ID != id || job.Result.ExitCode != 0 || !job.Result.Truncated {
			t.Fatal("incorrect callback")
		}
	case <-session.ctx.Done():
		t.Fatal("missing callback")
	}
	output, err := os.ReadFile(filepath.Join(directory, id+".log"))
	expected := strings.Repeat(" ", 4089) + "x[REDACTED]" + strings.Repeat(" ", 69997) + "end"
	if err != nil || string(output) != expected {
		t.Fatal("file lost or exposed output")
	}
	tail := session.readResult(t, "get_job_logs", map[string]any{"job_id": id})
	if tail["output"] != expected[len(expected)-65536:] || tail["truncated"] != true {
		t.Fatal("wrong tail limit")
	}
}

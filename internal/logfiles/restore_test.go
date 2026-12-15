package logfiles

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestSave_ActiveCheckpoint_FlushesBeforeCancellation(t *testing.T) {
	store, path := openTestStore(t)
	log := createTestLog(t, store, "00000001")
	appendTestLog(t, log, []byte("pending"), []byte("[REDACTED]"))
	job := jobs.Job{ID: "00000001", Delivery: jobs.Unconfirmed, Result: jobs.Result{State: jobs.Canceled, ExitCode: -1}}
	if err := log.Save("thread", job); err != nil {
		t.Fatal(err)
	}
	assertDiskText(t, filepath.Join(path, "00000001.log"), "pending[REDACTED]")
	if _, _, err := store.Restore("thread", job.ID); err == nil {
		t.Fatal("opened a locked log")
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	restored, _, err := store.Restore("thread", job.ID)
	job.Result.Output = "pending[REDACTED]"
	if err != nil || restored != job {
		t.Fatal("missing checkpoint")
	}
}

func TestRestore_UnsafeLog_RejectsRead(t *testing.T) {
	store, path := openTestStore(t)
	target := filepath.Join(path, "00000001.log")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(path, "00000002.log")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"00000001", "00000002", "../escape"} {
		if _, _, err := store.Restore("thread", id); err == nil {
			t.Fatal("unsafe read")
		}
	}
}

package logfiles

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestOpen_NewDirectoryAndLog_UsePrivatePermissions(t *testing.T) {
	store, path := openTestStore(t)
	createTestLog(t, store, "0123abcd")
	assertMode(t, path, os.ModeDir|0o700)
	assertMode(t, filepath.Join(path, "0123abcd.log"), 0o600)
}

func TestOpen_ExistingDirectorySymlink_RejectsDirectory(t *testing.T) {
	_, path := openTestStore(t)
	link := filepath.Join(t.TempDir(), "logs")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(link); err == nil {
		t.Fatal("opened a symlink to the log directory")
	}
}

func TestCreate_InvalidIDAndCollision_DoNotOverwrite(t *testing.T) {
	store, path := openTestStore(t)
	if _, err := store.Create("../escape"); err == nil {
		t.Fatal("accepted an invalid job ID")
	}
	log := createTestLog(t, store, "0123abcd")
	appendTestLog(t, log, []byte("first"), nil)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Create("0123abcd"); !errors.Is(err, jobs.ErrIDOccupied) {
		t.Fatalf("duplicate Create returned %v", err)
	}
	assertDiskText(t, filepath.Join(path, "0123abcd.log"), "first")
}

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "logs")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return store, path
}

func createTestLog(t *testing.T, store *Store, id string) jobs.LogFile {
	t.Helper()
	log, err := store.Create(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := log.Close(); err != nil {
			t.Error(err)
		}
	})
	return log
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if got := statTestFile(t, path).Mode(); got != want {
		t.Fatalf("mode %v, want %v", got, want)
	}
}

func statTestFile(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

package logfiles

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPrune_ExpiredLogs_RemovesOnlyFilesBeforeCutoff(t *testing.T) {
	store, path := openTestStore(t)
	cutoff := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	expired := filepath.Join(path, "01010101.log")
	boundary := filepath.Join(path, "02020202.log")
	other := filepath.Join(path, "notes.log")
	link := filepath.Join(path, "03030303.log")
	writeTestFile(t, expired, cutoff.Add(-time.Second))
	writeTestFile(t, boundary, cutoff)
	writeTestFile(t, other, cutoff.Add(-time.Second))
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	if err := store.Prune(cutoff); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(expired); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired log still exists or stat failed: %v", err)
	}
	statTestFile(t, boundary)
	statTestFile(t, other)
	statTestFile(t, link)
}

func TestPrune_ActiveLog_SkipsOwnerAndCloseRefreshesTimestamp(t *testing.T) {
	store, path := openTestStore(t)
	log := createTestLog(t, store, "0123abcd")
	file := filepath.Join(path, "0123abcd.log")
	cutoff := time.Now().Add(-time.Hour)
	setTestMtime(t, file, cutoff.Add(-time.Hour))
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Prune(cutoff); err != nil {
		t.Fatal(err)
	}
	statTestFile(t, file)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if !statTestFile(t, file).ModTime().After(cutoff) {
		t.Fatal("Close did not update log modification time")
	}
	setTestMtime(t, file, cutoff.Add(-time.Hour))
	if err := second.Prune(cutoff); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("closed expired log still exists or stat failed: %v", err)
	}
}

func writeTestFile(t *testing.T, path string, stamp time.Time) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	setTestMtime(t, path, stamp)
}

func setTestMtime(t *testing.T, path string, stamp time.Time) {
	t.Helper()
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

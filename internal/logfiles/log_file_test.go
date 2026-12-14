package logfiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestAppend_FullBlocksAndPreview_WriteExpectedBytes(t *testing.T) {
	store, path := openTestStore(t)
	file := filepath.Join(path, "0123abcd.log")
	log := createTestLog(t, store, "0123abcd")
	block := strings.Repeat("a", 4096)
	appendTestLog(t, log, []byte(block[:4095]), []byte("unused preview"))
	assertDiskText(t, file, "")
	appendTestLog(t, log, []byte("ab"), []byte(" preview"))
	assertDiskText(t, file, block)
	assertTail(t, log, block+"b preview", false)
	assertDiskText(t, file, block+"b preview")
	appendTestLog(t, log, []byte("c"), nil)
	assertDiskText(t, file, block+"b")
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	assertTail(t, log, block+"bc", false)
	assertDiskText(t, file, block+"bc")
}

func TestTail_MultibyteBoundary_RespectsByteLimit(t *testing.T) {
	store, _ := openTestStore(t)
	log := createTestLog(t, store, "0123abcd")
	suffix := strings.Repeat("a", 65535)
	appendTestLog(t, log, []byte("€"+suffix), nil)
	assertTail(t, log, suffix, true)
}

func TestTail_ClosedFileReplaced_RejectsNewFile(t *testing.T) {
	store, path := openTestStore(t)
	log := createTestLog(t, store, "0123abcd")
	appendTestLog(t, log, []byte("original"), nil)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(path, "0123abcd.log")
	saved := filepath.Join(path, "original")
	if err := os.Rename(file, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(saved, file); err != nil {
		t.Fatal(err)
	}
	assertTailError(t, log)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("replaced"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertTailError(t, log)
}

func TestClose_ConcurrentAccess_ReleasesOwnership(t *testing.T) {
	store, _ := openTestStore(t)
	log := createTestLog(t, store, "0123abcd")
	var workers sync.WaitGroup
	workers.Go(func() {
		if err := log.Append([]byte("written"), nil); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	})
	workers.Go(func() {
		if _, _, err := log.Tail(); err != nil {
			t.Error(err)
		}
	})
	workers.Go(func() {
		if err := log.Close(); err != nil {
			t.Error(err)
		}
	})
	workers.Wait()
	if err := log.Append(nil, nil); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("Append after Close returned %v", err)
	}
}

func appendTestLog(t *testing.T, log jobs.LogFile, stable, preview []byte) {
	t.Helper()
	if err := log.Append(stable, preview); err != nil {
		t.Fatal(err)
	}
}

func assertTail(t *testing.T, log jobs.LogFile, want string, wantTruncated bool) {
	t.Helper()
	text, truncated, err := log.Tail()
	if err != nil {
		t.Fatal(err)
	}
	if text != want || truncated != wantTruncated {
		t.Fatalf("unexpected tail: %d bytes with truncated=%t", len(text), truncated)
	}
}

func assertTailError(t *testing.T, log jobs.LogFile) {
	t.Helper()
	text, truncated, err := log.Tail()
	if text != "" || truncated || err == nil {
		t.Fatal("Tail accepted replacement file")
	}
}

func assertDiskText(t *testing.T, path, want string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != want {
		t.Fatalf("unexpected content on disk: %d bytes, want %d", len(content), len(want))
	}
}

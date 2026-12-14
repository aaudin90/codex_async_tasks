package jobs

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestCancel_OnlyOriginCanStopJob_DeliversOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		callback := recordingCallback{threads: make(chan string, 2)}
		useCase := NewJobUseCase(t.Context(), make(blockedRunner), callback, testSources(time.Now))
		job := startCommand(t, useCase, "origin")
		synctest.Wait()
		checkIsolation(t, useCase, job.ID)
		first, err := useCase.Cancel("origin", job.ID)
		if err != nil || first.State != Canceling {
			t.Fatal("cancel request not recorded")
		}
		useCase.Close()
		second, err := useCase.Cancel("origin", job.ID)
		if err != nil || second.State != Canceled {
			t.Fatal("cancel was not idempotent")
		}
		latest, err := useCase.Latest("origin")
		if err != nil || latest.Result.State != Canceled || latest.Delivery != Accepted {
			t.Fatal("missing final cancellation")
		}
		if len(callback.threads) != 1 || <-callback.threads != "origin" {
			t.Fatal("wrong notification count or recipient")
		}
	})
}

func TestStart_NewerJob_PreservesLogsAndRejectsStaleCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := make(blockedRunner, 1)
		runner <- struct{}{}
		callback := recordingCallback{threads: make(chan string, 2)}
		useCase := NewJobUseCase(t.Context(), runner, callback, testSources(time.Now))
		first := startCommand(t, useCase, "origin")
		synctest.Wait()
		second := startCommand(t, useCase, "origin")
		if _, err := useCase.Cancel("origin", first.ID); err == nil {
			t.Fatal("finished job accepted cancellation")
		}
		snapshot, err := useCase.Logs("origin", first.ID, LogLimit{Chars: 3})
		if err != nil || snapshot.Output != "st\n" || snapshot.State != Finished {
			t.Fatal("missing previous log")
		}
		latest, err := useCase.Latest("origin")
		if err != nil || latest.ID != second.ID || latest.Result.State != Running {
			t.Fatal("stale cancel stopped new job")
		}
		close(runner)
		useCase.Close()
	})
}

func TestStart_PurgesOnlyJobsCompletedMoreThanThreeDaysAgo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Unix(100, 0)
		runner := make(blockedRunner)
		callback := recordingCallback{threads: make(chan string, 4)}
		useCase := NewJobUseCase(t.Context(), runner, callback, testSources(func() time.Time { return now }))
		first := startCommand(t, useCase, "origin")
		active := startCommand(t, useCase, "active")
		synctest.Wait()
		now = now.Add(24 * time.Hour)
		if _, err := useCase.Cancel("origin", first.ID); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		now = now.Add(72 * time.Hour)
		startCommand(t, useCase, "origin")
		synctest.Wait()
		if _, err := useCase.Logs("origin", first.ID, LogLimit{Lines: 1}); err != nil {
			t.Fatal("removed at exactly 72 hours")
		}
		now = now.Add(time.Nanosecond)
		startCommand(t, useCase, "another")
		checkRetention(t, useCase, first.ID, active.ID)
		close(runner)
		useCase.Close()
	})
}

func startCommand(t *testing.T, useCase *JobUseCase, thread string) Job {
	t.Helper()
	job, err := useCase.Start(t.Context(), thread, "true")
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func checkIsolation(t *testing.T, useCase *JobUseCase, id string) {
	t.Helper()
	if _, err := useCase.Cancel("other", id); err == nil {
		t.Fatal("cancel crossed threads")
	}
	if _, err := useCase.Logs("other", id, LogLimit{Lines: 1}); err == nil {
		t.Fatal("logs crossed threads")
	}
	live, err := useCase.Logs("origin", id, LogLimit{Lines: 1})
	if err != nil || live.State != Running || live.Output != "last\n" || !live.Truncated {
		t.Fatal("missing live tail")
	}
}

func checkRetention(t *testing.T, useCase *JobUseCase, expired, active string) {
	t.Helper()
	if _, err := useCase.Logs("origin", expired, LogLimit{Lines: 1}); err == nil {
		t.Fatal("expired logs retained")
	}
	live, err := useCase.Logs("active", active, LogLimit{Lines: 1})
	if err != nil || live.Output != "last\n" {
		t.Fatal("active job lost its logs")
	}
}

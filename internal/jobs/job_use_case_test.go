package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStart_BlockedJob_ReturnsBeforeCompletionAndIsolatesThread(t *testing.T) {
	runner := make(blockedRunner)
	callback := recordingCallback{threads: make(chan string, 2)}
	useCase := NewJobUseCase(t.Context(), runner, callback, testSources(time.Now))
	request, cancel := context.WithCancel(t.Context())
	job, err := useCase.Start(request, "origin", "true")
	cancel()
	if err != nil || job.Result.State != Running {
		t.Fatal("expected acceptance")
	}
	if _, err := useCase.Latest("other"); err == nil {
		t.Fatal("result leaked to other thread")
	}

	close(runner)
	useCase.Close()
	latest, err := useCase.Latest("origin")
	if err != nil || latest.ID != job.ID || latest.Delivery != Accepted || latest.Result.Output != "private" {
		t.Fatal("incorrect completion")
	}
	if len(callback.threads) != 1 || <-callback.threads != "origin" {
		t.Fatal("wrong destination or delivery count")
	}
}

func TestStart_UnavailableThread_RejectsBeforeExecution(t *testing.T) {
	useCase := NewJobUseCase(t.Context(), make(blockedRunner), recordingCallback{}, testSources(time.Now))
	if _, err := useCase.Start(t.Context(), "unloaded", "true"); err == nil {
		t.Fatal("expected rejection")
	}
	if _, err := useCase.Latest("unloaded"); err == nil {
		t.Fatal("unexpected job")
	}
	useCase.Close()
}

func TestStart_ReceiptLost_RetainsResultWithoutRetry(t *testing.T) {
	runner := make(blockedRunner)
	close(runner)
	callback := recordingCallback{threads: make(chan string, 2), failure: errors.New("lost connection")}
	useCase := NewJobUseCase(t.Context(), runner, callback, testSources(time.Now))
	if _, err := useCase.Start(t.Context(), "origin", "true"); err != nil {
		t.Fatal(err)
	}
	useCase.Close()
	latest, err := useCase.Latest("origin")
	if err != nil || latest.Delivery != Unconfirmed || latest.Result.State != Finished || len(callback.threads) != 1 {
		t.Fatal("unexpected retry or missing result")
	}
}

func testSources(now func() time.Time) JobSources {
	var id uint32
	return JobSources{Now: now, Logs: fixtureLog{}, DrawID: func() uint32 {
		id++
		return id
	}}
}

func TestStart_ParallelJobs_IndependentResultsAndCancellation(t *testing.T) {
	runner := make(blockedRunner)
	callback := recordingCallback{threads: make(chan string, 2)}
	useCase := NewJobUseCase(t.Context(), runner, callback, testSources(time.Now))
	first := startCommand(t, useCase, "origin")
	second := startCommand(t, useCase, "origin")
	if first.ID == second.ID || len(useCase.Active("origin")) != 2 || len(useCase.Active("other")) != 0 {
		t.Fatal("wrong active jobs")
	}
	if _, err := useCase.Cancel("origin", first.ID); err != nil {
		t.Fatal(err)
	}
	<-callback.threads
	remaining := useCase.Active("origin")
	if len(remaining) != 1 || remaining[0].JobID != second.ID {
		t.Fatal("wrong job canceled")
	}
	close(runner)
	useCase.Close()
	canceled, err := useCase.Get("origin", first.ID)
	if err != nil || canceled.Result.State != Canceled || canceled.Delivery != Accepted {
		t.Fatal("missing canceled job")
	}
	finished, err := useCase.Get("origin", second.ID)
	if err != nil || finished.Result.Output != "private" || finished.Delivery != Accepted {
		t.Fatal("missing finished job")
	}
	if _, err := useCase.Get("other", first.ID); err == nil || len(callback.threads) != 1 {
		t.Fatal("wrong delivery or access")
	}
}

func TestStart_RequestCanceledWhileReservingFile_DoesNotDispatch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sources := testSources(time.Now)
	sources.Logs = fixtureLog{onCreate: cancel}
	runner := make(blockedRunner)
	close(runner)
	callback := recordingCallback{threads: make(chan string, 1)}
	useCase := NewJobUseCase(t.Context(), runner, callback, sources)
	_, err := useCase.Start(ctx, "origin", "true")
	useCase.Close()
	if !errors.Is(err, context.Canceled) || len(callback.threads) != 0 {
		t.Fatal("canceled request dispatched")
	}
}

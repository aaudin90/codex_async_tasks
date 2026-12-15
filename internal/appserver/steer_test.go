package appserver

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
	"github.com/google/uuid"
)

func TestSteer_SeparateServer_RequiresTurnOwner(t *testing.T) {
	withBusyThread(t, func(ctx context.Context, owner *session, thread string, turn string) error {
		return owner.checkTurnOwner(ctx, testLauncher(t), thread, turn)
	}, (*session).expectTurn)
}

func (owner *session) checkTurnOwner(ctx context.Context, launcher Launcher, thread, turn string) error {
	steer := map[string]any{"threadId": thread, "expectedTurnId": turn,
		"input": []map[string]string{{"type": "text", "text": "fixture"}}}
	if err := runSession(launcher.NewServer(ctx), func(peer *session) error {
		return peer.checkExternalDelivery(thread, steer)
	}); err != nil {
		return err
	}
	_, err := owner.request("turn/steer", steer)
	return err
}

func (s *session) checkExternalDelivery(thread string, steer map[string]any) error {
	raw, err := s.request("thread/read", map[string]any{"threadId": thread, "includeTurns": false})
	if err != nil {
		return err
	}
	var response map[string]map[string]any
	if err := json.Unmarshal(raw, &response); err != nil {
		return err
	}
	status, _ := response["thread"]["status"].(map[string]any)
	if status["type"] != "notLoaded" {
		return errors.New("unexpected peer thread status")
	}
	if _, err := s.request("turn/steer", steer); err == nil || err.Error() != "codex rejected turn/steer" {
		return errors.New("expected explicit rejection from separate server")
	}
	job := jobs.Job{ID: "01234567", Result: jobs.Result{State: jobs.Finished}}
	_, err = s.enqueueResults(thread, []jobs.Job{job}, uuid.NewString())
	return err
}

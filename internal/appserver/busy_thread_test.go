package appserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func withBusyThread(
	t *testing.T, check func(context.Context, *session, string, string) error, after func(*session, string) error,
) {
	t.Helper()
	configureHome(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	release := make(chan struct{})
	params := fixtureThreadParams(t, holdResponse(t, release).URL)
	err := runSession(testLauncher(t).NewServer(ctx), func(owner *session) error {
		thread, err := owner.createThread(params)
		if err != nil {
			close(release)
			return err
		}
		turn, err := owner.startFixtureTurn(thread)
		if err == nil {
			err = check(ctx, owner, thread, turn)
		}
		close(release)
		if err != nil {
			return err
		}
		if _, err := owner.readJob(thread, ""); err != nil {
			return err
		}
		return after(owner, thread)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func holdResponse(t *testing.T, release <-chan struct{}) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		writeAcknowledgment(w)
		_, _ = fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"r1\"}}\n\n")
	}))
	t.Cleanup(server.Close)
	return server
}

func (s *session) startFixtureTurn(thread string) (string, error) {
	input := []map[string]string{{"type": "text", "text": "start fixture"}}
	raw, err := s.request("turn/start", map[string]any{"threadId": thread, "input": input})
	if err != nil {
		return "", err
	}
	var response map[string]map[string]any
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", err
	}
	id, _ := response["turn"]["id"].(string)
	if id == "" {
		return "", errors.New("missing active turn ID")
	}
	return id, nil
}

func fixtureThreadParams(t *testing.T, url string) map[string]any {
	t.Helper()
	return map[string]any{"cwd": t.TempDir(), "modelProvider": "testlocal", "config": map[string]any{
		"model_providers.testlocal": map[string]any{"name": "testlocal", "base_url": url + "/v1", "wire_api": "responses"},
	}}
}

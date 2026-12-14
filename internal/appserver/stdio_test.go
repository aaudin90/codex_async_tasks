package appserver

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

func TestStdio_TwoThreads_WakesIdleOrigin(t *testing.T) {
	binary := configureHome(t)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	pipe, gate := openGate(t)
	provider := startTestProvider(t)
	launcher := testLauncher(t)
	config := launcher.testConfig(provider.URL, binary, pipe)

	params := map[string]any{
		"cwd":           filepath.Dir(pipe),
		"modelProvider": "testlocal", "config": config, "approvalPolicy": "never",
	}
	if err := runSession(launcher.NewServer(ctx), func(s *session) error {
		return s.checkIdleWake(params, gate)
	}); err != nil {
		t.Fatal(err)
	}
}

func (s *session) checkIdleWake(params map[string]any, gate *os.File) error {
	thread, err := s.createThread(params)
	if err != nil {
		return err
	}
	other, err := s.createThread(map[string]any{"ephemeral": true})
	if err != nil {
		return err
	}
	if other == thread {
		return errors.New("expected distinct threads")
	}

	job, err := s.requestJob(thread)
	if err != nil {
		return err
	}

	// Only release the child after the request turn has completed.
	if _, err := gate.WriteString("1"); err != nil {
		return err
	}
	if err := s.expectTurn(thread); err != nil {
		return err
	}
	if err := s.expectCompletion(thread, job.ID); err != nil {
		return err
	}
	_, err = os.Stat(gate.Name() + ".ok")
	return err
}

func (l Launcher) testConfig(url, binary, pipe string) map[string]any {
	args := []string{}
	if l.function != "" {
		args = []string{"--codex-zsh-function", l.function}
	}
	return map[string]any{
		"model_providers.testlocal": map[string]any{"name": "testlocal", "base_url": url + "/v1", "wire_api": "responses",
			"request_max_retries": 0, "stream_max_retries": 0},
		"mcp_servers.codex_async_tasks": map[string]any{
			"args": args, "command": binary, "required": true, "cwd": filepath.Dir(binary),
			"env_vars": []string{"ASYNC_TASKS_TEST_MARKER", "CODEX_HOME", "CODEX_SQLITE_HOME", "CODEX_ASYNC_TASKS_CLI"},
			"env":      map[string]string{"ASYNC_TASKS_GATE": pipe}},
	}
}

func openGate(t *testing.T) (string, *os.File) {
	t.Helper()
	pipe := filepath.Join(t.TempDir(), "gate")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	gate, err := os.OpenFile(pipe, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gate.Close() })
	return pipe, gate
}

func (s *session) requestJob(thread string) (jobs.Job, error) {
	input := []map[string]string{{"type": "text", "text": "Run fixture"}}
	if _, err := s.request("turn/start", map[string]any{"threadId": thread, "input": input}); err != nil {
		return jobs.Job{}, err
	}
	job, err := s.readJob(thread, "start_job")
	if err != nil {
		return jobs.Job{}, err
	}
	if job.ID == "" || job.Delivery != jobs.Pending {
		return jobs.Job{}, errors.New("missing pending job")
	}
	return job, nil
}

func (s *session) readJob(thread, tool string) (jobs.Job, error) {
	var job jobs.Job
	for {
		var message map[string]json.RawMessage
		if err := s.readMessage(&message); err != nil {
			return jobs.Job{}, err
		}
		switch string(message["method"]) {
		case `"item/completed"`:
			if found, ok := completedJob(message["params"], tool); ok {
				job = found
			}
		case `"turn/completed"`:
			return job, validateCompletion(message["params"], thread)
		}
	}
}

func completedJob(raw json.RawMessage, tool string) (jobs.Job, bool) {
	var params map[string]any
	if json.Unmarshal(raw, &params) != nil {
		return jobs.Job{}, false
	}
	item, _ := params["item"].(map[string]any)
	if item["type"] != "mcpToolCall" || item["status"] != "completed" || item["tool"] != tool {
		return jobs.Job{}, false
	}
	result, _ := item["result"].(map[string]any)
	encoded, err := json.Marshal(result["structuredContent"])
	var job jobs.Job
	if err != nil || json.Unmarshal(encoded, &job) != nil {
		return jobs.Job{}, false
	}
	return job, true
}

func validateCompletion(raw json.RawMessage, thread string) error {
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		return err
	}
	turn, _ := params["turn"].(map[string]any)
	if params["threadId"] != thread || turn["status"] != "completed" {
		return errors.New("turn did not complete in original thread")
	}
	return nil
}

func (s *session) expectCompletion(thread, id string) error {
	job, err := s.readJob(thread, "get_job")
	if err != nil {
		return err
	}
	if job.ID != id || job.Result.ExitCode != 7 || job.Result.State != jobs.Failed {
		return errors.New("incorrect delivered job")
	}
	if job.Delivery != jobs.Accepted {
		return errors.New("queue did not confirm acceptance")
	}
	return nil
}

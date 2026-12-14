package appserver

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
)

func TestReadDirectory_UnknownThread_RejectsRequest(t *testing.T) {
	configureHome(t)
	client := Client{NewServer: testLauncher(t).NewServer}
	if _, err := client.ReadDirectory(t.Context(), uuid.NewString()); err == nil {
		t.Fatal("accepted an unknown thread")
	}
}

func configureHome(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("ASYNC_TASKS_TEST_BINARY")
	if binary == "" {
		t.Skip("set ASYNC_TASKS_TEST_BINARY to run the isolated App Server tests")
	}
	home := t.TempDir()
	// Background plugin downloads can outlive the disposable App Server.
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("CODEX_HOME", home)
	t.Setenv("CODEX_SQLITE_HOME", home)
	t.Setenv("ASYNC_TASKS_TEST_MARKER", "inherited")
	config := `model_provider="fixture"
[model_providers.fixture]
name="fixture"
base_url="http://127.0.0.1:1/v1"
wire_api="responses"
`
	if err := os.WriteFile(home+"/config.toml", []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	return binary
}

func (s *session) createThread(params map[string]any) (string, error) {
	raw, err := s.request("thread/start", params)
	if err != nil {
		return "", err
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", err
	}
	var thread threadInfo
	if err := json.Unmarshal(response["thread"], &thread); err != nil {
		return "", err
	}
	if thread.ID == "" {
		return "", errors.New("missing thread ID")
	}
	return thread.ID, nil
}

func (s *session) expectTurn(origin string) error {
	for {
		var message map[string]json.RawMessage
		if err := s.readMessage(&message); err != nil {
			return err
		}
		if string(message["method"]) != `"turn/started"` {
			continue
		}
		var params map[string]any
		if err := json.Unmarshal(message["params"], &params); err != nil {
			return err
		}
		if params["threadId"] != origin {
			return errors.New("turn delivered to wrong thread")
		}
		return nil
	}
}

func testLauncher(t *testing.T) Launcher {
	t.Helper()
	var launcher Launcher
	if name, ok := os.LookupEnv("ASYNC_TASKS_TEST_ZSH_FUNCTION"); ok {
		if err := launcher.SetZshFunction(name); err != nil {
			t.Fatal(err)
		}
	}
	return launcher
}

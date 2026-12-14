package appserver

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/aaudin90/codex_async_tasks/internal/buildinfo"
	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

type session struct {
	input    *json.Encoder
	output   *bufio.Scanner
	sequence int
}

func (s *session) initialize() error {
	info := map[string]string{"name": "codex_async_tasks", "version": buildinfo.Version}
	params := map[string]any{"clientInfo": info, "capabilities": map[string]bool{"experimentalApi": true}}
	if _, err := s.request("initialize", params); err != nil {
		return err
	}
	return s.input.Encode(map[string]string{"method": "initialized"})
}

func (s *session) request(method string, params map[string]any) (json.RawMessage, error) {
	s.sequence++
	message := map[string]any{"id": s.sequence, "method": method, "params": params}
	if err := s.input.Encode(message); err != nil {
		return nil, errors.New("codex request failed")
	}

	for {
		var response map[string]json.RawMessage
		if err := s.readMessage(&response); err != nil {
			return nil, errors.New("codex response unavailable")
		}
		if response["method"] != nil || string(response["id"]) != fmt.Sprint(s.sequence) {
			continue
		}
		if response["error"] != nil || response["result"] == nil || string(response["result"]) == "null" {
			return nil, errors.New("codex rejected " + method)
		}
		return response["result"], nil
	}
}

func (s *session) readMessage(message *map[string]json.RawMessage) error {
	if !s.output.Scan() {
		if err := s.output.Err(); err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	return json.Unmarshal(s.output.Bytes(), message)
}

func (s *session) readThread(thread string) (threadInfo, error) {
	raw, err := s.request("thread/read", map[string]any{"threadId": thread, "includeTurns": false})
	if err != nil {
		return threadInfo{}, err
	}
	var response map[string]threadInfo
	if err := json.Unmarshal(raw, &response); err != nil {
		return threadInfo{}, errors.New("invalid thread response")
	}
	info := response["thread"]
	if info.ID != thread || info.Ephemeral || info.isSpawned() {
		return threadInfo{}, errors.New("expected a saved origin thread outside a spawned agent")
	}
	// An independent server sees a stored thread as notLoaded. Check queue access separately.
	if _, err := s.request("thread/queue/list", map[string]any{"threadId": thread, "limit": 1}); err != nil {
		return threadInfo{}, err
	}
	return info, nil
}

func (s *session) enqueueResult(thread string, job jobs.Job, messageID string) error {
	text := fmt.Sprintf("Background job %s finished. State %s, exit code %d. "+
		"Report the result to the user. Do not run the job again.",
		job.ID, job.Result.State, job.Result.ExitCode)
	params := map[string]any{
		"threadId": thread, "clientUserMessageId": messageID,
		"input": []map[string]string{{"type": "text", "text": text}},
	}
	raw, err := s.request("thread/queue/add", params)
	if err != nil {
		return err
	}
	var response map[string]queueReceipt
	if json.Unmarshal(raw, &response) != nil {
		return errors.New("invalid queue response")
	}
	receipt := response["queuedSubmission"]
	if receipt.ID == "" || receipt.MessageID != messageID {
		return errors.New("missing or mismatched queue receipt")
	}
	return nil
}

package appserver

import (
	"encoding/json"
	"errors"

	"github.com/aaudin90/codex_async_tasks/internal/jobs"
)

type queueReceipt struct {
	ID        string           `json:"id"`
	MessageID string           `json:"clientUserMessageId"`
	Input     []map[string]any `json:"input"`
}

func (s *session) enqueueResults(thread string, results []jobs.Job, messageID string) (queueReceipt, error) {
	if len(results) == 0 {
		return queueReceipt{}, errors.New("empty job batch")
	}
	params := map[string]any{
		"threadId": thread, "clientUserMessageId": messageID,
		"input": []map[string]string{{"type": "text", "text": completionMessage(results)}},
	}
	raw, err := s.request("thread/queue/add", params)
	if err != nil {
		return queueReceipt{}, err
	}
	var response map[string]queueReceipt
	if json.Unmarshal(raw, &response) != nil {
		return queueReceipt{}, errors.New("invalid queue response")
	}
	receipt := response["queuedSubmission"]
	if receipt.ID == "" || receipt.MessageID != messageID {
		return queueReceipt{}, errors.New("missing or mismatched queue receipt")
	}
	return queueReceipt{ID: receipt.ID, MessageID: receipt.MessageID}, nil
}

func (item queueReceipt) matches(original queueReceipt, text string) bool {
	if item.ID != original.ID || item.MessageID != original.MessageID || len(item.Input) != 1 {
		return false
	}
	input := item.Input[0]
	if input["type"] != "text" || input["text"] != text {
		return false
	}
	for key, value := range input {
		switch key {
		case "type", "text":
		case "text_elements", "textElements":
			elements, ok := value.([]any)
			if !ok || len(elements) > 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

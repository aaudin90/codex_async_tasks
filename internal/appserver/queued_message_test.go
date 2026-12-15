package appserver

import (
	"encoding/json"
	"errors"
)

func (s *session) onlyMessage(thread string) (queueReceipt, error) {
	raw, err := s.request("thread/queue/list", map[string]any{"threadId": thread, "limit": 2})
	if err != nil {
		return queueReceipt{}, err
	}
	var response map[string]json.RawMessage
	if err := json.Unmarshal(raw, &response); err != nil {
		return queueReceipt{}, err
	}
	var items []queueReceipt
	if err := json.Unmarshal(response["data"], &items); err != nil {
		return queueReceipt{}, err
	}
	if len(items) != 1 || items[0].ID == "" || len(items[0].Input) != 1 {
		return queueReceipt{}, errors.New("expected one queued message")
	}
	return items[0], nil
}

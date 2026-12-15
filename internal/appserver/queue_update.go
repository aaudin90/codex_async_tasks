package appserver

import (
	"encoding/json"
	"errors"
)

var errSubmissionGone = errors.New("queued submission no longer exists")

// Only an explicit rejection for this ID permits a second write.
func missingSubmission(raw json.RawMessage, params map[string]any) bool {
	if len(raw) == 0 {
		return false
	}
	var failure map[string]any
	if json.Unmarshal(raw, &failure) != nil {
		return false
	}
	id, _ := params["queuedSubmissionId"].(string)
	return id != "" && failure["code"] == float64(-32600) && failure["message"] == "queued submission not found: "+id
}

func (s *session) replaceMessage(thread string, item queueReceipt, text string) error {
	params := map[string]any{"threadId": thread, "queuedSubmissionId": item.ID,
		"input": []map[string]string{{"type": "text", "text": text}}}
	raw, err := s.request("thread/queue/update", params)
	if err != nil {
		return err
	}
	var response map[string]queueReceipt
	if json.Unmarshal(raw, &response) != nil || !response["queuedSubmission"].matches(item, text) {
		return errors.New("invalid queue update receipt")
	}
	return nil
}

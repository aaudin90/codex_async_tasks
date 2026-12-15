package appserver

import (
	"encoding/json"
	"errors"
)

type queuePage struct {
	Items      []queueReceipt `json:"data"`
	NextCursor string         `json:"nextCursor"`
}

func (s *session) pendingMessage(thread string, receipt queueReceipt, text string) (bool, error) {
	params := map[string]any{"threadId": thread, "limit": 50}
	for {
		raw, err := s.request("thread/queue/list", params)
		if err != nil {
			return false, err
		}
		var page queuePage
		if json.Unmarshal(raw, &page) != nil || page.Items == nil {
			return false, errors.New("invalid queue page")
		}
		for _, item := range page.Items {
			if item.ID == receipt.ID {
				return item.matches(receipt, text), nil
			}
		}
		if page.NextCursor == "" {
			return false, nil
		}
		if page.NextCursor == params["cursor"] {
			return false, errors.New("repeated queue cursor")
		}
		params["cursor"] = page.NextCursor
	}
}

package appserver

import "encoding/json"

type threadInfo struct {
	ID        string          `json:"id"`
	Directory string          `json:"cwd"`
	ParentID  string          `json:"parentThreadId"`
	Source    json.RawMessage `json:"source"`
	Ephemeral bool            `json:"ephemeral"`
}

func (info threadInfo) isSpawned() bool {
	if info.ParentID != "" {
		return true
	}
	var source map[string]json.RawMessage
	if json.Unmarshal(info.Source, &source) != nil {
		return false
	}
	var agent map[string]json.RawMessage
	return json.Unmarshal(source["subAgent"], &agent) == nil && agent["thread_spawn"] != nil
}

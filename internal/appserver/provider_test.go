package appserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"
)

func startTestProvider(t *testing.T) *httptest.Server {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		index := count.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"r%d\"}}\n\n", index)
		switch index {
		case 1:
			writeJobRequest(w)
		case 3:
			id := checkCallback(t, r)
			writeToolRequest(w, "get_job", fmt.Sprintf(`{"job_id":%q}`, id), "job2")
		default:
			writeAcknowledgment(w)
		}
		_, _ = fmt.Fprintf(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"r%d\"}}\n\n", index)
	}))
	t.Cleanup(server.Close)
	return server
}

func writeJobRequest(w http.ResponseWriter) {
	script := `[[ "$ASYNC_TASKS_TEST_MARKER" == inherited ]] && head -c 1 "$ASYNC_TASKS_GATE" && : > gate.ok && exit 7`
	args, _ := json.Marshal(map[string]string{"command": script})
	writeToolRequest(w, "start_job", string(args), "job1")
}

func writeToolRequest(w http.ResponseWriter, tool, args, id string) {
	_, _ = fmt.Fprintf(w, `data: {"type":"response.output_item.done","item":{"type":"function_call",`+
		`"namespace":"mcp__codex_async_tasks","name":%q,"arguments":%q,"call_id":%q}}`+"\n\n",
		tool, args, id)
}

func checkCallback(t *testing.T, r *http.Request) string {
	t.Helper()
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		t.Error("could not read the callback request")
		return ""
	}
	pattern := regexp.MustCompile(`Background job ([a-f0-9]{8}) finished. State failed, exit code 7`)
	match := pattern.FindSubmatch(body)
	if len(match) != 2 {
		t.Error("missing callback ID, failure state or exit code in model input")
		return ""
	}
	return string(match[1])
}

func writeAcknowledgment(w http.ResponseWriter) {
	_, _ = fmt.Fprint(w, `data: {"type":"response.output_item.done","item":{"type":"message","role":"assistant",`+
		`"id":"test","content":[{"type":"output_text","text":"ack"}]}}`+"\n\n")
}

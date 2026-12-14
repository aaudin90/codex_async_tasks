package endpoint

import (
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStartJob_NoTrustedThread_RejectsArgumentsAndSessionID(t *testing.T) {
	controller := Controller{}
	request := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
		Meta:      mcp.Meta{"sessionId": uuid.NewString()},
		Arguments: []byte(`{"threadId":"` + uuid.NewString() + `"}`),
	}}
	if _, _, err := controller.startJob(t.Context(), request, startJobInput{Command: "true"}); err == nil {
		t.Fatal("accepted an untrusted destination")
	}
}

func TestStartJob_InvalidCommand_RejectsBeforeDispatch(t *testing.T) {
	controller := Controller{}
	request := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
		Meta: mcp.Meta{"threadId": uuid.NewString()},
	}}
	for _, command := range []string{"", " \t\n", "true\x00false"} {
		if _, _, err := controller.startJob(t.Context(), request, startJobInput{Command: command}); err == nil {
			t.Fatal("accepted invalid Bash input")
		}
	}
}

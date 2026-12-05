package mcpclient_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dedene/mcparcel/internal/elicit"
	"github.com/dedene/mcparcel/internal/mcpclient"
	"github.com/dedene/mcparcel/internal/testutil"
)

// approvalRequest is an input-required result shaped like Google Workspace's
// "Use this data?" approval: one form elicitation with a single enum field.
const approvalRequest = `{"resultType":"input_required","requestState":"state-%d","inputRequests":{"approval_choice":{"method":"elicitation/create","params":{"mode":"form","message":"Allow reading 5 items?","requestedSchema":{"type":"object","properties":{"approval_choice":{"type":"string","enum":["ALLOW_ONCE","DENY_ONCE"],"enumNames":["Allow once","Don't allow"]}},"required":["approval_choice"]}}}}}`

// mrtrServer answers tools/call with input-required results until answer
// returns a final result; it records each call's params.
func mrtrServer(t *testing.T, answer func(round int, p *mcp.CallToolParamsRaw) string) (mcpclient.Session, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	server := testutil.NewFixtureServer()
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(c context.Context, m string, r mcp.Request) (mcp.Result, error) {
			if m != "tools/call" {
				return next(c, m, r)
			}
			round := int(calls.Add(1))
			var out mcp.CallToolResult
			if e := json.Unmarshal([]byte(answer(round, r.(*mcp.CallToolRequest).Params)), &out); e != nil {
				return nil, e
			}
			return &out, nil
		}
	})
	return httpSession(t, server, nil), &calls
}

func responseOf(p *mcp.CallToolParamsRaw) (string, any) {
	r, _ := p.InputResponses["approval_choice"].(*mcp.ElicitResult)
	if r == nil {
		return "", nil
	}
	return r.Action, r.Content["approval_choice"]
}

func TestMultiRoundTripAsksAndRetries(t *testing.T) {
	s, calls := mrtrServer(t, func(round int, p *mcp.CallToolParamsRaw) string {
		if round == 1 {
			return fmt.Sprintf(approvalRequest, round)
		}
		action, choice := responseOf(p)
		return fmt.Sprintf(`{"content":[{"type":"text","text":"state=%s action=%s choice=%v"}]}`, p.RequestState, action, choice)
	})
	var seen []elicit.Prompt
	asker := mcpclient.WithPrompter(ctx(t), &mcpclient.Prompter{Forms: true, Ask: func(_ context.Context, p elicit.Prompt) elicit.Answer {
		seen = append(seen, p)
		return elicit.Answer{Action: "accept", Content: map[string]any{"approval_choice": "ALLOW_ONCE"}}
	}})
	r, e := s.Call(asker, "echo", nil, nil, nil)
	if e != nil || r.NeedsInput || resultText(t, r.JSON) != "state=state-1 action=accept choice=ALLOW_ONCE" || r.Declined != "" {
		t.Fatal(string(r.JSON), e)
	}
	if calls.Load() != 2 || len(seen) != 1 || seen[0].Message != "Allow reading 5 items?" || len(seen[0].Fields) != 1 {
		t.Fatalf("calls %d, prompts %#v", calls.Load(), seen)
	}
}

// Without a user to ask, the call declines and the server's answer stands,
// with the decline reported.
func TestMultiRoundTripWithoutPrompterDeclines(t *testing.T) {
	s, calls := mrtrServer(t, func(round int, p *mcp.CallToolParamsRaw) string {
		if round == 1 {
			return fmt.Sprintf(approvalRequest, round)
		}
		action, _ := responseOf(p)
		return `{"isError":true,"content":[{"type":"text","text":"action=` + action + `"}]}`
	})
	r, e := s.Call(ctx(t), "echo", nil, nil, nil)
	if e != nil || !r.IsError || resultText(t, r.JSON) != "action=decline" || r.Declined != "Allow reading 5 items?" || r.DeclineReason != "unavailable" || calls.Load() != 2 {
		t.Fatal(string(r.JSON), r.Declined, r.DeclineReason, calls.Load(), e)
	}
}

// Sampling and roots are not offered: such a result stays input-required.
func TestMultiRoundTripUnsupportedRequestNotRetried(t *testing.T) {
	s, calls := mrtrServer(t, func(int, *mcp.CallToolParamsRaw) string {
		return `{"resultType":"input_required","requestState":"x","inputRequests":{"roots":{"method":"roots/list","params":{}}}}`
	})
	r, e := s.Call(ctx(t), "echo", nil, nil, nil)
	code(t, e, "input_required")
	if !r.NeedsInput || calls.Load() != 1 {
		t.Fatal(string(r.JSON), calls.Load())
	}
}

func TestMultiRoundTripBounded(t *testing.T) {
	s, calls := mrtrServer(t, func(round int, _ *mcp.CallToolParamsRaw) string {
		return fmt.Sprintf(approvalRequest, round)
	})
	asker := mcpclient.WithPrompter(ctx(t), &mcpclient.Prompter{Forms: true, Ask: func(context.Context, elicit.Prompt) elicit.Answer {
		return elicit.Answer{Action: "accept", Content: map[string]any{"approval_choice": "ALLOW_ONCE"}}
	}})
	r, e := s.Call(asker, "echo", nil, nil, nil)
	code(t, e, "input_required")
	if !r.NeedsInput || calls.Load() != 10 {
		t.Fatal(calls.Load())
	}
}

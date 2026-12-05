package mcpclient

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxInputRounds bounds one call's input-required rounds (multi round-trip
// requests, SEP-2322), the first send included, as the SDK's own loop does.
const maxInputRounds = 10

// answerInputRequests answers an input-required result's form elicitations
// through the call's prompter, in request ID order, and returns the responses
// and the opaque state to send the call again with. A request other than an
// elicitation, or a result without requests, leaves the result as it is
// (false): MCParcel offers neither sampling nor roots, and an empty set asks
// for nothing it could answer.
func (s *session) answerInputRequests(ctx context.Context, raw json.RawMessage) (mcp.InputResponseMap, string, bool) {
	var res struct {
		InputRequests mcp.InputRequestMap `json:"inputRequests"`
		RequestState  string              `json:"requestState"`
	}
	if json.Unmarshal(raw, &res) != nil || len(res.InputRequests) == 0 {
		return nil, "", false
	}
	ids := make([]string, 0, len(res.InputRequests))
	for id, req := range res.InputRequests {
		if _, ok := req.(*mcp.ElicitParams); !ok {
			return nil, "", false
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	responses := make(mcp.InputResponseMap, len(ids))
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil, "", false
		}
		responses[id] = s.answer(ctx, res.InputRequests[id].(*mcp.ElicitParams))
	}
	return responses, res.RequestState, true
}

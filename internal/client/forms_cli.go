package client

import (
	"encoding/json"
	"net/http"
	"strings"
)

// FormsRead calls POST /api/forms/read.
func (c *Client) FormsRead(op string, input map[string]any) (any, error) {
	if input == nil {
		input = map[string]any{}
	}
	return c.Must(http.MethodPost, "/api/forms/read", map[string]any{
		"op":    op,
		"input": input,
	})
}

// FormsAgentWrite calls POST /api/forms/agent-write (used by CLI and MCP).
func (c *Client) FormsAgentWrite(op string, input map[string]any, idempotencyKey, reportedAgent string) (any, error) {
	if input == nil {
		input = map[string]any{}
	}
	body := map[string]any{
		"op":    op,
		"input": input,
	}
	if idempotencyKey != "" {
		body["idempotency_key"] = idempotencyKey
	}
	if reportedAgent != "" {
		body["reported_agent"] = reportedAgent
	}
	return c.Must(http.MethodPost, "/api/forms/agent-write", body)
}

// Search runs full-text search across a configured Forms index.
func (c *Client) Search(query string, o SearchOptions) (any, error) {
	index := strings.TrimSpace(o.Index)
	if index == "" {
		index = "forms"
	}
	limit := o.Limit
	if limit <= 0 {
		limit = 20
	}
	body := map[string]any{
		"index":  index,
		"query":  query,
		"limit":  limit,
		"offset": o.Offset,
	}
	if o.Generation != "" {
		body["expectedGeneration"] = o.Generation
	}
	return c.Must(http.MethodPost, "/api/context/search", body)
}

func parseJSONObjectArg(raw []byte) (map[string]any, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, fail(2, "input must be a JSON object: %v", err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

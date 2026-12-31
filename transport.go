package litmus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// envelope is the {"data": ...} wrapper used by most, but not all, REST endpoints.
type envelope[T any] struct {
	Data T `json:"data"`
}

// ignored is the response type of calls whose body carries nothing useful.
type ignored = json.RawMessage

// rest calls an endpoint of the authentication service and decodes its body into T.
func (c *Client) rest[T any](ctx context.Context, method, path string, body any) (T, error) {
	var out T
	status, raw, err := c.send(ctx, method, path, body)
	if err != nil {
		return out, err
	}
	if status != http.StatusOK {
		return out, newRESTError(status, raw)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("decode response of %s %s: %w", method, path, err)
	}
	return out, nil
}

// graphql runs a document and decodes the given top-level field of its result into T.
func (c *Client) graphql[T any](ctx context.Context, field, document string, variables map[string]any) (T, error) {
	status, raw, err := c.send(ctx, http.MethodPost, c.graphQLPath, map[string]any{
		"query":     document,
		"variables": variables,
	})
	if err != nil {
		var none T
		return none, err
	}
	return decodeGraphQL[T](field, status, raw)
}

// decodeGraphQL decodes a top-level field of a GraphQL result into T.
func decodeGraphQL[T any](field string, status int, raw []byte) (T, error) {
	var out T
	var result struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []graphQLError             `json:"errors"`
	}
	err := json.Unmarshal(raw, &result)
	// Failed validation answers 422 with a regular GraphQL error body.
	if len(result.Errors) > 0 {
		return out, newGraphQLError(status, result.Errors)
	}
	if status != http.StatusOK {
		return out, newRESTError(status, raw)
	}
	if err != nil {
		return out, fmt.Errorf("decode %s response: %w", field, err)
	}
	// The schema lets results be null; treating that as empty would hide a failure.
	value, ok := result.Data[field]
	if !ok || string(value) == "null" {
		return out, fmt.Errorf("decode %s response: no data", field)
	}
	if err := json.Unmarshal(value, &out); err != nil {
		return out, fmt.Errorf("decode %s response: %w", field, err)
	}
	return out, nil
}

func (c *Client) send(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("encode request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, payload)
	if err != nil {
		return 0, nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	// Litmus needs it to write the manifests of agents.
	req.Header.Set("Referer", c.baseURL)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = res.Body.Close() }()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, nil, fmt.Errorf("read response of %s %s: %w", method, path, err)
	}
	return res.StatusCode, raw, nil
}

// Package litmus is a thin client for the Litmus Chaos control plane
// (ChaosCenter). It targets Litmus 3.33.0 and has no third-party dependencies.
package litmus

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to a Litmus control plane. Create one with [New]. It is safe for
// concurrent use.
type Client struct {
	baseURL     string
	graphQLPath string
	token       string
	httpClient  *http.Client
}

// Credentials authenticate the client. Token wins when it is set; otherwise
// Username and Password are exchanged for a session token.
type Credentials struct {
	Token    string
	Username string
	Password string
}

// Option customises a [Client].
type Option func(*Client)

// WithHTTPClient replaces the default HTTP client, which times out after 30 seconds.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) { c.httpClient = httpClient }
}

// WithGraphQLPath overrides the path of the GraphQL endpoint, "/api/query" by default.
func WithGraphQLPath(path string) Option {
	return func(c *Client) { c.graphQLPath = "/" + strings.TrimLeft(path, "/") }
}

// New returns a client for the control plane at host, such as
// "https://litmus.example.com". It calls the server only when it has to log in
// with a username and password. The session token from that login expires, so
// long-running programs should use an API token.
func New(ctx context.Context, host string, credentials Credentials, options ...Option) (*Client, error) {
	base, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("parse host: %w", err)
	}
	if (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, fmt.Errorf("invalid host %q: expected http(s)://host", host)
	}

	c := &Client{
		baseURL:     strings.TrimRight(base.String(), "/"),
		graphQLPath: "/api/query",
		token:       credentials.Token,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
	for _, option := range options {
		option(c)
	}

	if c.token == "" {
		if err := c.login(ctx, credentials); err != nil {
			return nil, fmt.Errorf("log in: %w", err)
		}
	}
	return c, nil
}

func (c *Client) login(ctx context.Context, credentials Credentials) error {
	if err := require("username", credentials.Username, "password", credentials.Password); err != nil {
		return err
	}
	session, err := c.rest[struct {
		AccessToken string `json:"accessToken"`
	}](ctx, http.MethodPost, "/auth/login", map[string]string{
		"username": credentials.Username,
		"password": credentials.Password,
	})
	if err != nil {
		return err
	}
	if session.AccessToken == "" {
		return errors.New("the server did not return an access token")
	}
	c.token = session.AccessToken
	return nil
}

package litmus

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// APIToken lets a program act as the user who created it.
type APIToken struct {
	Name      string `json:"name"`
	Token     string `json:"token"`
	CreatedAt Time   `json:"created_at"`
	ExpiresAt Time   `json:"expires_at"`
}

// CreateAPIToken creates a token for the current user that expires after some days, and
// returns it.
//
// Litmus gives the same token twice to a user who asks for the same expiration within a
// second, or who logs in within the second of creating a one-day token. Deleting one
// then revokes the other.
func (c *Client) CreateAPIToken(ctx context.Context, name string, days int) (string, error) {
	if err := require("token name", name); err != nil {
		return "", err
	}
	if days < 1 {
		return "", fmt.Errorf("create API token %q: it has to last at least 1 day, not %d", name, days)
	}
	userID, err := c.currentUserID()
	if err != nil {
		return "", fmt.Errorf("create API token %q: %w", name, err)
	}
	created, err := c.rest[struct {
		AccessToken string `json:"accessToken"`
	}](ctx, http.MethodPost, "/auth/create_token", map[string]any{
		"user_id": userID, "name": name, "days_until_expiration": days,
	})
	if err != nil {
		return "", fmt.Errorf("create API token %q: %w", name, err)
	}
	return created.AccessToken, nil
}

// ListAPITokens lists the tokens of the current user, expired ones included.
func (c *Client) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	userID, err := c.currentUserID()
	if err != nil {
		return nil, fmt.Errorf("list API tokens: %w", err)
	}
	list, err := c.rest[struct {
		Tokens []APIToken `json:"apiTokens"`
	}](ctx, http.MethodGet, "/auth/token/"+url.PathEscape(userID), nil)
	if err != nil {
		return nil, fmt.Errorf("list API tokens: %w", err)
	}
	for i, token := range list.Tokens {
		// Unlike any other date, this one comes in seconds.
		if !token.ExpiresAt.IsZero() {
			list.Tokens[i].ExpiresAt = Time{time.Unix(token.ExpiresAt.UnixMilli(), 0)}
		}
	}
	return list.Tokens, nil
}

// DeleteAPIToken deletes a token of the current user, which stops working at once.
func (c *Client) DeleteAPIToken(ctx context.Context, token string) error {
	if err := require("token", token); err != nil {
		return err
	}
	userID, err := c.currentUserID()
	if err != nil {
		return fmt.Errorf("delete API token: %w", err)
	}
	if _, err := c.rest[ignored](ctx, http.MethodPost, "/auth/remove_token", map[string]string{"userID": userID, "token": token}); err != nil {
		return fmt.Errorf("delete API token: %w", err)
	}
	return nil
}

// Logout revokes the token of this client, which cannot be used afterwards. That
// includes an API token given in [Credentials].
func (c *Client) Logout(ctx context.Context) error {
	if _, err := c.rest[ignored](ctx, http.MethodPost, "/auth/logout", nil); err != nil {
		return fmt.Errorf("log out: %w", err)
	}
	return nil
}

// currentUserID reads the user ID out of the token, which is a JWT. The server checks it.
func (c *Client) currentUserID() (string, error) {
	var claims struct {
		UserID string `json:"uid"`
	}
	if parts := strings.Split(c.token, "."); len(parts) == 3 {
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err == nil && json.Unmarshal(payload, &claims) == nil && claims.UserID != "" {
			return claims.UserID, nil
		}
	}
	return "", errors.New("the token of this client does not tell who the user is")
}

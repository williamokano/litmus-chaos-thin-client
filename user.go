package litmus

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Role is the role of a user in the whole control plane.
type Role string

// Roles a user can have.
const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// User is an account of the control plane.
type User struct {
	Audit
	ID       string `json:"userID"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     Role   `json:"role"`
	// DeactivatedAt is zero for active users.
	DeactivatedAt Time `json:"deactivatedAt,omitzero"`
	// IsInitialLogin is true until the user changes the password they were given.
	IsInitialLogin bool `json:"isInitialLogin"`
}

// CreateUserRequest describes a new user. Email and Name are optional.
type CreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     Role   `json:"role"`
	Email    string `json:"email,omitzero"`
	Name     string `json:"name,omitzero"`
}

// UpdateProfileRequest changes the caller's details. Empty fields are kept.
type UpdateProfileRequest struct {
	Email string `json:"email,omitzero"`
	Name  string `json:"name,omitzero"`
}

// CreateUser creates a user, who has to change the password before doing
// anything else. Only admins can call it.
func (c *Client) CreateUser(ctx context.Context, request CreateUserRequest) (*User, error) {
	if err := require("username", request.Username, "password", request.Password, "role", string(request.Role)); err != nil {
		return nil, err
	}
	user, err := c.rest[User](ctx, http.MethodPost, "/auth/create_user", request)
	if err != nil {
		return nil, fmt.Errorf("create user %q: %w", request.Username, err)
	}
	return &user, nil
}

// GetUser returns a user by ID. Users can get themselves; admins, anyone.
func (c *Client) GetUser(ctx context.Context, userID string) (*User, error) {
	if err := require("user ID", userID); err != nil {
		return nil, err
	}
	user, err := c.rest[User](ctx, http.MethodGet, "/auth/get_user/"+url.PathEscape(userID), nil)
	if err != nil {
		return nil, fmt.Errorf("get user %s: %w", userID, err)
	}
	return &user, nil
}

// FindUserByUsername returns a user by username. Users can find themselves;
// admins, anyone.
func (c *Client) FindUserByUsername(ctx context.Context, username string) (*User, error) {
	if err := require("username", username); err != nil {
		return nil, err
	}
	// This endpoint leaves the role out, so it only serves to find the ID.
	res, err := c.rest[envelope[struct {
		ID string `json:"id"`
	}]](ctx, http.MethodGet, "/auth/get_user_with_project/"+url.PathEscape(username), nil)
	if err != nil {
		return nil, fmt.Errorf("find user %q: %w", username, err)
	}
	return c.GetUser(ctx, res.Data.ID)
}

// ListUsers lists every user. Only admins can call it.
func (c *Client) ListUsers(ctx context.Context) ([]User, error) {
	users, err := c.rest[[]User](ctx, http.MethodGet, "/auth/users", nil)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

// UpdateProfile changes the caller's own details. Litmus has no way to change
// those of another user.
func (c *Client) UpdateProfile(ctx context.Context, request UpdateProfileRequest) error {
	if _, err := c.rest[ignored](ctx, http.MethodPost, "/auth/update/details", request); err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	return nil
}

// UpdatePassword changes the caller's own password.
func (c *Client) UpdatePassword(ctx context.Context, oldPassword, newPassword string) error {
	if err := require("old password", oldPassword, "new password", newPassword); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, "/auth/update/password", map[string]string{
		"oldPassword": oldPassword,
		"newPassword": newPassword,
	})
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}

// ResetPassword sets the password of another user. Only admins can call it.
func (c *Client) ResetPassword(ctx context.Context, username, newPassword string) error {
	if err := require("username", username, "new password", newPassword); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, "/auth/reset/password", map[string]string{
		"username":    username,
		"newPassword": newPassword,
	})
	if err != nil {
		return fmt.Errorf("reset password of user %q: %w", username, err)
	}
	return nil
}

// DeactivateUser blocks a user from logging in. Litmus cannot delete users, so
// this is the closest alternative. Only admins can call it.
func (c *Client) DeactivateUser(ctx context.Context, username string) error {
	return c.setUserState(ctx, "deactivate", username, true)
}

// ReactivateUser undoes [Client.DeactivateUser]. Only admins can call it.
func (c *Client) ReactivateUser(ctx context.Context, username string) error {
	return c.setUserState(ctx, "reactivate", username, false)
}

func (c *Client) setUserState(ctx context.Context, action, username string, deactivate bool) error {
	if err := require("username", username); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, "/auth/update/state", map[string]any{
		"username":     username,
		"isDeactivate": deactivate,
	})
	if err != nil {
		return fmt.Errorf("%s user %q: %w", action, username, err)
	}
	return nil
}

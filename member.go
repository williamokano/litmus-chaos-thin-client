package litmus

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// MemberRole is the role of a user inside a project.
type MemberRole string

// Roles a member can have. Executor was called Editor in older Litmus versions.
const (
	MemberRoleOwner    MemberRole = "Owner"
	MemberRoleExecutor MemberRole = "Executor"
	MemberRoleViewer   MemberRole = "Viewer"
)

// InvitationState is the state of a user's invitation to a project.
type InvitationState string

// States an invitation goes through.
const (
	InvitationPending  InvitationState = "Pending"
	InvitationAccepted InvitationState = "Accepted"
	InvitationDeclined InvitationState = "Declined"
	InvitationExited   InvitationState = "Exited"
)

// Member is a user of a project, including users who were only invited.
type Member struct {
	UserID        string          `json:"userID"`
	Username      string          `json:"username"`
	Email         string          `json:"email"`
	Name          string          `json:"name"`
	Role          MemberRole      `json:"role"`
	Invitation    InvitationState `json:"invitation"`
	JoinedAt      Time            `json:"joinedAt"`
	DeactivatedAt Time            `json:"deactivatedAt,omitzero"`
}

// Invitation is an invitation as seen by the invited user.
type Invitation struct {
	ProjectID    string     `json:"projectID"`
	ProjectName  string     `json:"projectName"`
	ProjectOwner Member     `json:"projectOwner"`
	Role         MemberRole `json:"invitationRole"`
}

type memberRequest struct {
	ProjectID string     `json:"projectID"`
	UserID    string     `json:"userID,omitzero"`
	Role      MemberRole `json:"role,omitzero"`
}

// ListMembers lists everyone in a project, whatever the state of their
// invitation: check [Member.Invitation] to tell them apart.
func (c *Client) ListMembers(ctx context.Context, projectID string) ([]Member, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	res, err := c.rest[envelope[[]Member]](ctx, http.MethodGet, "/auth/get_project_members/"+url.PathEscape(projectID)+"/all", nil)
	if err != nil {
		return nil, fmt.Errorf("list members of project %s: %w", projectID, err)
	}
	return res.Data, nil
}

// ListInvitableUsers lists the users who are not members of a project, nor invited to it.
func (c *Client) ListInvitableUsers(ctx context.Context, projectID string) ([]User, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	res, err := c.rest[envelope[[]User]](ctx, http.MethodGet, "/auth/invite_users/"+url.PathEscape(projectID), nil)
	if err != nil {
		return nil, fmt.Errorf("list users to invite to project %s: %w", projectID, err)
	}
	return res.Data, nil
}

// InviteMember invites a user to a project. The user joins after accepting.
// Inviting someone who has not accepted yet updates the offered role.
func (c *Client) InviteMember(ctx context.Context, projectID, userID string, role MemberRole) error {
	return c.changeMember(ctx, "invite member", "/auth/send_invitation", projectID, userID, role)
}

// UpdateMemberRole changes the role of a member other than the caller.
func (c *Client) UpdateMemberRole(ctx context.Context, projectID, userID string, role MemberRole) error {
	return c.changeMember(ctx, "update member role", "/auth/update_member_role", projectID, userID, role)
}

func (c *Client) changeMember(ctx context.Context, action, path, projectID, userID string, role MemberRole) error {
	if err := require("project ID", projectID, "user ID", userID, "role", string(role)); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, path, memberRequest{ProjectID: projectID, UserID: userID, Role: role})
	if err != nil {
		return fmt.Errorf("%s %s of project %s: %w", action, userID, projectID, err)
	}
	return nil
}

// RemoveMember removes a member, or withdraws a pending invitation. The caller
// cannot remove themselves; see [Client.LeaveProject].
func (c *Client) RemoveMember(ctx context.Context, projectID, userID string) error {
	if err := require("project ID", projectID, "user ID", userID); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, "/auth/remove_invitation", memberRequest{ProjectID: projectID, UserID: userID})
	if err != nil {
		return fmt.Errorf("remove member %s of project %s: %w", userID, projectID, err)
	}
	return nil
}

// ListInvitations lists the caller's pending invitations.
func (c *Client) ListInvitations(ctx context.Context) ([]Invitation, error) {
	res, err := c.rest[envelope[[]Invitation]](ctx, http.MethodGet, "/auth/list_invitations_with_filters/"+string(InvitationPending), nil)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	return res.Data, nil
}

// AcceptInvitation accepts the caller's invitation to a project.
func (c *Client) AcceptInvitation(ctx context.Context, projectID string) error {
	return c.changeOwnMembership(ctx, "accept invitation to", "/auth/accept_invitation", projectID, "")
}

// DeclineInvitation declines the caller's invitation to a project.
func (c *Client) DeclineInvitation(ctx context.Context, projectID string) error {
	return c.changeOwnMembership(ctx, "decline invitation to", "/auth/decline_invitation", projectID, "")
}

// GetProjectRole returns the role of the caller in a project. It is empty if the project
// exists but the caller is not a member, or has not accepted the invitation.
//
// Any user can ask about any project, and the error matches [ErrNotFound] if it does not
// exist, unlike the one of [Client.GetProject].
func (c *Client) GetProjectRole(ctx context.Context, projectID string) (MemberRole, error) {
	if err := require("project ID", projectID); err != nil {
		return "", err
	}
	res, err := c.rest[struct {
		Role MemberRole `json:"role"`
	}](ctx, http.MethodGet, "/auth/get_project_role/"+url.PathEscape(projectID), nil)
	if err != nil {
		return "", fmt.Errorf("get role in project %s: %w", projectID, err)
	}
	switch res.Role {
	case "":
		return "", fmt.Errorf("get role in project %s: the server did not return a role", projectID)
	case "N/A": // the answer without an accepted invitation
		return "", nil
	}
	return res.Role, nil
}

// LeaveProject removes the caller from a project. The last owner cannot leave.
func (c *Client) LeaveProject(ctx context.Context, projectID string) error {
	// The server protects the last owner only when the request states the role.
	role, err := c.GetProjectRole(ctx, projectID)
	if err != nil {
		return err
	}
	return c.changeOwnMembership(ctx, "leave", "/auth/leave_project", projectID, role)
}

func (c *Client) changeOwnMembership(ctx context.Context, action, path, projectID string, role MemberRole) error {
	if err := require("project ID", projectID); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, path, memberRequest{ProjectID: projectID, Role: role})
	if err != nil {
		return fmt.Errorf("%s project %s: %w", action, projectID, err)
	}
	return nil
}

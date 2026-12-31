package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListMembers(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListMembers(ctx, o.ProjectID)
}

func InviteMember(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.InviteMember(ctx, o.ProjectID, o.UserID, litmus.MemberRole(o.Role))
}

func UpdateMemberRole(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.UpdateMemberRole(ctx, o.ProjectID, o.UserID, litmus.MemberRole(o.Role))
}

func RemoveMember(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.RemoveMember(ctx, o.ProjectID, o.UserID)
}

func ListInvitations(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return c.ListInvitations(ctx)
}

func AcceptInvitation(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.AcceptInvitation(ctx, o.ProjectID)
}

func DeclineInvitation(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeclineInvitation(ctx, o.ProjectID)
}

func GetProjectRole(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	role, err := c.GetProjectRole(ctx, o.ProjectID)
	return string(role), err
}

func LeaveProject(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.LeaveProject(ctx, o.ProjectID)
}

func ListInvitableUsers(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListInvitableUsers(ctx, o.ProjectID)
}

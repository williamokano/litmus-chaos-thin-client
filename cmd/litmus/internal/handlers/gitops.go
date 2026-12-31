package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func GetGitOps(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetGitOps(ctx, o.ProjectID)
}

func EnableGitOps(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	auth, err := gitAuth(o)
	if err != nil {
		return nil, err
	}
	return nil, c.EnableGitOps(ctx, o.ProjectID, litmus.GitOpsSpec{URL: o.URL, Branch: o.Branch, GitAuth: auth})
}

func UpdateGitOps(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	auth, err := gitAuth(o)
	if err != nil {
		return nil, err
	}
	return nil, c.UpdateGitOps(ctx, o.ProjectID, litmus.GitOpsSpec{URL: o.URL, Branch: o.Branch, GitAuth: auth})
}

func DisableGitOps(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DisableGitOps(ctx, o.ProjectID)
}

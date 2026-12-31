package litmus

import (
	"context"
	"fmt"
)

// GitOps tells how the experiments of a project are kept in a git repository.
type GitOps struct {
	Enabled  bool        `json:"enabled"`
	URL      string      `json:"repoURL"`
	Branch   string      `json:"branch"`
	AuthType GitAuthType `json:"authType"`
}

// GitOpsSpec chooses the repository for the experiments of a project. URL and Branch
// are mandatory. So are credentials, because Litmus writes to the repository.
type GitOpsSpec struct {
	URL    string `json:"repoURL"`
	Branch string `json:"branch"`
	GitAuth
}

// GetGitOps returns the GitOps settings of a project.
func (c *Client) GetGitOps(ctx context.Context, projectID string) (*GitOps, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	settings, err := c.graphql[GitOps](ctx, "getGitOpsDetails", `query ($projectID: ID!) {
		getGitOpsDetails(projectID: $projectID) { enabled repoURL branch authType }
	}`, map[string]any{"projectID": projectID})
	if err != nil {
		return nil, fmt.Errorf("get GitOps of project %s: %w", projectID, err)
	}
	return &settings, nil
}

// EnableGitOps starts to keep the experiments of a project in a git repository.
//
// Litmus 3.33.0 always fails with "is a directory", because of
// https://github.com/litmuschaos/litmus/issues/5602.
func (c *Client) EnableGitOps(ctx context.Context, projectID string, spec GitOpsSpec) error {
	return c.saveGitOps(ctx, "enable", "enableGitOps", projectID, spec)
}

// UpdateGitOps moves a project that has GitOps enabled to another repository, branch or
// credentials. It replaces every setting.
func (c *Client) UpdateGitOps(ctx context.Context, projectID string, spec GitOpsSpec) error {
	return c.saveGitOps(ctx, "update", "updateGitOps", projectID, spec)
}

func (c *Client) saveGitOps(ctx context.Context, action, field, projectID string, spec GitOpsSpec) error {
	if err := require("project ID", projectID, "git URL", spec.URL, "git branch", spec.Branch, "git login type", string(spec.Type)); err != nil {
		return err
	}
	if err := spec.complete(); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, field, `mutation ($projectID: ID!, $configurations: GitConfig!) {
		`+field+`(projectID: $projectID, configurations: $configurations)
	}`, map[string]any{"projectID": projectID, "configurations": spec})
	if err != nil {
		return fmt.Errorf("%s GitOps of project %s: %w", action, projectID, err)
	}
	return nil
}

// DisableGitOps stops keeping the experiments of a project in git. The repository is not
// changed. It does nothing if GitOps is not enabled.
func (c *Client) DisableGitOps(ctx context.Context, projectID string) error {
	if err := require("project ID", projectID); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "disableGitOps", `mutation ($projectID: ID!) {
		disableGitOps(projectID: $projectID)
	}`, map[string]any{"projectID": projectID})
	if err != nil {
		return fmt.Errorf("disable GitOps of project %s: %w", projectID, err)
	}
	return nil
}

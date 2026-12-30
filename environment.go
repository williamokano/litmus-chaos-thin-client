package litmus

import (
	"context"
	"fmt"
	"strings"
)

// EnvironmentType tells production environments apart.
type EnvironmentType string

// Types an environment can have.
const (
	EnvironmentTypeProd    EnvironmentType = "PROD"
	EnvironmentTypeNonProd EnvironmentType = "NON_PROD"
)

// Environment groups the chaos infrastructures of a project.
type Environment struct {
	Audit
	ProjectID   string          `json:"projectID"`
	ID          string          `json:"environmentID"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Tags        []string        `json:"tags"`
	Type        EnvironmentType `json:"type"`
	InfraIDs    []string        `json:"infraIDs"`
}

const environmentFields = `{
	projectID environmentID name description tags type infraIDs isRemoved
	createdAt createdBy { userID username email }
	updatedAt updatedBy { userID username email }
}`

// CreateEnvironmentRequest describes a new environment. Name and Type are
// mandatory; an empty ID is derived from the name, as the control plane UI does.
//
// Litmus requires IDs to be unique across all projects, and keeps them taken
// after the environment is deleted. Set ID when names can repeat.
type CreateEnvironmentRequest struct {
	ID          string          `json:"environmentID"`
	Name        string          `json:"name"`
	Type        EnvironmentType `json:"type"`
	Description string          `json:"description"`
	Tags        []string        `json:"tags,omitzero"`
}

// UpdateEnvironmentRequest changes an environment. Nil fields are kept; an empty,
// non-nil Tags removes every tag.
type UpdateEnvironmentRequest struct {
	ID          string           `json:"environmentID"`
	Name        *string          `json:"name,omitzero"`
	Type        *EnvironmentType `json:"type,omitzero"`
	Description *string          `json:"description,omitzero"`
	Tags        []string         `json:"tags,omitzero"`
}

// EnvironmentFilter keeps the environments that match every field that is set.
type EnvironmentFilter struct {
	// Name and Description are case-insensitive regular expressions.
	Name        string          `json:"name,omitzero"`
	Description string          `json:"description,omitzero"`
	Type        EnvironmentType `json:"type,omitzero"`
	Tags        []string        `json:"tags,omitzero"`
}

// EnvironmentSortField is a field environments can be sorted by.
type EnvironmentSortField string

// Fields accepted by [EnvironmentSort].
const (
	EnvironmentSortByName EnvironmentSortField = "NAME"
	EnvironmentSortByTime EnvironmentSortField = "TIME"
)

// EnvironmentSort orders environments.
type EnvironmentSort struct {
	Field     EnvironmentSortField `json:"field"`
	Ascending bool                 `json:"ascending"`
}

// ListEnvironmentsRequest filters, sorts and pages environments. The zero value
// returns the first 15.
type ListEnvironmentsRequest struct {
	IDs        []string           `json:"environmentIDs,omitzero"`
	Pagination *Pagination        `json:"pagination,omitzero"`
	Filter     *EnvironmentFilter `json:"filter,omitzero"`
	Sort       *EnvironmentSort   `json:"sort,omitzero"`
}

// EnvironmentList is a page of environments. Total counts every match, not just the page.
type EnvironmentList struct {
	Environments []Environment `json:"environments"`
	Total        int           `json:"totalNoOfEnvironments"`
}

// CreateEnvironment creates an environment in a project.
func (c *Client) CreateEnvironment(ctx context.Context, projectID string, request CreateEnvironmentRequest) (*Environment, error) {
	if err := require("project ID", projectID, "environment name", request.Name, "environment type", string(request.Type)); err != nil {
		return nil, err
	}
	if request.ID == "" {
		request.ID = environmentIDFromName(request.Name)
	}
	environment, err := c.graphql[Environment](ctx, "createEnvironment", `mutation ($projectID: ID!, $request: CreateEnvironmentRequest) {
		createEnvironment(projectID: $projectID, request: $request) `+environmentFields+`
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("create environment %q in project %s: %w", request.Name, projectID, err)
	}
	return &environment, nil
}

// environmentIDFromName mimics the ID suggested by the control plane UI.
func environmentIDFromName(name string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "_").Replace(name)
}

// GetEnvironment returns an environment by ID.
func (c *Client) GetEnvironment(ctx context.Context, projectID, environmentID string) (*Environment, error) {
	if err := require("project ID", projectID, "environment ID", environmentID); err != nil {
		return nil, err
	}
	environment, err := c.graphql[Environment](ctx, "getEnvironment", `query ($projectID: ID!, $environmentID: ID!) {
		getEnvironment(projectID: $projectID, environmentID: $environmentID) `+environmentFields+`
	}`, map[string]any{"projectID": projectID, "environmentID": environmentID})
	if err != nil {
		return nil, fmt.Errorf("get environment %s of project %s: %w", environmentID, projectID, err)
	}
	return &environment, nil
}

// ListEnvironments lists the environments of a project.
func (c *Client) ListEnvironments(ctx context.Context, projectID string, request ListEnvironmentsRequest) (*EnvironmentList, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	list, err := c.graphql[EnvironmentList](ctx, "listEnvironments", `query ($projectID: ID!, $request: ListEnvironmentRequest) {
		listEnvironments(projectID: $projectID, request: $request) {
			totalNoOfEnvironments
			environments `+environmentFields+`
		}
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("list environments of project %s: %w", projectID, err)
	}
	return &list, nil
}

// UpdateEnvironment changes the fields set in the request and keeps the others.
// Litmus also reports success when the environment does not exist.
func (c *Client) UpdateEnvironment(ctx context.Context, projectID string, request UpdateEnvironmentRequest) error {
	if err := require("project ID", projectID, "environment ID", request.ID); err != nil {
		return err
	}
	_, err := c.graphql[string](ctx, "updateEnvironment", `mutation ($projectID: ID!, $request: UpdateEnvironmentRequest) {
		updateEnvironment(projectID: $projectID, request: $request)
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return fmt.Errorf("update environment %s of project %s: %w", request.ID, projectID, err)
	}
	return nil
}

// DeleteEnvironment deletes an environment.
func (c *Client) DeleteEnvironment(ctx context.Context, projectID, environmentID string) error {
	if err := require("project ID", projectID, "environment ID", environmentID); err != nil {
		return err
	}
	_, err := c.graphql[string](ctx, "deleteEnvironment", `mutation ($projectID: ID!, $environmentID: ID!) {
		deleteEnvironment(projectID: $projectID, environmentID: $environmentID)
	}`, map[string]any{"projectID": projectID, "environmentID": environmentID})
	if err != nil {
		return fmt.Errorf("delete environment %s of project %s: %w", environmentID, projectID, err)
	}
	return nil
}

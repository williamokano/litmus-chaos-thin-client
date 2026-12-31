package litmus

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Project groups environments, experiments and members.
type Project struct {
	Audit
	ID          string   `json:"projectID"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	State       string   `json:"state"`
	Members     []Member `json:"members"`
}

// CreateProjectRequest describes a new project. Only Name is mandatory.
type CreateProjectRequest struct {
	Name        string   `json:"projectName"`
	Description string   `json:"description,omitzero"`
	Tags        []string `json:"tags,omitzero"`
}

// ProjectSortField is a field projects can be sorted by.
type ProjectSortField string

// Fields accepted by [ListProjectsRequest].
const (
	ProjectSortByName ProjectSortField = "name"
	ProjectSortByTime ProjectSortField = "time"
)

// ListProjectsRequest filters, sorts and pages projects. The zero value returns
// the 15 most recently updated ones.
type ListProjectsRequest struct {
	// Name keeps projects whose name matches this case-insensitive regular expression.
	Name string
	// CreatedByMe keeps projects created by the caller, or by others when false.
	CreatedByMe *bool
	SortBy      ProjectSortField
	Ascending   bool
	// Pagination is capped by the server at 50 projects a page.
	Pagination *Pagination
}

func (r ListProjectsRequest) query() url.Values {
	query := url.Values{}
	if r.Name != "" {
		query.Set("projectName", r.Name)
	}
	if r.CreatedByMe != nil {
		query.Set("createdByMe", strconv.FormatBool(*r.CreatedByMe))
	}
	if r.SortBy != "" {
		query.Set("sortField", string(r.SortBy))
	}
	if r.Ascending {
		query.Set("sortAscending", "true")
	}
	if r.Pagination != nil {
		query.Set("page", strconv.Itoa(r.Pagination.Page))
		query.Set("limit", strconv.Itoa(r.Pagination.Limit))
	}
	return query
}

// ProjectList is a page of projects. Total counts every match, not just the page.
type ProjectList struct {
	Projects []Project `json:"projects"`
	Total    int       `json:"totalNumberOfProjects"`
}

// CreateProject creates a project owned by the caller. Litmus refuses it until
// the caller has changed their initial password; see [Client.UpdatePassword].
func (c *Client) CreateProject(ctx context.Context, request CreateProjectRequest) (*Project, error) {
	if err := require("project name", request.Name); err != nil {
		return nil, err
	}
	res, err := c.rest[envelope[Project]](ctx, http.MethodPost, "/auth/create_project", request)
	if err != nil {
		return nil, fmt.Errorf("create project %q: %w", request.Name, err)
	}
	// The response leaves these two out, although the server stores them.
	res.Data.Description = request.Description
	res.Data.Tags = request.Tags
	return &res.Data, nil
}

// GetProject returns a project by ID. Its error for a project that does not exist does not
// match [ErrNotFound]; use [Client.GetProjectRole] to tell.
func (c *Client) GetProject(ctx context.Context, projectID string) (*Project, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	res, err := c.rest[envelope[Project]](ctx, http.MethodGet, "/auth/get_project/"+url.PathEscape(projectID), nil)
	if err != nil {
		return nil, fmt.Errorf("get project %s: %w", projectID, err)
	}
	return &res.Data, nil
}

// ListProjects lists the projects the caller is a member of.
func (c *Client) ListProjects(ctx context.Context, request ListProjectsRequest) (*ProjectList, error) {
	path := "/auth/list_projects"
	if query := request.query().Encode(); query != "" {
		path += "?" + query
	}
	// Without matches the server sends only a message, which decodes to an empty list.
	res, err := c.rest[envelope[ProjectList]](ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return &res.Data, nil
}

// RenameProject changes the name of a project.
func (c *Client) RenameProject(ctx context.Context, projectID, name string) error {
	if err := require("project ID", projectID, "project name", name); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, "/auth/update_project_name", map[string]string{
		"projectID":   projectID,
		"projectName": name,
	})
	if err != nil {
		return fmt.Errorf("rename project %s: %w", projectID, err)
	}
	return nil
}

// DeleteProject permanently deletes a project. It needs Litmus 3.10.0 or later.
//
// Delete its environments first: Litmus leaves them behind, out of reach and with
// their IDs still taken.
func (c *Client) DeleteProject(ctx context.Context, projectID string) error {
	if err := require("project ID", projectID); err != nil {
		return err
	}
	_, err := c.rest[ignored](ctx, http.MethodPost, "/auth/delete_project/"+url.PathEscape(projectID), nil)
	if err != nil {
		return fmt.Errorf("delete project %s: %w", projectID, err)
	}
	return nil
}

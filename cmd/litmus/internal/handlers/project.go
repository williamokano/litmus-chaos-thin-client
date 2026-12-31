package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListProjects(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListProjects(ctx, litmus.ListProjectsRequest{Name: o.Name})
}

func GetProject(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetProject(ctx, o.ProjectID)
}

func CreateProject(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.CreateProject(ctx, litmus.CreateProjectRequest{Name: o.Name, Description: o.Description, Tags: o.Tags})
}

func RenameProject(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.RenameProject(ctx, o.ProjectID, o.Name)
}

func DeleteProject(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteProject(ctx, o.ProjectID)
}
